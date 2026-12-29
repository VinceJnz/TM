package httpserver

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

// Client2 serves only the Vite build. History routes load the shell, while
// missing assets must fail rather than returning HTML to a module loader.
func Client2(dir string) http.Handler {
	files := os.DirFS(dir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && (!fs.ValidPath(strings.TrimSuffix(name, "/")) || strings.ContainsAny(name, "\\:")) {
			http.NotFound(w, r)
			return
		}
		switch {
		case strings.HasPrefix(name, "assets/"):
			if info, err := fs.Stat(files, name); err != nil || !info.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case name == "THIRD-PARTY-NOTICES.txt":
			w.Header().Set("Cache-Control", "no-cache")
		case name == "index.html" || (path.Ext(name) == "" && name != "assets"):
			name = "index.html"
			w.Header().Set("Cache-Control", "no-cache")
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFileFS(w, r, files, name)
	})
}
