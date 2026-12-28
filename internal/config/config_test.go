package config

import (
	"maps"
	"net/netip"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDefaults(t *testing.T) {
	c, err := load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != "/data" || c.MapDir != "/karte" || c.Port != 8080 || len(c.TrustedProxies) != 0 || c.PingURL != "" {
		t.Fatalf("unerwartete Standardwerte: %+v", c)
	}
}

func TestMapDir(t *testing.T) {
	if c, err := load(env(map[string]string{"MAP_DIR": "/srv/karte"})); err != nil || c.MapDir != "/srv/karte" {
		t.Fatal(c, err)
	}
}

func TestTrustedProxies(t *testing.T) {
	c, err := load(env(map[string]string{"TRUSTED_PROXIES": " 192.0.2.7, 198.51.100.9/24 ,"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.7/32"), netip.MustParsePrefix("198.51.100.0/24")}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[0] != want[0] || c.TrustedProxies[1] != want[1] {
		t.Fatalf("bekommen %v, erwartet %v", c.TrustedProxies, want)
	}
}

func TestInvalid(t *testing.T) {
	for k, v := range map[string]string{
		"PORT": "99999", "LOG_LEVEL": "laut", "TRUSTED_PROXIES": "mgmt", "HC_PING_URL": "geheime-kennung",
	} {
		_, err := load(env(map[string]string{k: v}))
		if err == nil {
			t.Errorf("%s=%s: Fehler erwartet", k, v)
			continue
		}
		if k == "HC_PING_URL" && strings.Contains(err.Error(), v) {
			t.Error("die Ping-URL darf nicht in der Fehlermeldung stehen")
		}
	}
}

func TestSecretKey(t *testing.T) {
	c, err := load(env(map[string]string{"GYMDECK_SECRET_KEY": strings.Repeat("A", 43) + "="}))
	if err != nil || len(c.SecretKey) != 32 {
		t.Fatal(len(c.SecretKey), err)
	}
	for _, bad := range []string{"geheimer-wert", "QUJD"} {
		if _, err := load(env(map[string]string{"GYMDECK_SECRET_KEY": bad})); err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("Fehler ohne den Wert erwartet, bekommen %v", err)
		}
	}
}

func TestOIDC(t *testing.T) {
	full := map[string]string{
		"GYMDECK_BASE_URL": "https://gymdeck.example.org/", "GYMDECK_SECRET_KEY": strings.Repeat("A", 43) + "=",
		"OIDC_ISSUER": "https://id.example.org", "OIDC_CLIENT_ID": "gymdeck", "OIDC_CLIENT_SECRET": "erfunden", "PASSWORD_LOGIN": "false",
	}
	c, err := load(env(full))
	if err != nil || c.OIDC == nil || c.BaseURL != "https://gymdeck.example.org" || c.PasswordLogin || c.OIDC.RequirePQ {
		t.Fatalf("%+v %v", c, err)
	}
	for k, v := range map[string]string{
		"OIDC_CLIENT_SECRET": "", "GYMDECK_SECRET_KEY": "", "OIDC_ISSUER": "http://id.example.org", "PASSWORD_LOGIN": "nein",
		"GYMDECK_BASE_URL": "https://gymdeck.example.org/pfad",
	} {
		bad := maps.Clone(full)
		bad[k] = v
		if _, err := load(env(bad)); err == nil {
			t.Errorf("%s=%q: Fehler erwartet", k, v)
		}
	}
}
