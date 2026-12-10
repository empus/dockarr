package api

import (
	"io/fs"
	"net/http"
	"strings"
)

// spaHandler serves the built web UI. Unknown paths fall back to index.html
// so client-side routes work on reload. Hashed assets are cached forever.
func spaHandler(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	built := exists(dist, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(path, "api/") {
			http.NotFound(w, r)
			return
		}
		if !built {
			http.Error(w, "web UI not built: run `make build` (or use the Vite dev server)", http.StatusServiceUnavailable)
			return
		}
		if path == "" || !exists(dist, path) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, dist, "index.html")
			return
		}
		if strings.HasSuffix(path, ".webmanifest") {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		if strings.HasPrefix(path, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

func exists(fsys fs.FS, name string) bool {
	info, err := fs.Stat(fsys, name)
	return err == nil && !info.IsDir()
}
