// Package api stellt die HTTP-Schnittstelle und das Frontend bereit.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/store"
)

// Database ist der Teil der Datenbank, den Healthcheck und Verwaltung brauchen.
type Database interface {
	Check(ctx context.Context) error
	Stats() (store.Stats, error)
	Backup(ctx context.Context, kind store.Kind) (string, error)
}

type Options struct {
	Version        string
	DB             Database
	Store          *store.Store
	Auth           *auth.Service
	Frontend       fs.FS
	MapDir         string
	TrustedProxies []netip.Prefix
	Log            *slog.Logger
}

// maxBody gilt für alle Anfragen außer dem Import.
const maxBody = 1 << 20

func limitBody(next http.Handler) http.Handler {
	normal, large := http.MaxBytesHandler(next, maxBody), http.MaxBytesHandler(next, maxImport)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/import" || r.URL.Path == "/api/import/preview" {
			large.ServeHTTP(w, r)
		} else {
			normal.ServeHTTP(w, r)
		}
	})
}

func New(o Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(o.DB, o.Log))
	acc := accounts{o.Auth, o.Log, o.TrustedProxies}
	acc.routes(mux)
	system{acc, o.DB, o.Version, time.Now()}.routes(mux)
	gym := trainer{acc, o.Store, time.Now}
	gym.routes(mux)
	gym.bodyRoutes(mux)
	gym.ingestRoutes(mux)
	transferer{gym, make(chan struct{}, 1)}.routes(mux)
	mapper{gym, o.MapDir}.routes(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "Nicht gefunden")
	})
	mux.Handle("/", frontend(o.Frontend))

	// Schutz vor CSRF: Schreibende Anfragen fremder Webseiten werden abgewiesen.
	csrf := http.NewCrossOriginProtection()

	var h http.Handler = csrf.Handler(mux)
	h = limitBody(h)
	h = recoverPanics(o.Log, h)
	h = securityHeaders(h)
	h = accessLog(o.Log, o.TrustedProxies, h)
	return h
}

func healthz(db Database, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		if err := db.Check(ctx); err != nil {
			log.Error("Healthcheck: Datenbank antwortet nicht", "err", err)
			http.Error(w, "fehler", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
