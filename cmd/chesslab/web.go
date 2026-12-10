package main

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"chesslab/internal/api"
)

//go:embed all:assets
var embeddedAssets embed.FS

func webHandler(app http.Handler) http.Handler {
	assets, _ := fs.Sub(embeddedAssets, "assets/dist")
	return serveWeb(app, assets)
}

func serveWeb(app http.Handler, assets fs.FS) http.Handler {
	index, err := fs.ReadFile(assets, "index.html")
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == api.Prefix || strings.HasPrefix(r.URL.Path, api.Prefix+"/") {
			app.ServeHTTP(w, r)
			return
		}
		if !api.IsLoopbackHost(r.Host) {
			http.Error(w, "Open Chess Lab using its local address.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
			return
		}
		if err != nil {
			http.Error(w, "Use Vite for development, or run make build to bundle the frontend.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(r.URL.Path) != "" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	})
}
