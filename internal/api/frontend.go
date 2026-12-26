package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// frontend liefert die gebauten Dateien aus. Unbekannte Pfade ohne Dateiendung bekommen die
// Startseite, weil die Navigation im Browser stattfindet.
func frontend(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Methode nicht erlaubt", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		info, err := fs.Stat(files, name)
		isFile := name != "" && err == nil && !info.IsDir()

		switch {
		case isFile && strings.HasPrefix(name, "assets/"):
			// Der Name enthält eine Prüfsumme, der Inhalt ändert sich nie.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case isFile:
			w.Header().Set("Cache-Control", "no-cache")
		case path.Ext(name) != "" || name == "assets" || strings.HasPrefix(name, "assets/"):
			http.NotFound(w, r)
			return
		default:
			index, err := fs.ReadFile(files, "index.html")
			if err != nil {
				http.Error(w, "Frontend nicht gebaut", http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		if path.Ext(name) == ".webmanifest" {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		server.ServeHTTP(w, r)
	})
}
