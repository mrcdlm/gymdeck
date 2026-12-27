package auth

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrcdlm/gymdeck/internal/store"
)

const goodPassword = "erfunden-und-lang"

var (
	key  = bytes.Repeat([]byte{7}, 32)
	home = Client{IP: netip.MustParseAddr("203.0.113.5"), UserAgent: "Test"}
)

// clock ist eine Uhr, die nur auf Befehl weiterläuft.
type clock struct{ t time.Time }

func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func service(t *testing.T) (*Service, *clock) {
	t.Helper()
	db, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := New(t.Context(), db, Options{SecretKey: key})
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}
	s.now = func() time.Time { return c.t }
	return s, c
}

func withAdmin(t *testing.T) (*Service, *clock, store.User) {
	t.Helper()
	s, c := service(t)
	u, err := s.Setup(t.Context(), s.SetupCode(), "Erika", goodPassword, home)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, u
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("Fehler %v, erwartet %v", got, want)
	}
}

func TestPasswordHash(t *testing.T) {
	h := hashPassword(goodPassword)
	if ok, err := verifyPassword(h, goodPassword); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := verifyPassword(h, goodPassword+"x"); ok {
		t.Fatal("falsches Passwort angenommen")
	}
	if h == hashPassword(goodPassword) {
		t.Fatal("Salz fehlt")
	}
	for _, bad := range []string{"", "$argon2id$v=19$m=1,t=0,p=1$YQ$YQ", "$argon2id$v=19$m=8,t=1,p=1$YQ$", "$2a$10$abc"} {
		if ok, err := verifyPassword(bad, ""); ok || err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
}

// Werte aus RFC 6238, Anhang B, auf sechs Stellen gekürzt.
func TestTOTPVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := totpCode(secret, unix/totpPeriod); got != want {
			t.Errorf("%d: %s, erwartet %s", unix, got, want)
		}
	}
	at := time.Unix(1111111111, 0)
	for offset, want := range map[time.Duration]bool{0: true, -30 * time.Second: true, 30 * time.Second: true, 90 * time.Second: false, -90 * time.Second: false} {
		if _, ok := matchTOTP(secret, "050471", at.Add(offset)); ok != want {
			t.Errorf("Abweichung %s: %v", offset, ok)
		}
	}
}

func TestBoxBindsPurpose(t *testing.T) {
	b, err := newBox(key)
	if err != nil {
		t.Fatal(err)
	}
	sealed := b.seal("totp:a", []byte("geheim"))
	if got, err := b.open("totp:a", sealed); err != nil || string(got) != "geheim" {
		t.Fatal(string(got), err)
	}
	if _, err := b.open("totp:b", sealed); err == nil {
		t.Fatal("Eintrag eines anderen Benutzers angenommen")
	}
	if bytes.Contains(sealed, []byte("geheim")) {
		t.Fatal("steht im Klartext")
	}
}

func TestSetup(t *testing.T) {
	s, _ := service(t)
	ctx := t.Context()
	_, err := s.Setup(ctx, "FALSCH", "Erika", goodPassword, home)
	wantErr(t, err, ErrSetupCode)
	_, err = s.Setup(ctx, s.SetupCode(), "Erika", "zu kurz", home)
	wantErr(t, err, ErrShort)
	_, err = s.Setup(ctx, s.SetupCode(), "<b>", goodPassword, home)
	wantErr(t, err, ErrNameRules)

	// Klein geschrieben und ohne Striche muss der Code auch gehen.
	u, err := s.Setup(ctx, strings.ToLower(strings.ReplaceAll(s.SetupCode(), "-", "")), " Erika ", goodPassword, home)
	if err != nil || !u.Admin || u.Name != "Erika" {
		t.Fatalf("%+v %v", u, err)
	}
	_, err = s.Setup(ctx, s.SetupCode(), "Zweiter", goodPassword, home)
	wantErr(t, err, store.ErrSetupDone)
}

func TestSetupRace(t *testing.T) {
	s, _ := service(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	created := 0
	for i := range 4 {
		wg.Go(func() {
			if _, err := s.Setup(t.Context(), s.SetupCode(), fmt.Sprintf("nutzer%d", i), goodPassword, home); err == nil {
				mu.Lock()
				created++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if created != 1 {
		t.Fatalf("%d erste Konten", created)
	}
}

func TestLogin(t *testing.T) {
	s, _, u := withAdmin(t)
	got, err := s.Login(t.Context(), "erika", goodPassword, "", home)
	if err != nil || got.ID != u.ID {
		t.Fatal(got, err)
	}
	_, wrong := s.Login(t.Context(), "Erika", "falsch-aber-lang", "", home)
	_, unknown := s.Login(t.Context(), "Niemand", goodPassword, "", home)
	wantErr(t, wrong, ErrCredentials)
	wantErr(t, unknown, ErrCredentials)
	_, err = s.Login(t.Context(), "Erika", strings.Repeat("x", 100_000), "", home)
	wantErr(t, err, ErrCredentials)
}

func TestThrottle(t *testing.T) {
	s, c, _ := withAdmin(t)
	from := func(i int) Client { return Client{IP: netip.AddrFrom4([4]byte{198, 51, 100, byte(i)})} }
	var wait *WaitError
	for i := range limitAccount.free + 1 {
		_, err := s.Login(t.Context(), "Erika", "falsch-aber-lang", "", from(i))
		wantErr(t, err, ErrCredentials)
	}
	// Wechselnde Adressen helfen nicht, und auch das richtige Passwort muss warten.
	_, err := s.Login(t.Context(), "ERIKA", goodPassword, "", home)
	if !errors.As(err, &wait) || wait.Wait > limitAccount.max {
		t.Fatalf("Wartezeit erwartet, bekommen %v", err)
	}
	c.add(wait.Wait)
	if _, err := s.Login(t.Context(), "Erika", goodPassword, "", home); err != nil {
		t.Fatalf("Konto darf nie dauerhaft gesperrt sein: %v", err)
	}
	if _, err := s.Login(t.Context(), "Erika", "falsch-aber-lang", "", home); !errors.Is(err, ErrCredentials) {
		t.Fatalf("Erfolg muss die Zählung zurücksetzen: %v", err)
	}
}

// Ein Fremder, der ein Konto pausenlos angreift, darf bekannte Geräte nicht aufhalten.
func TestKnownDeviceIsNotBlocked(t *testing.T) {
	s, c, u := withAdmin(t)
	ctx := t.Context()
	var wait *WaitError
	attack := func(device string) (blocked bool) {
		for i := range 200 {
			_, err := s.Login(ctx, "Erika", "falsch-aber-lang", "", Client{IP: netip.AddrFrom4([4]byte{198, 51, 100, byte(i)}), Device: device})
			if errors.As(err, &wait) {
				return true
			}
			wantErr(t, err, ErrCredentials)
		}
		return false
	}
	known := home
	known.Device = s.KnownDevice(u.ID, home)
	if known.Device == "" || s.KnownDevice(u.ID, known) != known.Device {
		t.Fatal("ein bekanntes Gerät behält sein Kennzeichen")
	}

	if !attack("") {
		t.Fatal("Angriff wird nicht gebremst")
	}
	if _, err := s.Login(ctx, "Erika", goodPassword, "", home); !errors.As(err, &wait) {
		t.Fatalf("unbekanntes Gerät: Wartezeit erwartet, bekommen %v", err)
	}
	if _, err := s.Login(ctx, "Erika", goodPassword, "", known); err != nil {
		t.Fatalf("bekanntes Gerät wird aufgehalten: %v", err)
	}
	if _, err := s.Login(ctx, "Erika", goodPassword, "", home); !errors.As(err, &wait) {
		t.Fatalf("der Erfolg eines bekannten Geräts darf die Bremse für Fremde nicht lösen: %v", err)
	}

	// Erfundene Kennzeichen und solche für andere Benutzer zählen nicht.
	for _, fake := range []string{"x", "!", known.Device + "A", s.KnownDevice("jemand-anderes", home)} {
		if _, err := s.Login(ctx, "Erika", goodPassword, "", Client{IP: home.IP, Device: fake}); !errors.As(err, &wait) {
			t.Errorf("Kennzeichen %q angenommen: %v", fake, err)
		}
	}

	// Auch ein bekanntes Gerät darf nicht beliebig oft raten.
	c.add(time.Hour)
	if !attack(known.Device) {
		t.Fatal("bekanntes Gerät wird nicht gebremst")
	}
}

func TestThrottleRules(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	th, k := newThrottle(), throttleKey{"a", limit{2, 10 * time.Second}}
	var last time.Duration
	for range 200 {
		if d := th.begin(now, k); d > 0 {
			if d > k.limit.max {
				t.Fatalf("Wartezeit %s über dem Maximum", d)
			}
			last = d
			now = now.Add(d)
		}
	}
	if last != k.limit.max {
		t.Fatalf("Maximum nicht erreicht: %s", last)
	}
	now = now.Add(2 * throttleForget)
	if th.begin(now, k) != 0 || th.entries["a"].failed != 1 {
		t.Fatal("alte Fehlversuche müssen verfallen")
	}
	for i := range throttleMax + 50 {
		th.begin(now, throttleKey{fmt.Sprint(i), limitIP})
	}
	if len(th.entries) > throttleMax {
		t.Fatalf("%d Einträge", len(th.entries))
	}
}

func TestIPv6IsGroupedByNetwork(t *testing.T) {
	a := ipKey(Client{IP: netip.MustParseAddr("2001:db8:1:2::1")})
	b := ipKey(Client{IP: netip.MustParseAddr("2001:db8:1:2:ffff::9")})
	other := ipKey(Client{IP: netip.MustParseAddr("2001:db8:1:3::1")})
	if a != b || a == other {
		t.Fatal(a, b, other)
	}
}

func TestTOTPFlow(t *testing.T) {
	s, c, u := withAdmin(t)
	ctx := t.Context()
	fresh := func() store.User {
		u, err := s.db.UserByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	code := func() string {
		x := fresh()
		sealed := x.TOTPSecret
		if sealed == nil {
			sealed = x.TOTPPending
		}
		secret, err := s.openTOTP(u.ID, sealed)
		if err != nil {
			t.Fatal(err)
		}
		return totpCode(secret, c.t.Unix()/totpPeriod)
	}

	_, _, err := s.StartTOTP(ctx, u, "falsch-aber-lang")
	wantErr(t, err, ErrPassword)
	secret, uri, err := s.StartTOTP(ctx, u, goodPassword)
	if err != nil || !strings.Contains(uri, "secret="+secret) || !strings.HasPrefix(uri, "otpauth://totp/gymdeck:Erika?") {
		t.Fatal(uri, err)
	}
	// Ohne Bestätigung bleibt der zweite Faktor aus.
	if _, err := s.Login(ctx, "Erika", goodPassword, "", home); err != nil {
		t.Fatal(err)
	}
	_, err = s.ConfirmTOTP(ctx, fresh(), "000000x")
	wantErr(t, err, ErrCode)
	used := code()
	codes, err := s.ConfirmTOTP(ctx, fresh(), used)
	if err != nil || len(codes) != recoveryCodes {
		t.Fatal(codes, err)
	}

	_, err = s.Login(ctx, "Erika", goodPassword, "", home)
	wantErr(t, err, ErrCodeRequired)
	_, err = s.Login(ctx, "Erika", "falsch-aber-lang", used, home)
	wantErr(t, err, ErrCredentials)
	_, err = s.Login(ctx, "Erika", goodPassword, used, home)
	wantErr(t, err, ErrCode) // schon beim Einrichten verbraucht
	c.add(totpPeriod * time.Second)
	next := code()
	if _, err = s.Login(ctx, "Erika", goodPassword, next[:3]+" "+next[3:], home); err != nil {
		t.Fatal(err)
	}
	_, err = s.Login(ctx, "Erika", goodPassword, next, home)
	wantErr(t, err, ErrCode)

	if _, err = s.Login(ctx, "Erika", goodPassword, strings.ToLower(codes[0]), home); err != nil {
		t.Fatal(err)
	}
	_, err = s.Login(ctx, "Erika", goodPassword, codes[0], home)
	wantErr(t, err, ErrCode)

	_, _, err = s.StartTOTP(ctx, fresh(), goodPassword)
	wantErr(t, err, ErrTOTPActive)

	// Fehlt der Schlüssel, darf der zweite Faktor nicht einfach entfallen.
	saved := s.box
	s.box = nil
	c.add(time.Hour)
	_, err = s.Login(ctx, "Erika", goodPassword, "123456", home)
	wantErr(t, err, ErrNoKey)
	s.box = saved

	if err := s.DisableTOTP(ctx, fresh(), goodPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, "Erika", goodPassword, "", home); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.db.RecoveryCodesLeft(ctx, u.ID); n != 0 {
		t.Fatal("alte Wiederherstellungscodes sind geblieben")
	}
}

func TestSessions(t *testing.T) {
	s, c, u := withAdmin(t)
	ctx := t.Context()
	one, _ := s.StartSession(ctx, u.ID, "", home)
	two, _ := s.StartSession(ctx, u.ID, "", home)
	x, got, renewed, err := s.Authenticate(ctx, one, home)
	if err != nil || got.ID != u.ID || renewed {
		t.Fatal(got, renewed, err)
	}
	if _, _, _, err := s.Authenticate(ctx, "erfunden", home); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}

	c.add(SessionTTL - time.Hour)
	if _, _, renewed, err = s.Authenticate(ctx, one, home); err != nil || !renewed {
		t.Fatal("Sitzung muss sich verlängern", err)
	}
	c.add(2 * time.Hour)
	if _, _, _, err := s.Authenticate(ctx, two, home); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("ungenutzte Sitzung muss ablaufen")
	}
	if _, _, _, err := s.Authenticate(ctx, one, home); err != nil {
		t.Fatal(err)
	}

	two, _ = s.StartSession(ctx, u.ID, "", home)
	wantErr(t, s.ChangePassword(ctx, u, x.ID, "falsch-aber-lang", "neues-langes-passwort"), ErrPassword)
	if err := s.ChangePassword(ctx, u, x.ID, goodPassword, "neues-langes-passwort"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate(ctx, one, home); err != nil {
		t.Fatal("eigene Sitzung muss bleiben")
	}
	if _, _, _, err := s.Authenticate(ctx, two, home); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("andere Sitzungen müssen enden")
	}
	_, err = s.Login(ctx, "Erika", goodPassword, "", home)
	wantErr(t, err, ErrCredentials)
}

func TestInvites(t *testing.T) {
	s, c, admin := withAdmin(t)
	ctx := t.Context()
	token, _, err := s.Invite(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AcceptInvite(ctx, "falsch", "Max", goodPassword, home)
	wantErr(t, err, ErrInvite)
	_, err = s.AcceptInvite(ctx, token, "erika", goodPassword, home)
	wantErr(t, err, store.ErrNameTaken)
	u, err := s.AcceptInvite(ctx, token, "Max", goodPassword, home)
	if err != nil || u.Admin {
		t.Fatal(u, err)
	}
	_, err = s.AcceptInvite(ctx, token, "Moritz", goodPassword, home)
	wantErr(t, err, ErrInvite)

	token, _, _ = s.Invite(ctx, admin)
	c.add(InviteTTL)
	_, err = s.AcceptInvite(ctx, token, "Moritz", goodPassword, home)
	wantErr(t, err, ErrInvite)

	wantErr(t, s.DeleteUser(ctx, admin, goodPassword, admin.ID), ErrSelf)
	wantErr(t, s.db.DeleteUser(ctx, admin.ID), store.ErrNotFound) // letzter Admin
	wantErr(t, s.DeleteUser(ctx, admin, "falsch-aber-lang", u.ID), ErrPassword)
	if err := s.DeleteUser(ctx, admin, goodPassword, u.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.Login(ctx, "Max", goodPassword, "", home)
	wantErr(t, err, ErrCredentials)
}

func TestResetPassword(t *testing.T) {
	s, _, u := withAdmin(t)
	ctx := t.Context()
	token, _ := s.StartSession(ctx, u.ID, "", home)
	if _, _, err := s.StartTOTP(ctx, u, goodPassword); err != nil {
		t.Fatal(err)
	}
	password, err := ResetPassword(ctx, s.db, "erika", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate(ctx, token, home); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("Sitzungen müssen enden")
	}
	if u, err = s.Login(ctx, "Erika", password, "", home); err != nil || u.TOTPPending != nil {
		t.Fatal(u, err)
	}
	_, err = ResetPassword(ctx, s.db, "niemand", true)
	wantErr(t, err, store.ErrNotFound)
}

func TestAdminActions(t *testing.T) {
	s, _, admin := withAdmin(t)
	ctx := t.Context()
	token, _, _ := s.Invite(ctx, admin)
	max, err := s.AcceptInvite(ctx, token, "Max", goodPassword, home)
	if err != nil {
		t.Fatal(err)
	}
	session, _ := s.StartSession(ctx, max.ID, "", home)

	_, err = s.ResetUser(ctx, admin, "falsch-aber-lang", max.ID)
	wantErr(t, err, ErrPassword)
	_, err = s.ResetUser(ctx, admin, goodPassword, admin.ID)
	wantErr(t, err, ErrSelf)
	_, err = s.ResetUser(ctx, admin, goodPassword, "gibt-es-nicht")
	wantErr(t, err, store.ErrNotFound)
	fresh, err := s.ResetUser(ctx, admin, goodPassword, max.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.Authenticate(ctx, session, home); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("Geräte müssen abgemeldet sein")
	}
	_, err = s.Login(ctx, "Max", goodPassword, "", home)
	wantErr(t, err, ErrCredentials)
	if _, err = s.Login(ctx, "Max", fresh, "", home); err != nil {
		t.Fatal(err)
	}

	wantErr(t, s.SetAdmin(ctx, admin, goodPassword, admin.ID, false), ErrSelf)
	wantErr(t, s.db.SetAdmin(ctx, admin.ID, false), store.ErrNotFound) // letzter Admin
	for _, value := range []bool{true, false} {
		if err := s.SetAdmin(ctx, admin, goodPassword, max.ID, value); err != nil {
			t.Fatal(err)
		}
		if u, _ := s.db.UserByID(ctx, max.ID); u.Admin != value {
			t.Fatalf("Admin = %v, erwartet %v", u.Admin, value)
		}
	}
}
