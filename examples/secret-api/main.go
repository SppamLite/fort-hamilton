package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	tokenPath       = "/run/secrets/api-token"
	publicDemoToken = "not-a-real-token"
)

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

func newHandler(tokenHash [sha256.Size]byte, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{\"status\":\"ok\"}\n")
		logger.Info("Health check passed", "route", "/healthz", "status", http.StatusOK)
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
					logger.Info("Message delivered", "route", "/api/message", "status", http.StatusOK)
					return
				}
			}
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="secret-api"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		logger.Info("Request denied: missing or invalid bearer token", "route", "/api/message", "status", http.StatusUnauthorized)
	})
	return mux
}

func logStartup(logger *slog.Logger, address string, tokenHash [sha256.Size]byte) {
	logger = logger.With("address", address, "token_fingerprint", fmt.Sprintf("%x", tokenHash[:8]))
	// Only show the literal value for the public token shipped with the demo.
	if tokenHash == sha256.Sum256([]byte(publicDemoToken)) {
		logger = logger.With("demo_api_token", publicDemoToken)
	}
	logger.Info("Secret API is listening")
}

func run(logger *slog.Logger) error {
	tokenHash, err := readToken(tokenPath)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           newHandler(tokenHash, logger),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logStartup(logger, server.Addr, tokenHash)
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		stop()
		logger.Info("Shutting down Secret API")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		logger.Info("Secret API stopped")
		return nil
	}
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("Secret API failed", "error", err)
		os.Exit(1)
	}
}
