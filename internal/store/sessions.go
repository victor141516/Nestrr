package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type RefreshSession struct {
	ID, TokenHash, ExpiresAt string
	UserID                   int64
	ActorAdminID             *int64
}

var ErrRefreshSessionInvalid = errors.New("refresh session is invalid")

// ErrRefreshSessionSuperseded reports a session that was exchanged for a new
// one a moment ago: another tab of the same browser was faster.
var ErrRefreshSessionSuperseded = errors.New("refresh session was just exchanged")

// supersededWindow covers requests that were on their way at the same time.
const supersededWindow = 30 * time.Second

func (s *Store) SaveRefresh(ctx context.Context, r RefreshSession) error {
	_, err := s.exec(ctx, "INSERT INTO refresh_sessions(id,token_hash,user_id,actor_admin_id,expires_at,created_at) VALUES(?,?,?,?,?,?)", r.ID, r.TokenHash, r.UserID, r.ActorAdminID, r.ExpiresAt, now())
	return err
}

func (s *Store) RotateRefresh(ctx context.Context, oldHash string, next RefreshSession) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := now()
	var oldID string
	err = tx.QueryRowContext(ctx, `
		UPDATE refresh_sessions
		SET revoked_at=?
		WHERE token_hash=? AND revoked_at IS NULL AND expires_at>?
		RETURNING id`, stamp, oldHash, stamp).Scan(&oldID)
	if errors.Is(err, sql.ErrNoRows) {
		return s.whyRevoked(ctx, oldHash)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO refresh_sessions(id,token_hash,user_id,actor_admin_id,expires_at,created_at,rotated_from) VALUES(?,?,?,?,?,?,?)", next.ID, next.TokenHash, next.UserID, next.ActorAdminID, next.ExpiresAt, stamp, oldID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RefreshByHash(ctx context.Context, hash string) (RefreshSession, error) {
	var r RefreshSession
	var actor sql.NullInt64
	var revoked sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT id,token_hash,user_id,actor_admin_id,expires_at,revoked_at FROM refresh_sessions WHERE token_hash=?", hash).Scan(&r.ID, &r.TokenHash, &r.UserID, &actor, &r.ExpiresAt, &revoked)
	if err != nil {
		return r, err
	}
	if actor.Valid {
		r.ActorAdminID = &actor.Int64
	}
	if revoked.Valid {
		return r, s.whyRevoked(ctx, hash)
	}
	return r, nil
}

// whyRevoked tells a session that was just exchanged from an invalid one.
func (s *Store) whyRevoked(ctx context.Context, hash string) error {
	var exchanged bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM refresh_sessions old JOIN refresh_sessions next ON next.rotated_from=old.id
		WHERE old.token_hash=? AND next.created_at>? AND next.revoked_at IS NULL)`, hash, timestamp(time.Now().Add(-supersededWindow))).Scan(&exchanged)
	if err != nil {
		return err
	}
	if exchanged {
		return ErrRefreshSessionSuperseded
	}
	return ErrRefreshSessionInvalid
}

func (s *Store) RevokeRefresh(ctx context.Context, hash string) error {
	_, err := s.exec(ctx, "UPDATE refresh_sessions SET revoked_at=? WHERE token_hash=? AND revoked_at IS NULL", now(), hash)
	return err
}

// PruneRefreshSessions forgets sessions that nobody can use any more.
func (s *Store) PruneRefreshSessions(ctx context.Context, before time.Time) error {
	_, err := s.exec(ctx, "DELETE FROM refresh_sessions WHERE expires_at<? OR revoked_at<?", timestamp(before), timestamp(before))
	return err
}
