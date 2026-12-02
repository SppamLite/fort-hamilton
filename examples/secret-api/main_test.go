package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api-token")
	if _, err := readToken(path); err == nil {
		t.Fatal("missing token file was accepted")
	}

	for _, tc := range []struct {
		name, contents string
		valid          bool
	}{
		{"plain", "unit-test-token", true},
		{"with newline", "unit-test-token\r\n", true},
		{"empty", "", false},
		{"multiline", "unit-test-token\nextra", false},
		{"whitespace", " unit-test-token", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := readToken(path)
			if !tc.valid {
				if err == nil {
					t.Error("invalid token file was accepted")
				}
				return
			}
			if want := sha256.Sum256([]byte("unit-test-token")); err != nil || got != want {
				t.Errorf("token check failed: %v", err)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := newHandler(sha256.Sum256([]byte("unit-test-token")), logger)
	const (
		health  = "/healthz"
		message = "/api/message"
		valid   = "Bearer unit-test-token"
		denied  = "Unauthorized\n"
	)
	for _, tc := range []struct {
		name, method, path string
		auth               []string
		status             int
		body               string
	}{
		{"public health", http.MethodGet, health, nil, http.StatusOK, "{\"status\":\"ok\"}\n"},
		{"accepted token", http.MethodGet, message, []string{valid}, http.StatusOK, "{\"message\":\"Hello from Fort!\"}\n"},
		{"case insensitive scheme", http.MethodGet, message, []string{"bearer  unit-test-token"}, http.StatusOK, "{\"message\":\"Hello from Fort!\"}\n"},
		{"missing token", http.MethodGet, message, nil, http.StatusUnauthorized, denied},
		{"wrong token", http.MethodGet, message, []string{"Bearer wrong-token"}, http.StatusUnauthorized, denied},
		{"wrong scheme", http.MethodGet, message, []string{"Basic unit-test-token"}, http.StatusUnauthorized, denied},
		{"duplicate authorization", http.MethodGet, message, []string{valid, valid}, http.StatusUnauthorized, denied},
		{"unsupported method", http.MethodPost, message, []string{valid}, http.StatusMethodNotAllowed, "Method Not Allowed\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			for _, auth := range tc.auth {
				r.Header.Add("Authorization", auth)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.status || w.Body.String() != tc.body {
				t.Errorf("unexpected response: got HTTP %d, want HTTP %d and the fixed response body", w.Code, tc.status)
			}
			if tc.status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") != `Bearer realm="secret-api"` {
				t.Error("missing bearer challenge")
			}
			if tc.path == message && tc.method == http.MethodGet && w.Header().Get("Cache-Control") != "no-store" {
				t.Error("protected response must not be cached")
			}
		})
	}
}

func TestStartupLogShowsOnlyPublicDemoToken(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	const rotatedToken = "rotated-test-token"
	for _, token := range []string{publicDemoToken, rotatedToken} {
		logs.Reset()
		hash := sha256.Sum256([]byte(token))
		logStartup(logger, ":8080", hash)
		got := logs.String()
		if !strings.Contains(got, "token_fingerprint="+hex.EncodeToString(hash[:8])) {
			t.Error("startup log did not include the mounted token fingerprint")
		}
		if token == publicDemoToken && !strings.Contains(got, "demo_api_token="+publicDemoToken) {
			t.Error("startup log did not include the known public demo token")
		}
		if token == rotatedToken && (strings.Contains(got, rotatedToken) || strings.Contains(got, "demo_api_token=")) {
			t.Error("startup log must not reveal a rotated token or label it as the public demo token")
		}
	}
}

func TestRequestLogsUseOnlyKnownRoutesAndStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := newHandler(sha256.Sum256([]byte("unit-test-token")), logger)
	for _, tc := range []struct {
		path, auth, want string
	}{
		{"/healthz", "", "route=/healthz status=200"},
		{"/api/message", "Bearer unit-test-token", "route=/api/message status=200"},
		{"/api/message", "Bearer invalid-test-token", "route=/api/message status=401"},
		{"/unknown-path-value", "Bearer unit-test-token", ""},
	} {
		logs.Reset()
		r := httptest.NewRequest(http.MethodGet, tc.path+"?q=query-value", nil)
		r.Header.Set("Authorization", tc.auth)
		r.Header.Set("X-Example", "header-value")
		handler.ServeHTTP(httptest.NewRecorder(), r)
		got := logs.String()
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("missing request log fields %q", tc.want)
		} else if tc.want == "" && got != "" {
			t.Error("an unknown route should not be logged")
		}
		for _, private := range []string{"unit-test-token", "invalid-test-token", "query-value", "header-value", "unknown-path-value"} {
			if strings.Contains(got, private) {
				t.Error("request input reached the log")
			}
		}
	}
}
