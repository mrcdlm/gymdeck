package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrIdentityTaken: Dieses Konto beim Anbieter gehört schon zu einem anderen Benutzer.
var ErrIdentityTaken = errors.New("schon mit einem anderen Konto verknüpft")

func (s *Store) UserByIdentity(ctx context.Context, issuer, subject string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM user u JOIN oidc_identity i ON i.user_id = u.id
		WHERE i.issuer = ? AND i.subject = ?`, issuer, subject).Scan(u.fields()...)
	return u, notFound(err)
}

// LinkIdentity verknüpft den Benutzer. Eine frühere Verknüpfung beim selben Anbieter wird ersetzt.
func (s *Store) LinkIdentity(ctx context.Context, issuer, subject, userID string, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var owner string
		err := tx.QueryRowContext(ctx, `SELECT user_id FROM oidc_identity WHERE issuer = ? AND subject = ?`, issuer, subject).Scan(&owner)
		switch {
		case err == nil && owner == userID:
			return nil
		case err == nil:
			return ErrIdentityTaken
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM oidc_identity WHERE issuer = ? AND user_id = ?`, issuer, userID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO oidc_identity (issuer, subject, user_id, created_at) VALUES (?, ?, ?, ?)`,
			issuer, subject, userID, stampUTC(now))
		return err
	})
}

func (s *Store) UnlinkIdentity(ctx context.Context, issuer, userID string) error {
	return must(s.db.ExecContext(ctx, `DELETE FROM oidc_identity WHERE issuer = ? AND user_id = ?`, issuer, userID))
}

func (s *Store) IdentityLinked(ctx context.Context, issuer, userID string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM oidc_identity WHERE issuer = ? AND user_id = ?)`, issuer, userID).Scan(&ok)
	return ok, err
}

func (s *Store) AdminLinked(ctx context.Context, issuer string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM oidc_identity i JOIN user u ON u.id = i.user_id
		WHERE i.issuer = ? AND u.is_admin = 1)`, issuer).Scan(&ok)
	return ok, err
}
