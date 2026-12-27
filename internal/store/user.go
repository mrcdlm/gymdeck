package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	ErrNotFound  = errors.New("nicht gefunden")
	ErrNameTaken = errors.New("Name ist schon vergeben")
	ErrSetupDone = errors.New("es gibt schon ein Konto")
)

type User struct {
	ID           string
	Name         string
	Admin        bool
	PasswordHash string
	TOTPSecret   []byte // verschlüsselt, nil = aus
	TOTPPending  []byte
	CreatedAt    time.Time
}

type Session struct {
	ID         string
	UserID     string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	UserAgent  string
	IP         string
	IDToken    []byte // verschlüsselt, nur nach Anmeldung über OIDC
}

const userColumns = `u.id, u.name, u.is_admin, u.password_hash, u.totp_secret, u.totp_pending, u.created_at`

// Zeitpunkte stehen als UTC-Text mit fester Länge in der Datenbank und sind so direkt vergleichbar.
func stampUTC(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

type timeScan struct{ t *time.Time }

func (s timeScan) Scan(v any) error {
	text, ok := v.(string)
	if !ok {
		return errors.New("Zeitpunkt ist kein Text")
	}
	t, err := time.Parse(time.RFC3339, text)
	*s.t = t
	return err
}

func (u *User) fields() []any {
	return []any{&u.ID, &u.Name, &u.Admin, &u.PasswordHash, &u.TOTPSecret, &u.TOTPPending, timeScan{&u.CreatedAt}}
}

func (x *Session) fields() []any {
	return []any{&x.ID, &x.UserID, timeScan{&x.CreatedAt}, timeScan{&x.LastSeenAt}, timeScan{&x.ExpiresAt}, &x.UserAgent, &x.IP, &x.IDToken}
}

const sessionColumns = `s.id, s.user_id, s.created_at, s.last_seen_at, s.expires_at, s.user_agent, s.ip, s.id_token`

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// must meldet ErrNotFound, wenn die Anweisung keine Zeile getroffen hat.
func must(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user)`).Scan(&n)
	return n == 1, err
}

func insertUser(ctx context.Context, tx *sql.Tx, u User) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user WHERE name = ?)`, u.Name).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrNameTaken
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO user (id, name, is_admin, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		u.ID, u.Name, u.Admin, u.PasswordHash, stampUTC(u.CreatedAt))
	return err
}

// CreateFirstUser legt das erste Konto an. Gibt es schon eines, kommt ErrSetupDone.
func (s *Store) CreateFirstUser(ctx context.Context, u User) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user)`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrSetupDone
		}
		return insertUser(ctx, tx, u)
	})
}

func (s *Store) CreateInvite(ctx context.Context, tokenHash []byte, createdBy string, now, expires time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM invite WHERE expires_at <= ?`, stampUTC(now)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO invite (token_hash, created_by, expires_at) VALUES (?, ?, ?)`,
			tokenHash, createdBy, stampUTC(expires))
		return err
	})
}

func (s *Store) InviteValid(ctx context.Context, tokenHash []byte, now time.Time) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invite WHERE token_hash = ? AND expires_at > ?)`,
		tokenHash, stampUTC(now)).Scan(&ok)
	return ok, err
}

// RedeemInvite legt das Konto an und verbraucht die Einladung. Ist der Name vergeben, bleibt sie gültig.
func (s *Store) RedeemInvite(ctx context.Context, tokenHash []byte, u User) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `DELETE FROM invite WHERE token_hash = ? AND expires_at > ?`,
			tokenHash, stampUTC(u.CreatedAt))); err != nil {
			return err
		}
		return insertUser(ctx, tx, u)
	})
}

func (s *Store) UserByName(ctx context.Context, name string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM user u WHERE u.name = ?`, name).Scan(u.fields()...)
	return u, notFound(err)
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM user u WHERE u.id = ?`, id).Scan(u.fields()...)
	return u, notFound(err)
}

func (s *Store) Users(ctx context.Context) ([]User, error) {
	return query(ctx, s.db, (*User).fields, `SELECT `+userColumns+` FROM user u ORDER BY u.name`)
}

// queryer ist die Datenbank selbst oder eine Transaktion.
type queryer interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

func query[T any](ctx context.Context, db queryer, fields func(*T) []any, q string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []T{}
	for rows.Next() {
		var v T
		if err := rows.Scan(fields(&v)...); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

// DeleteUser entfernt ein Konto mit allen Daten. Der letzte Admin bleibt immer erhalten.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return must(s.db.ExecContext(ctx, `DELETE FROM user WHERE id = ?1
		AND EXISTS (SELECT 1 FROM user WHERE is_admin = 1 AND id <> ?1)`, id))
}

// SetAdmin vergibt oder entzieht Admin-Rechte. Der letzte Admin behält sie immer.
func (s *Store) SetAdmin(ctx context.Context, id string, admin bool) error {
	return must(s.db.ExecContext(ctx, `UPDATE user SET is_admin = ?2 WHERE id = ?1
		AND (?2 = 1 OR EXISTS (SELECT 1 FROM user WHERE is_admin = 1 AND id <> ?1))`, id, admin))
}

// SetPassword ändert das Passwort und beendet alle Sitzungen außer keepSession.
func (s *Store) SetPassword(ctx context.Context, userID, hash, keepSession string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `UPDATE user SET password_hash = ? WHERE id = ?`, hash, userID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM session WHERE user_id = ? AND id <> ?`, userID, keepSession)
		return err
	})
}

// ResetLogin setzt ein neues Passwort, entfernt den zweiten Faktor und beendet alle Sitzungen.
// unlink löst auch die Konten bei OIDC-Anbietern. Sonst käme ein Fremder mit seiner eigenen Verknüpfung wieder hinein.
func (s *Store) ResetLogin(ctx context.Context, userID, hash string, unlink bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `UPDATE user SET password_hash = ?, totp_secret = NULL, totp_pending = NULL WHERE id = ?`,
			hash, userID)); err != nil {
			return err
		}
		remove := []string{`DELETE FROM recovery_code WHERE user_id = ?`, `DELETE FROM session WHERE user_id = ?`}
		if unlink {
			remove = append(remove, `DELETE FROM oidc_identity WHERE user_id = ?`)
		}
		for _, q := range remove {
			if _, err := tx.ExecContext(ctx, q, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SetTOTPPending(ctx context.Context, userID string, secret []byte) error {
	return must(s.db.ExecContext(ctx, `UPDATE user SET totp_pending = ? WHERE id = ? AND totp_secret IS NULL`, secret, userID))
}

// ActivateTOTP schaltet das vorgemerkte Geheimnis scharf und ersetzt die Wiederherstellungscodes.
func (s *Store) ActivateTOTP(ctx context.Context, userID string, pending []byte, step int64, codeHashes [][]byte) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := must(tx.ExecContext(ctx, `UPDATE user SET totp_secret = totp_pending, totp_pending = NULL, totp_last_step = ?
			WHERE id = ? AND totp_pending = ? AND totp_secret IS NULL`, step, userID, pending)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_code WHERE user_id = ?`, userID); err != nil {
			return err
		}
		for _, h := range codeHashes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_code (user_id, code_hash) VALUES (?, ?)`, userID, h); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DisableTOTP(ctx context.Context, userID string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_code WHERE user_id = ?`, userID); err != nil {
			return err
		}
		return must(tx.ExecContext(ctx, `UPDATE user SET totp_secret = NULL, totp_pending = NULL WHERE id = ?`, userID))
	})
}

// UseTOTPStep merkt sich den Zeitschritt eines Codes. ErrNotFound heißt: Dieser oder ein neuerer war schon dran.
func (s *Store) UseTOTPStep(ctx context.Context, userID string, step int64) error {
	return must(s.db.ExecContext(ctx, `UPDATE user SET totp_last_step = ?1 WHERE id = ?2 AND totp_last_step < ?1`, step, userID))
}

func (s *Store) UseRecoveryCode(ctx context.Context, userID string, hash []byte) error {
	return must(s.db.ExecContext(ctx, `DELETE FROM recovery_code WHERE user_id = ? AND code_hash = ?`, userID, hash))
}

func (s *Store) RecoveryCodesLeft(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM recovery_code WHERE user_id = ?`, userID).Scan(&n)
	return n, err
}

// CreateSession legt eine Sitzung an und räumt abgelaufene auf.
func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, x Session) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM session WHERE expires_at <= ?`, stampUTC(x.CreatedAt)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO session (id, token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, ip, id_token)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, x.ID, tokenHash, x.UserID, stampUTC(x.CreatedAt), stampUTC(x.LastSeenAt), stampUTC(x.ExpiresAt), x.UserAgent, x.IP, x.IDToken)
		return err
	})
}

func (s *Store) SessionByToken(ctx context.Context, tokenHash []byte, now time.Time) (Session, User, error) {
	var x Session
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+`, `+userColumns+` FROM session s JOIN user u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, stampUTC(now)).Scan(append(x.fields(), u.fields()...)...)
	return x, u, notFound(err)
}

func (s *Store) TouchSession(ctx context.Context, id, ip string, now, expires time.Time) error {
	return must(s.db.ExecContext(ctx, `UPDATE session SET last_seen_at = ?, expires_at = ?, ip = ? WHERE id = ?`,
		stampUTC(now), stampUTC(expires), ip, id))
}

func (s *Store) Sessions(ctx context.Context, userID string, now time.Time) ([]Session, error) {
	return query(ctx, s.db, (*Session).fields, `SELECT `+sessionColumns+` FROM session s
		WHERE s.user_id = ? AND s.expires_at > ? ORDER BY s.last_seen_at DESC, s.id`, userID, stampUTC(now))
}

func (s *Store) DeleteSession(ctx context.Context, userID, id string) error {
	return must(s.db.ExecContext(ctx, `DELETE FROM session WHERE user_id = ? AND id = ?`, userID, id))
}

func (s *Store) DeleteOtherSessions(ctx context.Context, userID, keep string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM session WHERE user_id = ? AND id <> ?`, userID, keep)
	return err
}

func (s *Store) DeleteSessionByToken(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM session WHERE token_hash = ?`, tokenHash)
	return err
}
