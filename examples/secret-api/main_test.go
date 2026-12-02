package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	handler := newHandler(sha256.Sum256([]byte("unit-test-token")))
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
