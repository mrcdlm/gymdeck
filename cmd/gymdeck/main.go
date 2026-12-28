// gymdeck: selbst gehostete Trainings-Web-App.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // Zeitzonen auch ohne Dateien im Image

	"github.com/mrcdlm/gymdeck/internal/api"
	"github.com/mrcdlm/gymdeck/internal/auth"
	"github.com/mrcdlm/gymdeck/internal/config"
	"github.com/mrcdlm/gymdeck/internal/store"
	"github.com/mrcdlm/gymdeck/web"
)

// version setzt der Image-Build über -ldflags.
var version = "dev"

const usage = `Aufruf: gymdeck <befehl>

  serve                      Server starten (Standard)
  healthcheck                prüfen, ob der Server antwortet
  backup                     geprüfte Kopie der Datenbank anlegen
  reset-password <benutzer>  neues Passwort setzen, zweiten Faktor und Pocket ID entfernen, alle Geräte abmelden
  version                    Version ausgeben
`

func main() {
	syscall.Umask(0o077) // Datenbank und Backups nur für den eigenen Benutzer lesbar

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "version" {
		fmt.Println(version)
		return
	}
	cfg, err := config.Load()
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		switch cmd {
		case "serve":
			err = serve(ctx, cfg)
		case "healthcheck":
			err = healthcheck(ctx, cfg)
		case "backup":
			err = backup(ctx, cfg)
		case "reset-password":
			if len(os.Args) != 3 {
				fmt.Fprint(os.Stderr, usage)
				os.Exit(2)
			}
			err = resetPassword(ctx, cfg, os.Args[2])
		default:
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fehler:", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, cfg config.Config) error {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	db, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	options := auth.Options{SecretKey: cfg.SecretKey, PasswordOff: !cfg.PasswordLogin, Log: log}
	if o := cfg.OIDC; o != nil {
		options.OIDC = &auth.OIDCConfig{
			Issuer: o.Issuer, ClientID: o.ClientID, ClientSecret: o.ClientSecret, RequirePQ: o.RequirePQ,
			RedirectURL: cfg.BaseURL + "/auth/callback", LogoutURL: cfg.BaseURL + "/",
		}
	}
	logins, err := auth.New(ctx, db, options)
	if err != nil {
		return err
	}
	if code := logins.SetupCode(); code != "" {
		log.Info("Noch kein Konto vorhanden. Der Einrichtungscode gilt bis zum Neustart", "code", code)
	}
	if !logins.TOTPAvailable() {
		log.Warn("GYMDECK_SECRET_KEY fehlt: Der zweite Faktor lässt sich nicht einrichten")
	}

	srv := &http.Server{
		Addr: ":" + strconv.Itoa(cfg.Port),
		Handler: api.New(api.Options{
			Version: version, DB: db, Store: db, Auth: logins, Frontend: web.Dist(), MapDir: cfg.MapDir, TrustedProxies: cfg.TrustedProxies, Log: log,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	backupsDone := make(chan struct{})
	bctx, stopBackups := context.WithCancel(ctx)
	go func() {
		defer close(backupsDone)
		dailyBackups(bctx, log, db, cfg.PingURL)
	}()
	defer func() { stopBackups(); <-backupsDone }()

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("gymdeck gestartet", "version", version, "port", cfg.Port)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("gymdeck wird beendet")
	sctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func dailyBackups(ctx context.Context, log *slog.Logger, db *store.Store, pingURL string) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		due, err := db.DailyDue(time.Now())
		if err == nil && due {
			_, err = db.Backup(ctx, store.KindDaily)
			if err == nil {
				log.Info("Tägliches Backup angelegt")
				ping(ctx, log, pingURL)
			}
		}
		if err != nil && ctx.Err() == nil {
			log.Error("Tägliches Backup fehlgeschlagen", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// ping meldet den Erfolg an Healthchecks. Die Adresse ist geheim und landet deshalb nie im Log.
func ping(ctx context.Context, log *slog.Logger, url string) {
	if url == "" {
		return
	}
	if err := get(ctx, url, 10*time.Second); err != nil {
		log.Warn("Meldung an Healthchecks fehlgeschlagen")
	}
}

func healthcheck(ctx context.Context, cfg config.Config) error {
	return get(ctx, fmt.Sprintf("http://127.0.0.1:%d/healthz", cfg.Port), 4*time.Second)
}

func get(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Status %d", resp.StatusCode)
	}
	return nil
}

func backup(ctx context.Context, cfg config.Config) error {
	db, err := store.OpenExisting(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	path, err := db.Backup(ctx, store.KindManual)
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func resetPassword(ctx context.Context, cfg config.Config, name string) error {
	db, err := store.OpenExisting(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	// Ohne Passwort-Login bleibt Pocket ID verknüpft, sonst käme man nicht mehr hinein.
	unlink := cfg.PasswordLogin || cfg.OIDC == nil
	password, err := auth.ResetPassword(ctx, db, name, unlink)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("Benutzer %q gibt es nicht", name)
	}
	if err != nil {
		return err
	}
	fmt.Println("Neues Passwort:", password)
	fmt.Println("Der zweite Faktor ist aus und alle Geräte sind abgemeldet. Bitte nach dem Anmelden ein eigenes Passwort setzen.")
	if unlink {
		fmt.Println("Eine Verknüpfung mit Pocket ID ist gelöst.")
	} else {
		fmt.Println("ACHTUNG: Eine Verknüpfung mit Pocket ID besteht weiter, weil PASSWORD_LOGIN=false gesetzt ist.")
	}
	return nil
}
