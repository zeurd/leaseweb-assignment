package servers

import (
	"embed"
	"io/fs"
	"net/http"
)

// uiFiles keeps the demonstration UI in the same binary as the API. There is
// no frontend build step, CDN, or separate deployment to slow down local setup.
//
//go:embed ui/*
var uiFiles embed.FS

func newUIHandler() http.Handler {
	assets, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			// The small CSS and JS files can be reused between page visits without
			// introducing a bundler or cache-invalidation infrastructure.
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		fileServer.ServeHTTP(w, r)
	})
}
