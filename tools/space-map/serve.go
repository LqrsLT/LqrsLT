package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/LqrsLT/LqrsLT/tools/space-map/internal/sources"
)

// serveBudget is how long one page view waits on upstream. A feed that misses
// it drops its layer for that view, since camo shows a slow image as broken.
const serveBudget = 4 * time.Second

// refreshEvery is how often the server fetches every feed on its own, so a page
// view is answered from what is already on disk instead of waiting on upstream.
const refreshEvery = 10 * time.Minute

// serveFresh is how old a stored feed may get before a page view asks upstream
// itself. Long enough to ride out a refresh that failed or ran slow.
const serveFresh = 30 * time.Minute

// serve answers every request with the map drawn for the moment it arrived,
// which is the one thing a file rebuilt on a schedule cannot do.
func serve(addr, cacheDir string) error {
	go refresh(sources.New(cacheDir, false))

	views := sources.New(cacheDir, false)
	views.Fresh = serveFresh

	log.Printf("serving the map on %s", addr)
	return http.ListenAndServe(addr, routes(views, time.Now))
}

// refresh keeps the cache warm. Its client has no Fresh window, so every pass
// goes live and stores what it gets, and a failed feed keeps its last copy.
func refresh(client *sources.Client) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), runBudget)
		fetchFeeds(ctx, client, time.Now().UTC())
		cancel()
		time.Sleep(refreshEvery)
	}
}

// routes serves the map at the root and nothing else, so a browser asking for
// a favicon gets a 404 rather than a map drawn for it.
func routes(client *sources.Client, clock func() time.Time) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", mapHandler(client, clock))
	return mux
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
