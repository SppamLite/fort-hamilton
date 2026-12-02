package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const tokenPath = "/run/secrets/api-token"

var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func readToken(path string) ([sha256.Size]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, fmt.Errorf("read API token: %w", err)
	}
	token := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if !bearerToken.MatchString(token) {
		return [sha256.Size]byte{}, errors.New("API token file must contain one nonempty bearer token")
	}
	return sha256.Sum256([]byte(token)), nil
}

func newHandler(tokenHash [sha256.Size]byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{\"status\":\"ok\"}\n")
	})
	mux.HandleFunc("GET /api/message", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		auth := r.Header.Values("Authorization")
		if len(auth) == 1 {
			scheme, value, ok := strings.Cut(auth[0], " ")
			if ok && strings.EqualFold(scheme, "Bearer") {
				// Compare fixed-size digests regardless of the supplied token length.
				supplied := sha256.Sum256([]byte(strings.TrimLeft(value, " ")))
				if subtle.ConstantTimeCompare(supplied[:], tokenHash[:]) == 1 {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, "{\"message\":\"Hello from Fort!\"}\n")
					return
				}
			}
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="secret-api"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
	return mux
}

func run() error {
	tokenHash, err := readToken(tokenPath)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           newHandler(tokenHash),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
