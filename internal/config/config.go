// Package config liest die Einstellungen aus Umgebungsvariablen.
package config

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DataDir string
	// MapDir enthält die Kartendaten. Fehlen sie, zeigt gymdeck Strecken ohne Karte.
	MapDir         string
	Port           int
	LogLevel       slog.Level
	TrustedProxies []netip.Prefix
	// PingURL wird nach dem täglichen Backup aufgerufen (Healthchecks), leer = aus.
	PingURL string
	// SecretKey verschlüsselt Geheimnisse in der Datenbank (AES-256), leer = kein zweiter Faktor möglich.
	SecretKey []byte
	// BaseURL ist die öffentliche Adresse, z. B. https://gymdeck.example.org. Nötig für OIDC.
	BaseURL string
	OIDC    *OIDC // nil = aus
	// PasswordLogin ist nur zusammen mit OIDC abschaltbar.
	PasswordLogin bool
}

type OIDC struct {
	Issuer, ClientID, ClientSecret string
	RequirePQ                      bool
}

func Load() (Config, error) { return load(os.Getenv) }

func load(getenv func(string) string) (Config, error) {
	c := Config{DataDir: "/data", MapDir: "/karte", Port: 8080, LogLevel: slog.LevelInfo, PasswordLogin: true}

	if v := getenv("DATA_DIR"); v != "" {
		c.DataDir = v
	}
	if v := getenv("MAP_DIR"); v != "" {
		c.MapDir = v
	}
	if v := getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			return c, fmt.Errorf("PORT: %q ist kein gültiger Port", v)
		}
		c.Port = p
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return c, fmt.Errorf("LOG_LEVEL: %q ist unbekannt (debug, info, warn, error)", v)
		}
	}
	for part := range strings.SplitSeq(getenv("TRUSTED_PROXIES"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := parsePrefix(part)
		if err != nil {
			return c, fmt.Errorf("TRUSTED_PROXIES: %q ist keine IP und kein Netz", part)
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	if v := getenv("HC_PING_URL"); v != "" {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			// Wert nicht ausgeben: Die Ping-URL enthält eine geheime Kennung.
			return c, fmt.Errorf("HC_PING_URL ist keine gültige http(s)-Adresse")
		}
		c.PingURL = v
	}
	if v := getenv("GYMDECK_SECRET_KEY"); v != "" {
		key, err := base64.StdEncoding.DecodeString(v)
		if err != nil || len(key) != 32 {
			// Wert nicht ausgeben, er ist geheim.
			return c, fmt.Errorf("GYMDECK_SECRET_KEY muss aus 32 Bytes in Base64 bestehen (openssl rand -base64 32)")
		}
		c.SecretKey = key
	}
	return c, c.loadOIDC(getenv)
}

func (c *Config) loadOIDC(getenv func(string) string) error {
	if v := getenv("GYMDECK_BASE_URL"); v != "" {
		if !isOrigin(v) {
			return fmt.Errorf("GYMDECK_BASE_URL: %q muss wie https://gymdeck.example.org aussehen", v)
		}
		c.BaseURL = strings.TrimSuffix(v, "/")
	}
	o := OIDC{Issuer: getenv("OIDC_ISSUER"), ClientID: getenv("OIDC_CLIENT_ID"), ClientSecret: getenv("OIDC_CLIENT_SECRET")}
	var err error
	if o.RequirePQ, err = boolean(getenv, "OIDC_REQUIRE_PQ", false); err != nil {
		return err
	}
	if c.PasswordLogin, err = boolean(getenv, "PASSWORD_LOGIN", true); err != nil {
		return err
	}
	switch {
	case o.Issuer == "" && o.ClientID == "" && o.ClientSecret == "":
		return nil
	case o.Issuer == "" || o.ClientID == "" || o.ClientSecret == "":
		return fmt.Errorf("OIDC_ISSUER, OIDC_CLIENT_ID und OIDC_CLIENT_SECRET gehören zusammen, eines davon fehlt")
	case c.BaseURL == "" || c.SecretKey == nil:
		return fmt.Errorf("OIDC braucht GYMDECK_BASE_URL und GYMDECK_SECRET_KEY")
	}
	if u, err := url.Parse(o.Issuer); err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("OIDC_ISSUER: %q ist keine https-Adresse", o.Issuer)
	}
	c.OIDC = &o
	return nil
}

// isOrigin: nur https und Host, ohne Pfad oder Parameter.
func isOrigin(v string) bool {
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Host != "" && strings.TrimSuffix(v, "/") == "https://"+u.Host
}

func boolean(getenv func(string) string, key string, standard bool) (bool, error) {
	switch v := getenv(key); v {
	case "":
		return standard, nil
	case "true", "false":
		return v == "true", nil
	default:
		return standard, fmt.Errorf("%s: %q ist weder true noch false", key, v)
	}
}

func parsePrefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		return p.Masked(), err
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a, a.BitLen()), nil
}
