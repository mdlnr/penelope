package rest

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// frontendHandler uses the same Vite bundle for App Engine and local runs.
// Keep unmatched API routes and platform handlers out of Vue Router.
func frontendHandler(dir string, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) ||
			name == "api" || strings.HasPrefix(name, "api/") || strings.HasPrefix(name, "_") {
			fallback.ServeHTTP(w, r)
			return
		}
		switch {
		case name == "" || name == "login" || name == "login/" || name == "index.html":
			name = "index.html"
		case strings.HasPrefix(name, "assets/"), name == "penelope_48.png", name == "favicon.png", name == "Penelope.jpeg", name == "Penelope_250.jpeg":
			// Only Vite assets and the public images are files.
		case path.Ext(name) == "" && strings.Contains(r.Header.Get("Accept"), "text/html"):
			name = "index.html"
		default:
			fallback.ServeHTTP(w, r)
			return
		}
		if !fs.ValidPath(name) {
			http.NotFound(w, r)
			return
		}
		file, err := os.OpenInRoot(dir, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		if name == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeContent(w, r, name, info.ModTime(), file)
	})
}
