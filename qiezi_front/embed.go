//go:build frontend

// Package frontend serves the Vite production build alongside the API.
package frontend

import (
	"bytes"
	"embed"
	"net/http"
	"time"
)

//go:embed dist/index.html
var index []byte

//go:embed dist/assets dist/*.svg
var assets embed.FS

func RegisterRoutes(mux *http.ServeMux) {
	// ServeFile redirects paths ending in /index.html, including the legacy entry.
	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	}
	for _, pattern := range []string{"GET /{$}", "GET /manage", "GET /manage/{$}", "GET /manage/index.html"} {
		mux.HandleFunc(pattern, serveIndex)
	}
	for _, pattern := range []string{"GET /assets/{file}", "GET /logo.svg", "GET /art.svg"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, assets, "dist"+r.URL.Path)
		})
	}
}
