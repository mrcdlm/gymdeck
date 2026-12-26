// Package fakeidp ist ein OIDC-Anbieter nur für Tests. Er meldet ohne Nachfrage immer Subject an.
package fakeidp

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type Provider struct {
	Issuer, ClientID, ClientSecret, Subject string
	// Change verändert die Angaben im ID-Token, um Angriffe nachzustellen.
	Change func(claims map[string]any)
	Now    func() time.Time

	key   *rsa.PrivateKey
	mu    sync.Mutex
	codes map[string]url.Values
}

func New(issuer, clientID, clientSecret, subject string) (*Provider, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	return &Provider{
		Issuer: issuer, ClientID: clientID, ClientSecret: clientSecret, Subject: subject,
		Now: time.Now, key: key, codes: map[string]url.Values{},
	}, err
}

var b64 = base64.RawURLEncoding

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		reply(w, map[string]any{
			"issuer": p.Issuer, "authorization_endpoint": p.Issuer + "/authorize", "token_endpoint": p.Issuer + "/token",
			"jwks_uri": p.Issuer + "/jwks", "end_session_endpoint": p.Issuer + "/logout",
			"id_token_signing_alg_values_supported": []string{"RS256"}, "authorization_response_iss_parameter_supported": true,
		})
	case "/jwks":
		reply(w, map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "test",
			"n": b64.EncodeToString(p.key.N.Bytes()), "e": b64.EncodeToString(big.NewInt(int64(p.key.E)).Bytes()),
		}}})
	case "/authorize":
		http.Redirect(w, r, p.Authorize(r.URL.Query()), http.StatusSeeOther)
	case "/token":
		p.token(w, r)
	case "/logout":
		http.Redirect(w, r, r.URL.Query().Get("post_logout_redirect_uri"), http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

// Authorize nimmt die Parameter der Anmeldeadresse und liefert die Rückkehradresse mit Code.
func (p *Provider) Authorize(q url.Values) string {
	code := rand.Text()
	p.mu.Lock()
	p.codes[code] = q
	p.mu.Unlock()
	return q.Get("redirect_uri") + "?" + url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {p.Issuer}}.Encode()
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	id, secret, _ := r.BasicAuth()
	p.mu.Lock()
	q, ok := p.codes[r.FormValue("code")]
	delete(p.codes, r.FormValue("code"))
	p.mu.Unlock()
	challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
	if !ok || id != p.ClientID || secret != p.ClientSecret || q.Get("client_id") != id ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != b64.EncodeToString(challenge[:]) ||
		q.Get("redirect_uri") != r.FormValue("redirect_uri") {
		w.WriteHeader(http.StatusBadRequest)
		reply(w, map[string]string{"error": "invalid_grant"})
		return
	}
	now := p.Now()
	claims := map[string]any{
		"iss": p.Issuer, "sub": p.Subject, "aud": id, "nonce": q.Get("nonce"),
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	if p.Change != nil {
		p.Change(claims)
	}
	reply(w, map[string]any{"access_token": rand.Text(), "token_type": "Bearer", "id_token": p.sign(claims)})
}

func (p *Provider) sign(claims map[string]any) string {
	body, _ := json.Marshal(claims)
	text := b64.EncodeToString([]byte(`{"alg":"RS256","kid":"test"}`)) + "." + b64.EncodeToString(body)
	sum := sha256.Sum256([]byte(text))
	sig, _ := rsa.SignPKCS1v15(nil, p.key, crypto.SHA256, sum[:])
	return text + "." + b64.EncodeToString(sig)
}
