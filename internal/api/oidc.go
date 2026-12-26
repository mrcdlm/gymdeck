package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/store"
)

const flowCookie = "__Host-gymdeck-oidc"

func setFlowCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: flowCookie, Value: value, Path: "/", MaxAge: maxAge,
		// Lax, weil die Rückkehr vom Anbieter von einer fremden Seite kommt.
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func (a accounts) oidcLogin(w http.ResponseWriter, r *http.Request) {
	target, cookie, err := a.auth.StartOIDC(r.Context())
	if err != nil {
		a.oidcFailed(w, r, err)
		return
	}
	setFlowCookie(w, cookie, int(auth.FlowTTL/time.Second))
	redirect(w, r, target)
}

func (a accounts) oidcCallback(w http.ResponseWriter, r *http.Request) {
	var value string
	if c, err := r.Cookie(flowCookie); err == nil {
		value = c.Value
	}
	setFlowCookie(w, "", -1) // gilt nur für einen Versuch
	l, err := a.current(w, r)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.oidcFailed(w, r, err)
		return
	}
	result, err := a.auth.FinishOIDC(r.Context(), value, r.URL.Query(), l.user)
	if err != nil {
		a.oidcFailed(w, r, err)
		return
	}
	if result.Linked {
		redirect(w, r, "/einstellungen#pocketid=verknuepft")
		return
	}
	if err := a.startSession(w, r, result.User, result.IDToken); err != nil {
		a.oidcFailed(w, r, err)
		return
	}
	redirect(w, r, "/")
}

// oidcFailed führt zurück in die App. Dort steht ein fester Text je Kennung, nie etwas aus der Anfrage.
func (a accounts) oidcFailed(w http.ResponseWriter, r *http.Request, err error) {
	reason := "fehler"
	switch {
	case errors.Is(err, auth.ErrOIDCUnknown):
		reason = "unbekannt"
	case errors.Is(err, auth.ErrOIDCCancelled):
		reason = "abgebrochen"
	case errors.Is(err, auth.ErrOIDCFlow):
		reason = "abgelaufen"
	case errors.Is(err, store.ErrIdentityTaken):
		reason = "vergeben"
	}
	a.log.Warn("Anmeldung über OIDC gescheitert", "grund", reason, "err", err, "ip", clientIP(r, a.trusted))
	redirect(w, r, "/einstellungen#pocketid="+reason)
}

func redirect(w http.ResponseWriter, r *http.Request, target string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (a accounts) linkOIDC(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if !readJSON(w, r, &in) {
		return
	}
	target, cookie, err := a.auth.StartLink(r.Context(), l.user, in.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	setFlowCookie(w, cookie, int(auth.FlowTTL/time.Second))
	writeJSON(w, http.StatusOK, map[string]string{"redirect": target})
}

func (a accounts) unlinkOIDC(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if readJSON(w, r, &in) {
		a.done(w, r, a.auth.UnlinkOIDC(r.Context(), l.user, in.Password))
	}
}
