package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/mrcdlm/gymdeck/internal/store"
)

// FlowTTL: So lange darf die Anmeldung beim Anbieter dauern.
const FlowTTL = 10 * time.Minute

var (
	ErrOIDCOff       = errors.New("Die Anmeldung über Pocket ID ist nicht eingerichtet")
	ErrOIDCUnknown   = errors.New("Dieses Pocket-ID-Konto ist mit keinem Benutzer verknüpft")
	ErrOIDCCancelled = errors.New("Die Anmeldung bei Pocket ID wurde abgebrochen")
	ErrOIDCFlow      = errors.New("Die Anmeldung ist abgelaufen oder gehört zu einem anderen Browser")
	ErrPasswordOff   = errors.New("Die Anmeldung mit Passwort ist abgeschaltet")
)

type OIDCConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	LogoutURL    string // hierhin führt der Anbieter nach dem Abmelden
	RequirePQ    bool   // nur mit hybridem Post-Quanten-Schlüsselaustausch verbinden
}

type oidcClient struct {
	cfg  OIDCConfig
	http *http.Client

	mu       sync.Mutex
	provider *provider
	err      error // letzter Fehlschlag, gilt bis retryAt
	retryAt  time.Time
	pause    time.Duration
}

type provider struct {
	*oidc.Provider
	EndSession string `json:"end_session_endpoint"`
	IssParam   bool   `json:"authorization_response_iss_parameter_supported"`
}

func newOIDC(cfg OIDCConfig, log *slog.Logger) *oidcClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// CurvePreferences bleibt leer: Eine eigene Liste würde den Post-Quanten-Austausch abschalten.
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, VerifyConnection: checkKeyExchange(cfg.RequirePQ, log)}
	return &oidcClient{cfg: cfg, http: &http.Client{Transport: transport, Timeout: 10 * time.Second}, pause: 10 * time.Second}
}

func checkKeyExchange(require bool, log *slog.Logger) func(tls.ConnectionState) error {
	var last sync.Map
	return func(c tls.ConnectionState) error {
		hybrid := c.CurveID == tls.X25519MLKEM768 || c.CurveID == tls.SecP256r1MLKEM768 || c.CurveID == tls.SecP384r1MLKEM1024
		if before, ok := last.Swap(c.ServerName, c.CurveID); !ok || before != c.CurveID {
			log.Info("Verbindung zum OIDC-Anbieter", "schluesselaustausch", c.CurveID.String(), "post_quanten", hybrid)
		}
		if require && !hybrid {
			return fmt.Errorf("OIDC_REQUIRE_PQ ist an, der Anbieter bietet aber nur %s", c.CurveID)
		}
		return nil
	}
}

// discover lädt die Daten des Anbieters beim ersten Bedarf. So startet gymdeck auch, wenn er gerade nicht erreichbar ist.
func (o *oidcClient) discover(ctx context.Context) (*provider, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, nil
	}
	// Kurz merken, sonst warten bei einem Ausfall alle Anfragen nacheinander auf die Zeitüberschreitung.
	if o.err != nil && time.Now().Before(o.retryAt) {
		return nil, o.err
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, o.http), o.cfg.Issuer)
	if err != nil {
		o.err, o.retryAt = fmt.Errorf("OIDC-Anbieter: %w", err), time.Now().Add(o.pause)
		return nil, o.err
	}
	found := &provider{Provider: p}
	if err := p.Claims(found); err != nil {
		return nil, fmt.Errorf("OIDC-Anbieter: %w", err)
	}
	o.provider = found
	return found, nil
}

func (o *oidcClient) oauth(p *provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, RedirectURL: o.cfg.RedirectURL,
		Endpoint: p.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile"},
	}
}

// flow begleitet eine Anmeldung. Er steckt verschlüsselt in einem Cookie und bindet sie so an diesen Browser.
type flow struct {
	State, Nonce, Verifier string
	LinkUser               string // gesetzt, wenn ein angemeldeter Benutzer verknüpft
	Expires                int64
}

const flowPurpose = "oidc-flow"

func (s *Service) OIDCEnabled() bool { return s.oidc != nil }

// StartOIDC liefert die Adresse beim Anbieter und den Inhalt für das Cookie.
func (s *Service) StartOIDC(ctx context.Context) (target, cookie string, err error) {
	return s.startFlow(ctx, "")
}

// StartLink verknüpft das Konto des angemeldeten Benutzers. Das Passwort schützt davor, dass jemand am
// offenen Gerät einen dauerhaften Zugang einrichtet.
func (s *Service) StartLink(ctx context.Context, u store.User, password string) (target, cookie string, err error) {
	if s.oidc == nil {
		return "", "", ErrOIDCOff
	}
	if err := s.confirm(ctx, u, password); err != nil {
		return "", "", err
	}
	return s.startFlow(ctx, u.ID)
}

func (s *Service) startFlow(ctx context.Context, linkUser string) (target, cookie string, err error) {
	if s.oidc == nil {
		return "", "", ErrOIDCOff
	}
	p, err := s.oidc.discover(ctx)
	if err != nil {
		return "", "", err
	}
	f := flow{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), LinkUser: linkUser, Expires: s.now().Add(FlowTTL).Unix()}
	raw, err := json.Marshal(f)
	if err != nil {
		return "", "", err
	}
	target = s.oidc.oauth(p).AuthCodeURL(f.State, oidc.Nonce(f.Nonce), oauth2.S256ChallengeOption(f.Verifier))
	return target, base64.RawURLEncoding.EncodeToString(s.box.seal(flowPurpose, raw)), nil
}

// OIDCResult ist das Ergebnis einer Rückkehr vom Anbieter.
type OIDCResult struct {
	User    store.User
	IDToken string
	Linked  bool // Konto wurde verknüpft, die bestehende Sitzung läuft weiter
}

// FinishOIDC prüft die Rückkehr vom Anbieter. current ist der angemeldete Benutzer oder leer.
func (s *Service) FinishOIDC(ctx context.Context, cookie string, q url.Values, current store.User) (OIDCResult, error) {
	var none OIDCResult
	if s.oidc == nil {
		return none, ErrOIDCOff
	}
	f, err := s.openFlow(cookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.State)) != 1 {
		return none, ErrOIDCFlow
	}
	if f.LinkUser != "" && f.LinkUser != current.ID {
		return none, ErrOIDCFlow
	}
	p, err := s.oidc.discover(ctx)
	if err != nil {
		return none, err
	}
	// RFC 9207: Die Antwort muss vom erwarteten Anbieter stammen.
	if iss := q.Get("iss"); (iss != "" || p.IssParam) && iss != s.oidc.cfg.Issuer {
		return none, ErrOIDCFlow
	}
	if q.Get("error") != "" {
		return none, ErrOIDCCancelled
	}

	ctx = oidc.ClientContext(ctx, s.oidc.http)
	tokens, err := s.oidc.oauth(p).Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.Verifier))
	if err != nil {
		return none, fmt.Errorf("OIDC-Code einlösen: %w", err)
	}
	raw, ok := tokens.Extra("id_token").(string)
	if !ok {
		return none, errors.New("OIDC-Antwort ohne ID-Token")
	}
	idToken, err := p.Verifier(&oidc.Config{ClientID: s.oidc.cfg.ClientID, Now: s.now}).Verify(ctx, raw)
	if err != nil {
		return none, fmt.Errorf("ID-Token prüfen: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(f.Nonce)) != 1 {
		return none, ErrOIDCFlow
	}

	if f.LinkUser != "" {
		return OIDCResult{User: current, Linked: true}, s.db.LinkIdentity(ctx, idToken.Issuer, idToken.Subject, current.ID, s.now())
	}
	u, err := s.db.UserByIdentity(ctx, idToken.Issuer, idToken.Subject)
	if errors.Is(err, store.ErrNotFound) {
		return none, ErrOIDCUnknown
	}
	return OIDCResult{User: u, IDToken: raw}, err
}

func (s *Service) openFlow(cookie string) (flow, error) {
	var f flow
	sealed, err := base64.RawURLEncoding.DecodeString(cookie)
	if err != nil {
		return f, err
	}
	raw, err := s.box.open(flowPurpose, sealed)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, err
	}
	if s.now().Unix() >= f.Expires {
		return f, ErrOIDCFlow
	}
	return f, nil
}

func (s *Service) OIDCLinked(ctx context.Context, userID string) (bool, error) {
	if s.oidc == nil {
		return false, nil
	}
	return s.db.IdentityLinked(ctx, s.oidc.cfg.Issuer, userID)
}

func (s *Service) UnlinkOIDC(ctx context.Context, u store.User, password string) error {
	if s.oidc == nil {
		return ErrOIDCOff
	}
	if on, err := s.PasswordLogin(ctx); err != nil {
		return err
	} else if !on {
		return ErrPasswordOff // sonst käme man nicht mehr hinein
	}
	if err := s.confirm(ctx, u, password); err != nil {
		return err
	}
	return s.db.UnlinkIdentity(ctx, s.oidc.cfg.Issuer, u.ID)
}

// PasswordLogin sagt, ob die Anmeldung mit Passwort möglich ist. Abschalten wirkt erst, wenn ein Admin
// verknüpft ist, sonst würde man sich aussperren.
func (s *Service) PasswordLogin(ctx context.Context) (bool, error) {
	if !s.passwordOff || s.oidc == nil {
		return true, nil
	}
	linked, err := s.db.AdminLinked(ctx, s.oidc.cfg.Issuer)
	return !linked, err
}

// LogoutURL führt zur Abmeldung beim Anbieter. Leer heißt: Es genügt, die eigene Sitzung zu beenden.
func (s *Service) LogoutURL(ctx context.Context, x store.Session) string {
	if s.oidc == nil || x.IDToken == nil {
		return ""
	}
	hint, err := s.box.open("id-token:"+x.ID, x.IDToken)
	if err != nil {
		return ""
	}
	p, err := s.oidc.discover(ctx)
	if err != nil || p.EndSession == "" {
		return ""
	}
	target, err := url.Parse(p.EndSession)
	if err != nil {
		return ""
	}
	q := target.Query()
	q.Set("id_token_hint", string(hint))
	q.Set("client_id", s.oidc.cfg.ClientID)
	q.Set("post_logout_redirect_uri", s.oidc.cfg.LogoutURL)
	target.RawQuery = q.Encode()
	return target.String()
}
