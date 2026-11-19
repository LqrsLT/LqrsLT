package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/LqrsLT/LqrsLT/tools/space-map/internal/sources"
)

// serveBudget is how long one page view waits on upstream. A feed that misses
// it drops its layer for that view, since camo shows a slow image as broken.
const serveBudget = 4 * time.Second

// serveFresh is how long one answer from a feed is reused across page views.
// Launch Library allows about fifteen anonymous requests an hour per address.
const serveFresh = 15 * time.Minute

// listenFromEnv is where a host like Vercel says to listen, via PORT.
func listenFromEnv() string {
	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}
	return ""
}

// serve answers every request with the map drawn for the moment it arrived,
// which is the one thing a file rebuilt on a schedule cannot do.
func serve(addr string) error {
	// The working directory is read-only on a serverless host, the temp dir is not.
	client := sources.New(filepath.Join(os.TempDir(), "space-map"), false)
	client.Fresh = serveFresh

	mux := http.NewServeMux()
	mux.Handle("GET /space-map.svg", mapHandler(client, time.Now))
	log.Printf("serving /space-map.svg on %s", addr)
	return http.ListenAndServe(addr, mux)
}

func mapHandler(client *sources.Client, clock func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		now := clock().UTC()
		ctx, cancel := context.WithTimeout(r.Context(), serveBudget)
		defer cancel()

		svg, err := draw(fetchFeeds(ctx, client, now), now)
		if err != nil {
			log.Printf("draw: %v", err)
			http.Error(w, "map unavailable", http.StatusInternalServerError)
			return
		}

		h := w.Header()
		h.Set("Content-Type", "image/svg+xml; charset=utf-8")
		// Any copy kept anywhere is wrong by its age. The view counter sends the same.
		h.Set("Cache-Control", "no-cache, no-store, must-revalidate, max-age=0")
		io.WriteString(w, svg)
	}
}
