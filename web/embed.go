// Package web enthält das gebaute Frontend (web/dist).
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist liefert die Dateien aus web/dist.
func Dist() fs.FS {
	f, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // nur bei falschem Pfad im Quelltext möglich
	}
	return f
}
