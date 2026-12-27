package auth

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/fakeidp"
	"github.com/mrcdlm/gymdeck/internal/store"
)

type oidcSetup struct {
	*testing.T
	s     *Service
	clock *clock
	admin store.User
	idp   *fakeidp.Provider
	log   *bytes.Buffer
}

func withOIDC(t *testing.T, change func(*httptest.Server, *OIDCConfig)) *oidcSetup {
	t.Helper()
	s, c, admin := withAdmin(t)
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	srv.TLS = &tls.Config{}
	cfg := OIDCConfig{ClientID: "gymdeck", ClientSecret: "erfunden", RedirectURL: "https://app.example/auth/callback", LogoutURL: "https://app.example/"}
	if change != nil {
		change(srv, &cfg)
	}
	var idp *fakeidp.Provider
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { idp.ServeHTTP(w, r) })
	srv.StartTLS()
	t.Cleanup(srv.Close)
	cfg.Issuer = srv.URL
	idp, err := fakeidp.New(srv.URL, cfg.ClientID, cfg.ClientSecret, "sub-erika")
	if err != nil {
		t.Fatal(err)
	}
	idp.Now = s.now
	log := &bytes.Buffer{}
	s.oidc = newOIDC(cfg, slog.New(slog.NewTextHandler(log, nil)))
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	s.oidc.http.Transport.(*http.Transport).TLSClientConfig.RootCAs = pool
	return &oidcSetup{t, s, c, admin, idp, log}
}

// visit spielt den Besuch beim Anbieter durch und liefert die Parameter der Rückkehr.
func (o *oidcSetup) visit(target string) url.Values {
	o.Helper()
	u, err := url.Parse(target)
	if err != nil {
		o.Fatal(err)
	}
	back, err := url.Parse(o.idp.Authorize(u.Query()))
	if err != nil {
		o.Fatal(err)
	}
	return back.Query()
}

func (o *oidcSetup) login(change func(url.Values)) (OIDCResult, error) {
	o.Helper()
	target, cookie, err := o.s.StartOIDC(o.Context())
	if err != nil {
		o.Fatal(err)
	}
	q := o.visit(target)
	if change != nil {
		change(q)
	}
	return o.s.FinishOIDC(o.Context(), cookie, q, store.User{})
}

func (o *oidcSetup) link() {
	o.Helper()
	target, cookie, err := o.s.StartLink(o.Context(), o.admin, goodPassword)
	if err != nil {
		o.Fatal(err)
	}
	if r, err := o.s.FinishOIDC(o.Context(), cookie, o.visit(target), o.admin); err != nil || !r.Linked {
		o.Fatal(r, err)
	}
}

func TestOIDCLoginNeedsLink(t *testing.T) {
	o := withOIDC(t, nil)
	_, err := o.login(nil)
	wantErr(t, err, ErrOIDCUnknown) // unbekannte Benutzer werden nie angelegt
	_, _, err = o.s.StartLink(t.Context(), o.admin, "falsch-aber-lang")
	wantErr(t, err, ErrPassword)
	o.link()
	r, err := o.login(nil)
	if err != nil || r.User.ID != o.admin.ID || r.Linked {
		t.Fatal(r, err)
	}

	token, err := o.s.StartSession(t.Context(), r.User.ID, r.IDToken, home)
	if err != nil {
		t.Fatal(err)
	}
	x, _, _, err := o.s.Authenticate(t.Context(), token, home)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(x.IDToken, []byte(r.IDToken)) {
		t.Fatal("ID-Token steht im Klartext in der Datenbank")
	}
	out, err := url.Parse(o.s.LogoutURL(t.Context(), x))
	if err != nil || out.Path != "/logout" || out.Query().Get("id_token_hint") != r.IDToken ||
		out.Query().Get("post_logout_redirect_uri") != "https://app.example/" {
		t.Fatal(out, err)
	}

	if err := o.s.UnlinkOIDC(t.Context(), o.admin, goodPassword); err != nil {
		t.Fatal(err)
	}
	_, err = o.login(nil)
	wantErr(t, err, ErrOIDCUnknown)
}

func TestOIDCAttacks(t *testing.T) {
	o := withOIDC(t, nil)
	o.link()

	for name, change := range map[string]func(url.Values){
		"falscher state":    func(q url.Values) { q.Set("state", "falsch") },
		"fehlender state":   func(q url.Values) { q.Del("state") },
		"fremder Anbieter":  func(q url.Values) { q.Set("iss", "https://evil.example") },
		"fehlender iss":     func(q url.Values) { q.Del("iss") },
		"erfundener Code":   func(q url.Values) { q.Set("code", "falsch") },
		"Fehler, ohne Code": func(q url.Values) { q.Set("error", "access_denied") },
	} {
		if r, err := o.login(change); err == nil {
			t.Errorf("%s: angenommen: %+v", name, r)
		}
	}
	for name, change := range map[string]func(map[string]any){
		"nonce":      func(c map[string]any) { c["nonce"] = "falsch" },
		"Empfänger":  func(c map[string]any) { c["aud"] = "andere-app" },
		"Aussteller": func(c map[string]any) { c["iss"] = "https://evil.example" },
		"abgelaufen": func(c map[string]any) { c["exp"] = 1 },
	} {
		o.idp.Change = change
		if r, err := o.login(nil); err == nil {
			t.Errorf("ID-Token mit falschem Wert (%s) angenommen: %+v", name, r)
		}
	}
	o.idp.Change = nil
	if _, err := o.login(nil); err != nil {
		t.Fatal("ohne Angriff muss es gehen:", err)
	}

	// Untergeschobener Link: Die Rückkehr gehört zum Cookie eines anderen Browsers.
	ctx := t.Context()
	attacker, _, _ := o.s.StartOIDC(ctx)
	_, victimCookie, _ := o.s.StartOIDC(ctx)
	_, err := o.s.FinishOIDC(ctx, victimCookie, o.visit(attacker), store.User{})
	wantErr(t, err, ErrOIDCFlow)
	_, err = o.s.FinishOIDC(ctx, "", o.visit(attacker), store.User{})
	wantErr(t, err, ErrOIDCFlow)

	// Zu spät zurück.
	target, cookie, _ := o.s.StartOIDC(ctx)
	q := o.visit(target)
	o.clock.add(FlowTTL)
	_, err = o.s.FinishOIDC(ctx, cookie, q, store.User{})
	wantErr(t, err, ErrOIDCFlow)
}

func TestOIDCLinkBelongsToUser(t *testing.T) {
	o := withOIDC(t, nil)
	ctx := t.Context()
	token, _, _ := o.s.Invite(ctx, o.admin)
	max, err := o.s.AcceptInvite(ctx, token, "Max", goodPassword, home)
	if err != nil {
		t.Fatal(err)
	}
	// Eine begonnene Verknüpfung gilt nur für den Benutzer, der sie begonnen hat.
	for _, other := range []store.User{max, {}} {
		target, cookie, _ := o.s.StartLink(ctx, o.admin, goodPassword)
		_, err = o.s.FinishOIDC(ctx, cookie, o.visit(target), other)
		wantErr(t, err, ErrOIDCFlow)
	}
	o.link()
	target, cookie, _ := o.s.StartLink(ctx, max, goodPassword)
	_, err = o.s.FinishOIDC(ctx, cookie, o.visit(target), max)
	wantErr(t, err, store.ErrIdentityTaken)
}

// Nach dem Zurücksetzen darf eine fremde Verknüpfung nicht weiter hineinführen.
func TestResetRemovesLink(t *testing.T) {
	o := withOIDC(t, nil)
	ctx := t.Context()
	o.link()
	if _, err := ResetPassword(ctx, o.s.db, "Erika", true); err != nil {
		t.Fatal(err)
	}
	_, err := o.login(nil)
	wantErr(t, err, ErrOIDCUnknown)
}

func TestAdminResetAndLink(t *testing.T) {
	for _, passwordOff := range []bool{false, true} {
		o := withOIDC(t, nil)
		ctx := t.Context()
		o.link()
		token, _, _ := o.s.Invite(ctx, o.admin)
		max, err := o.s.AcceptInvite(ctx, token, "Max", goodPassword, home)
		if err != nil {
			t.Fatal(err)
		}
		if err := o.s.db.LinkIdentity(ctx, o.s.oidc.cfg.Issuer, "sub-max", max.ID, o.s.now()); err != nil {
			t.Fatal(err)
		}
		o.s.passwordOff = passwordOff
		if _, err := o.s.ResetUser(ctx, o.admin, goodPassword, max.ID); err != nil {
			t.Fatal(err)
		}
		// Ohne Passwort-Login ist die Verknüpfung der einzige Weg hinein und bleibt.
		if linked, err := o.s.OIDCLinked(ctx, max.ID); err != nil || linked != passwordOff {
			t.Errorf("Passwort-Login aus = %v: verknüpft = %v, %v", passwordOff, linked, err)
		}
	}
}

func TestPasswordLoginOff(t *testing.T) {
	o := withOIDC(t, nil)
	ctx := t.Context()
	o.s.passwordOff = true
	if _, err := o.s.Login(ctx, "Erika", goodPassword, "", home); err != nil {
		t.Fatal("ohne verknüpften Admin muss das Passwort weiter gehen:", err)
	}
	o.link()
	_, err := o.s.Login(ctx, "Erika", goodPassword, "", home)
	wantErr(t, err, ErrPasswordOff)
	wantErr(t, o.s.UnlinkOIDC(ctx, o.admin, goodPassword), ErrPasswordOff)
}

func TestPostQuantum(t *testing.T) {
	classic := func(srv *httptest.Server, cfg *OIDCConfig) {
		srv.TLS.CurvePreferences = []tls.CurveID{tls.X25519}
		cfg.RequirePQ = true
	}
	o := withOIDC(t, classic)
	if _, _, err := o.s.StartOIDC(t.Context()); err == nil || !strings.Contains(err.Error(), "OIDC_REQUIRE_PQ") {
		t.Fatalf("klassische Verbindung trotz OIDC_REQUIRE_PQ: %v", err)
	}
	o = withOIDC(t, func(_ *httptest.Server, cfg *OIDCConfig) { cfg.RequirePQ = true })
	if _, _, err := o.s.StartOIDC(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(o.log.String(), "post_quanten=true") {
		t.Fatal(o.log.String())
	}
}

func TestProviderDownDoesNotStick(t *testing.T) {
	o := withOIDC(t, nil)
	good := o.s.oidc.cfg.Issuer
	o.s.oidc.cfg.Issuer = "https://127.0.0.1:1"
	if _, _, err := o.s.StartOIDC(t.Context()); err == nil {
		t.Fatal("Fehler erwartet")
	}
	o.s.oidc.cfg.Issuer = good
	if _, _, err := o.s.StartOIDC(t.Context()); err == nil {
		t.Fatal("während der Pause muss der Fehler sofort kommen")
	}
	o.s.oidc.retryAt = time.Time{}
	if _, _, err := o.s.StartOIDC(t.Context()); err != nil {
		t.Fatal(err)
	}
}
