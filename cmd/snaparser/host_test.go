package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckHost(t *testing.T) {
	const listen, allowed = "nas:8080", "archive.example.com, Snaps.lan:443,"

	for host, want := range map[string]int{
		"127.0.0.1:8080":            http.StatusOK,
		"192.168.1.20:8080":         http.StatusOK,
		"[::1]:8080":                http.StatusOK,
		"[::1]":                     http.StatusOK,
		"localhost:8080":            http.StatusOK,
		"LOCALHOST.":                http.StatusOK,
		"nas:8080":                  http.StatusOK,
		"archive.example.com":       http.StatusOK,
		"snaps.lan:8080":            http.StatusOK,
		"":                          http.StatusForbidden,
		"evil.com":                  http.StatusForbidden,
		"evil.com:8080":             http.StatusForbidden,
		"127.0.0.1.evil.com:8080":   http.StatusForbidden,
		"localhost.evil.com:8080":   http.StatusForbidden,
		"x.archive.example.com:443": http.StatusForbidden,
	} {
		t.Run(host, func(t *testing.T) {
			reached := false

			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })

			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = host

			w := httptest.NewRecorder()

			checkHost(next, listen, allowed).ServeHTTP(w, r)

			if w.Code != want || reached != (want == http.StatusOK) {
				t.Fatalf("status = %d, reached handler = %v; want status %d", w.Code, reached, want)
			}
		})
	}
}

func TestCheckHostListenAddresses(t *testing.T) {
	for _, listen := range []string{"127.0.0.1:8080", ":8080", "0.0.0.0:8080", "[::]:8080"} {
		for host, want := range map[string]int{"localhost:8080": http.StatusOK, "evil.com:8080": http.StatusForbidden, "": http.StatusForbidden} {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = host

			w := httptest.NewRecorder()

			checkHost(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), listen, "").ServeHTTP(w, r)

			if w.Code != want {
				t.Errorf("listen %q, host %q: status = %d, want %d", listen, host, w.Code, want)
			}
		}
	}
}
