package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/store"
)

// Das Präfix __Host- erzwingt im Browser: nur HTTPS, nur diese Domain, ganzer Pfad.
const sessionCookie = "__Host-gymdeck"

// deviceCookie bleibt auch nach dem Abmelden. Es gibt keinen Zugang, siehe auth.KnownDevice.
const (
	deviceCookie = "__Host-gymdeck-geraet"
	deviceTTL    = 365 * 24 * time.Hour
)

// accounts enthält alle Endpunkte rund um Anmeldung und Konto.
type accounts struct {
	auth    *auth.Service
	log     *slog.Logger
	trusted []netip.Prefix
}

// login ist die angemeldete Sitzung einer Anfrage.
type login struct {
	session store.Session
	user    store.User
}

func (a accounts) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", a.status)
	mux.HandleFunc("POST /api/setup", a.setup)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/invite/accept", a.acceptInvite)

	mux.HandleFunc("GET /auth/login", a.oidcLogin)
	mux.HandleFunc("GET /auth/callback", a.oidcCallback)

	mux.HandleFunc("POST /api/logout", a.user(a.logout))
	mux.HandleFunc("GET /api/sessions", a.user(a.sessions))
	mux.HandleFunc("DELETE /api/sessions", a.user(a.endOtherSessions))
	mux.HandleFunc("DELETE /api/sessions/{id}", a.user(a.endSession))
	mux.HandleFunc("POST /api/account/password", a.user(a.changePassword))
	mux.HandleFunc("POST /api/account/totp", a.user(a.startTOTP))
	mux.HandleFunc("POST /api/account/totp/confirm", a.user(a.confirmTOTP))
	mux.HandleFunc("POST /api/account/totp/disable", a.user(a.disableTOTP))

	mux.HandleFunc("POST /api/account/oidc", a.user(a.linkOIDC))
	mux.HandleFunc("POST /api/account/oidc/unlink", a.user(a.unlinkOIDC))

	mux.HandleFunc("GET /api/users", a.admin(a.users))
	mux.HandleFunc("POST /api/users/{id}/delete", a.admin(a.deleteUser))
	mux.HandleFunc("POST /api/users/{id}/reset", a.admin(a.resetUser))
	mux.HandleFunc("POST /api/users/{id}/admin", a.admin(a.setAdmin))
	mux.HandleFunc("POST /api/invites", a.admin(a.invite))
}

type userJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
	TOTP  bool   `json:"totp"`
}

func toUserJSON(u store.User) userJSON { return userJSON{u.ID, u.Name, u.Admin, u.TOTPSecret != nil} }

func (a accounts) client(r *http.Request) auth.Client {
	c := auth.Client{IP: clientIP(r, a.trusted), UserAgent: r.UserAgent()}
	if cookie, err := r.Cookie(deviceCookie); err == nil {
		c.Device = cookie.Value
	}
	return c
}

// current findet die Sitzung zum Cookie und verlängert sie bei Bedarf. Ohne gültige Sitzung kommt store.ErrNotFound.
func (a accounts) current(w http.ResponseWriter, r *http.Request) (login, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return login{}, store.ErrNotFound
	}
	session, user, renewed, err := a.auth.Authenticate(r.Context(), c.Value, a.client(r))
	if err == nil && renewed {
		setCookie(w, sessionCookie, c.Value, auth.SessionTTL)
		a.rememberDevice(w, r, user.ID)
	}
	return login{session, user}, err
}

func (a accounts) user(next func(http.ResponseWriter, *http.Request, login)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l, err := a.current(w, r)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "Bitte anmelden")
			return
		}
		if err != nil {
			a.fail(w, r, err)
			return
		}
		next(w, r, l)
	}
}

// admin verbirgt die Endpunkte vor allen anderen: Für sie gibt es die Adresse nicht.
func (a accounts) admin(next func(http.ResponseWriter, *http.Request, login)) http.HandlerFunc {
	return a.user(func(w http.ResponseWriter, r *http.Request, l login) {
		if !l.user.Admin {
			writeError(w, http.StatusNotFound, "Nicht gefunden")
			return
		}
		next(w, r, l)
	})
}

// setCookie mit ttl < 0 löscht das Cookie.
func setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(ttl / time.Second),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

func (a accounts) rememberDevice(w http.ResponseWriter, r *http.Request, userID string) {
	if value := a.auth.KnownDevice(userID, a.client(r)); value != "" {
		setCookie(w, deviceCookie, value, deviceTTL)
	}
}

func (a accounts) status(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Setup         bool      `json:"setup"`
		TOTPAvailable bool      `json:"totpAvailable"`
		PasswordLogin bool      `json:"passwordLogin"`
		OIDC          bool      `json:"oidc"`
		OIDCLinked    bool      `json:"oidcLinked"`
		User          *userJSON `json:"user"`
	}{TOTPAvailable: a.auth.TOTPAvailable(), OIDC: a.auth.OIDCEnabled()}

	var err error
	if out.PasswordLogin, err = a.auth.PasswordLogin(r.Context()); err != nil {
		a.fail(w, r, err)
		return
	}
	l, err := a.current(w, r)
	switch {
	case err == nil:
		u := toUserJSON(l.user)
		out.User = &u
		if out.OIDCLinked, err = a.auth.OIDCLinked(r.Context(), l.user.ID); err != nil {
			a.fail(w, r, err)
			return
		}
	case errors.Is(err, store.ErrNotFound):
		if out.Setup, err = a.auth.SetupNeeded(r.Context()); err != nil {
			a.fail(w, r, err)
			return
		}
	default:
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a accounts) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	u, err := a.auth.Setup(r.Context(), in.Code, in.Name, in.Password, a.client(r))
	if err == nil {
		a.log.Info("Erstes Konto angelegt")
	}
	a.signIn(w, r, u, err)
}

func (a accounts) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Password, Code string }
	if !readJSON(w, r, &in) {
		return
	}
	u, err := a.auth.Login(r.Context(), in.Name, in.Password, in.Code, a.client(r))
	a.signIn(w, r, u, err)
}

func (a accounts) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Name, Password string }
	if !readJSON(w, r, &in) {
		return
	}
	u, err := a.auth.AcceptInvite(r.Context(), in.Token, in.Name, in.Password, a.client(r))
	a.signIn(w, r, u, err)
}

// signIn startet nach erfolgreicher Prüfung immer eine neue Sitzung und beendet die bisherige dieses Geräts.
func (a accounts) signIn(w http.ResponseWriter, r *http.Request, u store.User, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.startSession(w, r, u, ""); err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(u))
}

func (a accounts) startSession(w http.ResponseWriter, r *http.Request, u store.User, idToken string) error {
	token, err := a.auth.StartSession(r.Context(), u.ID, idToken, a.client(r))
	if err != nil {
		return err
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.auth.EndSessionByToken(r.Context(), c.Value); err != nil {
			a.log.Warn("Alte Sitzung nicht beendet", "err", err)
		}
	}
	setCookie(w, sessionCookie, token, auth.SessionTTL)
	a.rememberDevice(w, r, u.ID)
	return nil
}

func (a accounts) logout(w http.ResponseWriter, r *http.Request, l login) {
	if err := a.auth.EndSession(r.Context(), l.user.ID, l.session.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.fail(w, r, err)
		return
	}
	setCookie(w, sessionCookie, "", -time.Second)
	// Nach einer Anmeldung über OIDC meldet der Browser sich auch dort ab.
	writeJSON(w, http.StatusOK, map[string]string{"redirect": a.auth.LogoutURL(r.Context(), l.session)})
}

func (a accounts) sessions(w http.ResponseWriter, r *http.Request, l login) {
	list, err := a.auth.Sessions(r.Context(), l.user.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	type item struct {
		ID         string    `json:"id"`
		Current    bool      `json:"current"`
		CreatedAt  time.Time `json:"createdAt"`
		LastSeenAt time.Time `json:"lastSeenAt"`
		UserAgent  string    `json:"userAgent"`
		IP         string    `json:"ip"`
	}
	out := make([]item, len(list))
	for i, s := range list {
		out[i] = item{s.ID, s.ID == l.session.ID, s.CreatedAt, s.LastSeenAt, s.UserAgent, s.IP}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a accounts) endSession(w http.ResponseWriter, r *http.Request, l login) {
	a.done(w, r, a.auth.EndSession(r.Context(), l.user.ID, r.PathValue("id")))
}

func (a accounts) endOtherSessions(w http.ResponseWriter, r *http.Request, l login) {
	a.done(w, r, a.auth.EndOtherSessions(r.Context(), l.user.ID, l.session.ID))
}

func (a accounts) changePassword(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Current, Next string }
	if readJSON(w, r, &in) {
		a.done(w, r, a.auth.ChangePassword(r.Context(), l.user, l.session.ID, in.Current, in.Next))
	}
}

func (a accounts) startTOTP(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if !readJSON(w, r, &in) {
		return
	}
	secret, uri, err := a.auth.StartTOTP(r.Context(), l.user, in.Password)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "uri": uri})
}

func (a accounts) confirmTOTP(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Code string }
	if !readJSON(w, r, &in) {
		return
	}
	codes, err := a.auth.ConfirmTOTP(r.Context(), l.user, in.Code)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"recoveryCodes": codes})
}

func (a accounts) disableTOTP(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if readJSON(w, r, &in) {
		a.done(w, r, a.auth.DisableTOTP(r.Context(), l.user, in.Password))
	}
}

func (a accounts) users(w http.ResponseWriter, r *http.Request, _ login) {
	list, err := a.auth.Users(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]userJSON, len(list))
	for i, u := range list {
		out[i] = toUserJSON(u)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a accounts) deleteUser(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if readJSON(w, r, &in) {
		a.done(w, r, a.auth.DeleteUser(r.Context(), l.user, in.Password, r.PathValue("id")))
	}
}

func (a accounts) resetUser(w http.ResponseWriter, r *http.Request, l login) {
	var in struct{ Password string }
	if !readJSON(w, r, &in) {
		return
	}
	fresh, err := a.auth.ResetUser(r.Context(), l.user, in.Password, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": fresh})
}

func (a accounts) setAdmin(w http.ResponseWriter, r *http.Request, l login) {
	var in struct {
		Password string
		Admin    bool
	}
	if readJSON(w, r, &in) {
		a.done(w, r, a.auth.SetAdmin(r.Context(), l.user, in.Password, r.PathValue("id"), in.Admin))
	}
}

func (a accounts) invite(w http.ResponseWriter, r *http.Request, l login) {
	token, expires, err := a.auth.Invite(r.Context(), l.user)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Das Token steht hinter der Raute. Diesen Teil schickt der Browser nie mit, er landet in keinem Log.
	writeJSON(w, http.StatusOK, map[string]any{"path": "/einladung#" + token, "expiresAt": expires.UTC()})
}

func (a accounts) done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	noContent(w)
}

func noContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// Bekannte Fehler und ihr Status. Der Text ist für Benutzer gedacht, alles andere bleibt im Log.
var statusOf = []struct {
	err    error
	status int
}{
	{auth.ErrCredentials, http.StatusForbidden},
	{auth.ErrPassword, http.StatusForbidden},
	{auth.ErrCode, http.StatusForbidden},
	{auth.ErrSetupCode, http.StatusForbidden},
	{auth.ErrInvite, http.StatusForbidden},
	{auth.ErrNameRules, http.StatusUnprocessableEntity},
	{auth.ErrShort, http.StatusUnprocessableEntity},
	{auth.ErrLong, http.StatusUnprocessableEntity},
	{auth.ErrNoKey, http.StatusConflict},
	{auth.ErrTOTPActive, http.StatusConflict},
	{auth.ErrTOTPPending, http.StatusConflict},
	{auth.ErrSelf, http.StatusConflict},
	{auth.ErrOIDCOff, http.StatusConflict},
	{auth.ErrPasswordOff, http.StatusForbidden},
	{auth.ErrBusy, http.StatusServiceUnavailable},
}

func (a accounts) fail(w http.ResponseWriter, r *http.Request, err error) {
	var wait *auth.WaitError
	switch {
	case errors.As(err, &wait):
		w.Header().Set("Retry-After", strconv.Itoa(wait.Seconds()))
		writeError(w, http.StatusTooManyRequests, wait.Error())
		return
	case errors.Is(err, auth.ErrCodeRequired):
		writeJSON(w, http.StatusForbidden, map[string]any{"error": err.Error(), "codeRequired": true})
		return
	case errors.Is(err, store.ErrNameTaken):
		writeError(w, http.StatusConflict, "Der Benutzername ist schon vergeben")
		return
	case errors.Is(err, store.ErrSetupDone):
		writeError(w, http.StatusConflict, "gymdeck ist schon eingerichtet")
		return
	case errors.Is(err, store.ErrExerciseName):
		writeError(w, http.StatusConflict, "Eine Übung mit diesem Namen gibt es schon, vielleicht archiviert")
		return
	case errors.Is(err, store.ErrExerciseUsed):
		writeError(w, http.StatusConflict, "Die Übung steht noch in einem Plan. Entferne sie zuerst dort")
		return
	case errors.Is(err, store.ErrKindFixed):
		writeError(w, http.StatusConflict, "Die Satzart steht fest, sobald es Trainings mit der Übung gibt")
		return
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Nicht gefunden")
		return
	}
	for _, known := range statusOf {
		if errors.Is(err, known.err) {
			if known.status == http.StatusForbidden {
				a.log.Warn("Anmeldung oder Bestätigung abgelehnt", "path", r.URL.Path, "ip", clientIP(r, a.trusted))
			}
			writeError(w, known.status, known.err.Error())
			return
		}
	}
	if r.Context().Err() == nil {
		a.log.Error("Anfrage fehlgeschlagen", "path", r.URL.Path, "err", err)
	}
	writeError(w, http.StatusInternalServerError, "Interner Fehler")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if _, end := dec.Token(); end != io.EOF {
			err = errors.New("Daten hinter dem JSON")
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case err == nil:
		return true
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "Anfrage ist zu groß")
	default:
		writeError(w, http.StatusBadRequest, "Ungültige Anfrage")
	}
	return false
}
