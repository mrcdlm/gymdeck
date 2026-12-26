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
	DataDir        string
	Port           int
	LogLevel       slog.Level
	TrustedProxies []netip.Prefix
	// PingURL wird nach dem täglichen Backup aufgerufen (Healthchecks), leer = aus.
	PingURL string
	// SecretKey verschlüsselt Geheimnisse in der Datenbank (AES-256), leer = kein zweiter Faktor möglich.
	SecretKey []byte
}

func Load() (Config, error) { return load(os.Getenv) }

func load(getenv func(string) string) (Config, error) {
	c := Config{DataDir: "/data", Port: 8080, LogLevel: slog.LevelInfo}

	if v := getenv("DATA_DIR"); v != "" {
		c.DataDir = v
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
	return c, nil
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
