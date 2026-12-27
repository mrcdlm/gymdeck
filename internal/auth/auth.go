// Package auth enthält Anmeldung, zweiten Faktor, Sitzungen und Einladungen.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mrcdlm/gymdeck/internal/store"
)

const (
	SessionTTL    = 90 * 24 * time.Hour
	InviteTTL     = 48 * time.Hour
	touchInterval = time.Hour
	hashWait      = 10 * time.Second

	minPassword   = 12
	maxPassword   = 256
	recoveryCodes = 10
	maxUserAgent  = 256
)

var (
	ErrCredentials  = errors.New("Benutzername oder Passwort stimmt nicht")
	ErrPassword     = errors.New("Das Passwort stimmt nicht")
	ErrCode         = errors.New("Der Code stimmt nicht")
	ErrCodeRequired = errors.New("Code aus der Authenticator-App nötig")
	ErrSetupCode    = errors.New("Der Einrichtungscode stimmt nicht")
	ErrInvite       = errors.New("Die Einladung ist ungültig oder abgelaufen")
	ErrNameRules    = errors.New("Benutzername: 2 bis 32 Zeichen, nur A–Z, Ziffern, Punkt, Binde- und Unterstrich")
	ErrShort        = fmt.Errorf("Das Passwort braucht mindestens %d Zeichen", minPassword)
	ErrLong         = errors.New("Das Passwort ist zu lang")
	ErrNoKey        = errors.New("Der zweite Faktor braucht GYMDECK_SECRET_KEY in der .env")
	ErrTOTPActive   = errors.New("Der zweite Faktor ist schon eingerichtet")
	ErrTOTPPending  = errors.New("Bitte die Einrichtung des zweiten Faktors neu starten")
	ErrBusy         = errors.New("Der Server ist gerade ausgelastet, bitte gleich noch einmal versuchen")
	ErrSelf         = errors.New("Das eigene Konto lässt sich hier nicht ändern")
)

// WaitError: zu viele Fehlversuche.
type WaitError struct{ Wait time.Duration }

func (e *WaitError) Error() string {
	return fmt.Sprintf("Zu viele Versuche. Bitte in %d Sekunden noch einmal", e.Seconds())
}

func (e *WaitError) Seconds() int { return int(e.Wait/time.Second) + 1 }

// Client beschreibt, woher eine Anfrage kommt.
type Client struct {
	IP        netip.Addr
	UserAgent string
	Device    string // Kennzeichen eines bekannten Geräts, siehe KnownDevice
}

type Service struct {
	db          *store.Store
	box         *box        // nil ohne GYMDECK_SECRET_KEY
	oidc        *oidcClient // nil = aus
	passwordOff bool        // PASSWORD_LOGIN=false, siehe PasswordLogin
	throttle    *throttle
	hashSlot    chan struct{} // nur eine Passwortprüfung gleichzeitig, jede braucht 32 MiB
	dummyHash   string
	setupCode   string // leer, sobald es ein Konto gibt
	now         func() time.Time
}

type Options struct {
	SecretKey   []byte      // 32 Bytes oder leer
	OIDC        *OIDCConfig // braucht SecretKey
	PasswordOff bool
	Log         *slog.Logger
}

// New bereitet die Anmeldung vor. Ohne Konto entsteht ein Einrichtungscode, siehe SetupCode.
func New(ctx context.Context, db *store.Store, o Options) (*Service, error) {
	b, err := newBox(o.SecretKey)
	if err != nil {
		return nil, err
	}
	if o.OIDC != nil && b == nil {
		return nil, errors.New("OIDC braucht GYMDECK_SECRET_KEY")
	}
	hasUsers, err := db.HasUsers(ctx)
	if err != nil {
		return nil, err
	}
	s := &Service{
		db: db, box: b, throttle: newThrottle(), hashSlot: make(chan struct{}, 1),
		dummyHash: hashPassword(rand.Text()), now: time.Now, passwordOff: o.PasswordOff,
	}
	if o.OIDC != nil {
		s.oidc = newOIDC(*o.OIDC, o.Log)
	}
	debug.FreeOSMemory() // Speicher der Hash-Berechnung oben
	if !hasUsers {
		s.setupCode = group(rand.Text()[:12])
	}
	return s, nil
}

// SetupCode ist der Code für das erste Konto. Er gilt bis zum Neustart und gehört nur ins Container-Log.
func (s *Service) SetupCode() string { return s.setupCode }

func (s *Service) TOTPAvailable() bool { return s.box != nil }

func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	has, err := s.db.HasUsers(ctx)
	return !has, err
}

// Setup legt das erste Konto als Admin an.
func (s *Service) Setup(ctx context.Context, code, name, password string, c Client) (store.User, error) {
	if needed, err := s.SetupNeeded(ctx); err != nil {
		return store.User{}, err
	} else if !needed {
		return store.User{}, store.ErrSetupDone
	}
	ip := ipKey(c)
	if wait := s.throttle.begin(s.now(), ip); wait > 0 {
		return store.User{}, &WaitError{wait}
	}
	if s.setupCode == "" || subtle.ConstantTimeCompare([]byte(plain(code)), []byte(plain(s.setupCode))) != 1 {
		return store.User{}, ErrSetupCode
	}
	s.throttle.undo(ip)
	u, err := s.newUser(ctx, name, password)
	if err != nil {
		return u, err
	}
	u.Admin = true
	return u, s.db.CreateFirstUser(ctx, u)
}

func (s *Service) newUser(ctx context.Context, name, password string) (store.User, error) {
	name = strings.TrimSpace(name)
	if !nameRules.MatchString(name) {
		return store.User{}, ErrNameRules
	}
	hash, err := s.hash(ctx, password)
	return store.User{ID: NewID(), Name: name, PasswordHash: hash, CreatedAt: s.now()}, err
}

var nameRules = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,31}$`)

func checkPassword(password string) error {
	if utf8.RuneCountInString(password) < minPassword {
		return ErrShort
	}
	if len(password) > maxPassword {
		return ErrLong
	}
	return nil
}

func (s *Service) hash(ctx context.Context, password string) (string, error) {
	if err := checkPassword(password); err != nil {
		return "", err
	}
	release, err := s.slot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return hashPassword(password), nil
}

func (s *Service) verify(ctx context.Context, hash, password string) (bool, error) {
	release, err := s.slot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	// Zu lange Passwörter kann es nicht geben. Gerechnet wird trotzdem, damit die Dauer nichts verrät.
	ok, err := verifyPassword(hash, password[:min(len(password), maxPassword)])
	return ok && len(password) <= maxPassword, err
}

func (s *Service) slot(ctx context.Context) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, hashWait)
	defer cancel()
	select {
	case s.hashSlot <- struct{}{}:
		return func() {
			debug.FreeOSMemory() // sonst behält Go den Speicher noch minutenlang
			<-s.hashSlot
		}, nil
	case <-ctx.Done():
		return nil, ErrBusy
	}
}

// Login prüft Passwort und, falls eingerichtet, den zweiten Faktor. Die Sitzung startet der Aufrufer mit StartSession.
func (s *Service) Login(ctx context.Context, name, password, code string, c Client) (store.User, error) {
	if on, err := s.PasswordLogin(ctx); err != nil {
		return store.User{}, err
	} else if !on {
		return store.User{}, ErrPasswordOff
	}
	name = strings.TrimSpace(name)
	u, err := s.db.UserByName(ctx, name)
	hash := u.PasswordHash
	if errors.Is(err, store.ErrNotFound) {
		hash = s.dummyHash
	} else if err != nil {
		return store.User{}, err
	}
	ip, account := ipKey(c), s.loginKey(strings.ToLower(name[:min(len(name), 64)]), u, c)
	if wait := s.throttle.begin(s.now(), ip, account); wait > 0 {
		return store.User{}, &WaitError{wait}
	}
	ok, verr := s.verify(ctx, hash, password)
	if verr != nil {
		s.throttle.undo(ip, account)
		return store.User{}, verr
	}
	if !ok || err != nil {
		return store.User{}, ErrCredentials
	}
	if u.TOTPSecret != nil {
		if strings.TrimSpace(code) == "" {
			s.throttle.undo(ip, account)
			return store.User{}, ErrCodeRequired
		}
		if err := s.checkSecondFactor(ctx, u, code); err != nil {
			return store.User{}, err
		}
	}
	s.throttle.undo(ip)
	s.throttle.reset(account)
	return u, nil
}

// checkSecondFactor nimmt einen Code der App oder einen Wiederherstellungscode. Beide gelten nur einmal.
func (s *Service) checkSecondFactor(ctx context.Context, u store.User, code string) error {
	code = plain(code)
	var err error
	if len(code) == 6 {
		var secret []byte
		if secret, err = s.openTOTP(u.ID, u.TOTPSecret); err != nil {
			return err
		}
		step, ok := matchTOTP(secret, code, s.now())
		if !ok {
			return ErrCode
		}
		err = s.db.UseTOTPStep(ctx, u.ID, step)
	} else {
		err = s.db.UseRecoveryCode(ctx, u.ID, digest(code))
	}
	if errors.Is(err, store.ErrNotFound) {
		return ErrCode
	}
	return err
}

func (s *Service) openTOTP(userID string, sealed []byte) ([]byte, error) {
	if s.box == nil {
		return nil, ErrNoKey
	}
	secret, err := s.box.open("totp:"+userID, sealed)
	if err != nil {
		return nil, errors.New("TOTP-Geheimnis lässt sich nicht entschlüsseln, passt GYMDECK_SECRET_KEY?")
	}
	return secret, nil
}

// StartSession legt eine Sitzung an. Nur der Rückgabewert enthält das Token, gespeichert wird der Hash.
// idToken stammt vom OIDC-Anbieter und ist sonst leer.
func (s *Service) StartSession(ctx context.Context, userID, idToken string, c Client) (string, error) {
	token, id, now := rand.Text(), NewID(), s.now()
	var sealed []byte
	if idToken != "" {
		sealed = s.box.seal("id-token:"+id, []byte(idToken))
	}
	return token, s.db.CreateSession(ctx, digest(token), store.Session{
		IDToken: sealed, ID: id, UserID: userID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionTTL),
		UserAgent: cut(c.UserAgent, maxUserAgent), IP: c.IP.String(),
	})
}

// Authenticate findet die Sitzung zum Token. renewed heißt: Laufzeit verlängert, Cookie neu setzen.
func (s *Service) Authenticate(ctx context.Context, token string, c Client) (x store.Session, u store.User, renewed bool, err error) {
	now := s.now()
	x, u, err = s.db.SessionByToken(ctx, digest(token), now)
	if err != nil || now.Sub(x.LastSeenAt) < touchInterval {
		return x, u, false, err
	}
	return x, u, true, s.db.TouchSession(ctx, x.ID, c.IP.String(), now, now.Add(SessionTTL))
}

// confirm fragt das Passwort vor heiklen Änderungen noch einmal ab.
func (s *Service) confirm(ctx context.Context, u store.User, password string) error {
	key := throttleKey{"konto:" + u.ID, limitAccount}
	if wait := s.throttle.begin(s.now(), key); wait > 0 {
		return &WaitError{wait}
	}
	ok, err := s.verify(ctx, u.PasswordHash, password)
	if err != nil {
		s.throttle.undo(key)
		return err
	}
	if !ok {
		return ErrPassword
	}
	s.throttle.reset(key)
	return nil
}

// ChangePassword beendet alle anderen Sitzungen.
func (s *Service) ChangePassword(ctx context.Context, u store.User, sessionID, current, next string) error {
	if err := checkPassword(next); err != nil {
		return err
	}
	if err := s.confirm(ctx, u, current); err != nil {
		return err
	}
	hash, err := s.hash(ctx, next)
	if err != nil {
		return err
	}
	return s.db.SetPassword(ctx, u.ID, hash, sessionID)
}

// ResetPassword ist der Notfallweg über die Kommandozeile und gibt das neue Passwort zurück. unlink siehe store.ResetLogin.
func ResetPassword(ctx context.Context, db *store.Store, name string, unlink bool) (string, error) {
	u, err := db.UserByName(ctx, name)
	if err != nil {
		return "", err
	}
	password := randomPassword()
	return password, db.ResetLogin(ctx, u.ID, hashPassword(password), unlink)
}

// StartTOTP erzeugt ein Geheimnis. Aktiv wird es erst mit ConfirmTOTP.
func (s *Service) StartTOTP(ctx context.Context, u store.User, password string) (secret, uri string, err error) {
	if s.box == nil {
		return "", "", ErrNoKey
	}
	if u.TOTPSecret != nil {
		return "", "", ErrTOTPActive
	}
	if err := s.confirm(ctx, u, password); err != nil {
		return "", "", err
	}
	raw := make([]byte, totpSecretLen)
	_, _ = rand.Read(raw)
	if err := s.db.SetTOTPPending(ctx, u.ID, s.box.seal("totp:"+u.ID, raw)); err != nil {
		return "", "", err
	}
	return b32.EncodeToString(raw), totpURI(raw, u.Name), nil
}

// ConfirmTOTP schaltet den zweiten Faktor ein und liefert die Wiederherstellungscodes, die nur einmal sichtbar sind.
func (s *Service) ConfirmTOTP(ctx context.Context, u store.User, code string) ([]string, error) {
	if u.TOTPPending == nil {
		return nil, ErrTOTPPending
	}
	secret, err := s.openTOTP(u.ID, u.TOTPPending)
	if err != nil {
		return nil, err
	}
	step, ok := matchTOTP(secret, plain(code), s.now())
	if !ok {
		return nil, ErrCode
	}
	codes, hashes := make([]string, recoveryCodes), make([][]byte, recoveryCodes)
	for i := range codes {
		raw := rand.Text()[:16]
		codes[i], hashes[i] = group(raw), digest(raw)
	}
	err = s.db.ActivateTOTP(ctx, u.ID, u.TOTPPending, step, hashes)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrTOTPPending
	}
	return codes, err
}

func (s *Service) DisableTOTP(ctx context.Context, u store.User, password string) error {
	if err := s.confirm(ctx, u, password); err != nil {
		return err
	}
	return s.db.DisableTOTP(ctx, u.ID)
}

// Invite erzeugt einen Einmal-Link-Code für ein weiteres Konto ohne Admin-Rechte.
func (s *Service) Invite(ctx context.Context, admin store.User) (token string, expires time.Time, err error) {
	token, now := rand.Text(), s.now()
	expires = now.Add(InviteTTL)
	return token, expires, s.db.CreateInvite(ctx, digest(token), admin.ID, now, expires)
}

func (s *Service) AcceptInvite(ctx context.Context, token, name, password string, c Client) (store.User, error) {
	ip := ipKey(c)
	if wait := s.throttle.begin(s.now(), ip); wait > 0 {
		return store.User{}, &WaitError{wait}
	}
	// Vorab prüfen, damit Fremde keine teuren Passwort-Hashes auslösen können.
	if ok, err := s.db.InviteValid(ctx, digest(token), s.now()); err != nil {
		return store.User{}, err
	} else if !ok {
		return store.User{}, ErrInvite
	}
	s.throttle.undo(ip)
	u, err := s.newUser(ctx, name, password)
	if err != nil {
		return u, err
	}
	err = s.db.RedeemInvite(ctx, digest(token), u)
	if errors.Is(err, store.ErrNotFound) {
		err = ErrInvite
	}
	return u, err
}

// confirmFor fragt vor Eingriffen in fremde Konten das Passwort des Admins ab. So genügt ein offenes Gerät dafür nicht.
func (s *Service) confirmFor(ctx context.Context, admin store.User, password, id string) error {
	if id == admin.ID {
		return ErrSelf
	}
	return s.confirm(ctx, admin, password)
}

func (s *Service) DeleteUser(ctx context.Context, admin store.User, password, id string) error {
	if err := s.confirmFor(ctx, admin, password, id); err != nil {
		return err
	}
	return s.db.DeleteUser(ctx, id)
}

func (s *Service) SetAdmin(ctx context.Context, admin store.User, password, id string, value bool) error {
	if err := s.confirmFor(ctx, admin, password, id); err != nil {
		return err
	}
	return s.db.SetAdmin(ctx, id, value)
}

// ResetUser hilft jemandem, der nicht mehr hineinkommt: neues Passwort, zweiter Faktor aus, alle Geräte abgemeldet.
// Pocket ID wird gelöst, außer die Anmeldung mit Passwort ist abgeschaltet: Dann käme man gar nicht mehr hinein.
func (s *Service) ResetUser(ctx context.Context, admin store.User, password, id string) (string, error) {
	if err := s.confirmFor(ctx, admin, password, id); err != nil {
		return "", err
	}
	unlink, err := s.PasswordLogin(ctx)
	if err != nil {
		return "", err
	}
	fresh := randomPassword()
	hash, err := s.hash(ctx, fresh)
	if err != nil {
		return "", err
	}
	return fresh, s.db.ResetLogin(ctx, id, hash, unlink)
}

// CreateToken legt einen Schlüssel für eine Datenquelle an. Lesbar ist er nur jetzt.
func (s *Service) CreateToken(ctx context.Context, userID, name, source string) (string, error) {
	token := "gymdeck_" + rand.Text()
	return token, s.db.CreateToken(ctx, digest(token), store.Token{ID: NewID(), UserID: userID, Name: name, Source: source, CreatedAt: s.now()})
}

// Token findet einen Schlüssel. Er ist zufällig und lang genug, deshalb braucht es keine Bremse gegen Ausprobieren.
func (s *Service) Token(ctx context.Context, token string) (store.Token, error) {
	return s.db.TokenByHash(ctx, digest(token))
}

func randomPassword() string { return strings.ToLower(group(rand.Text()[:20])) }

// ipKey fasst IPv6 je /64 zusammen, denn so viele Adressen hat jeder Anschluss.
func ipKey(c Client) throttleKey {
	ip := c.IP.WithZone("")
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			ip = p.Addr()
		}
	}
	return throttleKey{"ip:" + ip.String(), limitIP}
}

// digest genügt für Tokens und Codes, weil sie zufällig und lang sind. Passwörter brauchen Argon2.
func digest(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

// group setzt zur besseren Lesbarkeit alle vier Zeichen einen Strich, plain entfernt sie wieder.
func group(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func plain(s string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(s)))
}

func cut(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}

// NewID erzeugt eine zufällige UUID (Version 4).
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (s *Service) Users(ctx context.Context) ([]store.User, error) { return s.db.Users(ctx) }

func (s *Service) Sessions(ctx context.Context, userID string) ([]store.Session, error) {
	return s.db.Sessions(ctx, userID, s.now())
}

func (s *Service) EndSession(ctx context.Context, userID, id string) error {
	return s.db.DeleteSession(ctx, userID, id)
}

func (s *Service) EndOtherSessions(ctx context.Context, userID, keep string) error {
	return s.db.DeleteOtherSessions(ctx, userID, keep)
}

func (s *Service) EndSessionByToken(ctx context.Context, token string) error {
	return s.db.DeleteSessionByToken(ctx, digest(token))
}
