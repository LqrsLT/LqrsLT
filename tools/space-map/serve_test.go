package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LqrsLT/LqrsLT/tools/space-map/internal/sources"
)

// TestServeDrawsTheRequestInstant is the whole reason the server exists: the
// map has to be the sky at the moment it was asked for, and nobody may keep it.
func TestServeDrawsTheRequestInstant(t *testing.T) {
	at := time.Date(2026, 11, 19, 21, 7, 0, 0, time.UTC)
	mux := routes(sources.New("", true), func() time.Time { return at })

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/svg+xml") {
		t.Errorf("Content-Type %q, camo only proxies image types", got)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Errorf("Cache-Control %q lets camo keep a copy", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, "at 2026-11-19 21:07 UTC") {
		t.Error("the map was not drawn for the request's instant")
	}
}

// TestServeDrawsOnlyAtTheRoot keeps a browser's favicon request from costing a
// whole map.
func TestServeDrawsOnlyAtTheRoot(t *testing.T) {
	mux := routes(sources.New("", true), time.Now)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("/favicon.ico got status %d, want 404", rec.Code)
	}
}
