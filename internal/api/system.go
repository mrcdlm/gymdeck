package api

import (
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
)

// system liefert den Serverstatus für die Verwaltung.
type system struct {
	accounts
	db      Database
	version string
	started time.Time
}

func (s system) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/admin/system", s.admin(s.info))
	mux.HandleFunc("POST /api/admin/backup", s.admin(s.backup))
}

func (s system) info(w http.ResponseWriter, r *http.Request, _ login) {
	stats, err := s.db.Stats()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	passwordLogin, err := s.auth.PasswordLogin(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var lastBackup *time.Time
	if !stats.LastBackup.IsZero() {
		t := stats.LastBackup.UTC()
		lastBackup = &t
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.version, "startedAt": s.started.UTC(), "memoryBytes": residentMemory(),
		"databaseBytes": stats.Size, "lastBackup": lastBackup, "backups": stats.Backups,
		"totpAvailable": s.auth.TOTPAvailable(), "oidc": s.auth.OIDCEnabled(), "passwordLogin": passwordLogin,
		// Hinter dem Proxy muss hier die eigene Adresse stehen, nicht die des Proxys.
		"yourIp": clientIP(r, s.trusted).String(),
		// Der Proxy meldet eine Adresse, steht aber nicht in TRUSTED_PROXIES.
		"untrustedProxy": r.Header.Get("X-Forwarded-For") != "" && !isTrusted(directIP(r), s.trusted),
	})
}

// directIP ist die Gegenstelle der Verbindung, hinter einem Proxy also der Proxy.
func directIP(r *http.Request) netip.Addr {
	ap, _ := netip.ParseAddrPort(r.RemoteAddr)
	return ap.Addr().Unmap()
}

func (s system) backup(w http.ResponseWriter, r *http.Request, _ login) {
	_, err := s.db.Backup(r.Context(), store.KindManual)
	s.done(w, r, err)
}

// residentMemory liest den belegten RAM. 0 heißt unbekannt.
func residentMemory() int64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(b)) {
		if v, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb << 10
		}
	}
	return 0
}
