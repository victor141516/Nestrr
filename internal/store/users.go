package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type User struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	IsAdmin     bool      `json:"isAdmin"`
	Language    string    `json:"language"`
	AccentColor string    `json:"accentColor"`
	CreatedAt   time.Time `json:"createdAt"`
}

func scanUser(row scanner) (User, error) {
	var u User
	var admin int
	var created string
	err := row.Scan(&u.ID, &u.Username, &admin, &u.Language, &u.AccentColor, &created)
	u.IsAdmin = admin == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return u, err
}

func (s *Store) AdminExists(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE is_admin=1").Scan(&n)
	return n > 0, err
}

func (s *Store) CreateFirstAdmin(ctx context.Context, username, hash, language string) (User, error) {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var n int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE is_admin=1").Scan(&n); err != nil {
		return User{}, err
	}
	if n > 0 {
		return User{}, ErrConflict
	}
	stamp := now()
	res, err := tx.ExecContext(ctx, "INSERT INTO users(username,password_hash,is_admin,language,created_at,updated_at) VALUES(?,?,1,?,?,?)", username, hash, language, stamp, stamp)
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	if _, err = tx.ExecContext(ctx, "INSERT INTO audit_log(actor_user_id,target_user_id,action,occurred_at) VALUES(?,?,?,?)", id, id, "admin.bootstrap", stamp); err != nil {
		return User{}, err
	}
	if err = tx.Commit(); err != nil {
		return User{}, err
	}
	return s.UserByID(ctx, id)
}

func (s *Store) CreateUser(ctx context.Context, actor int64, username, hash, language string) (User, error) {
	stamp := now()
	res, err := s.exec(ctx, "INSERT INTO users(username,password_hash,is_admin,language,created_at,updated_at) VALUES(?,?,0,?,?,?)", username, hash, language, stamp, stamp)
	if err != nil {
		return User{}, err
	}
	id, _ := res.LastInsertId()
	s.Audit(ctx, actor, id, "user.create", map[string]any{"username": username})
	return s.UserByID(ctx, id)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash, created string
	var admin int
	err := s.DB.QueryRowContext(ctx, "SELECT id,username,password_hash,is_admin,language,accent_color,created_at FROM users WHERE username=?", username).Scan(&u.ID, &u.Username, &hash, &admin, &u.Language, &u.AccentColor, &created)
	u.IsAdmin = admin == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return u, hash, err
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.DB.QueryRowContext(ctx, "SELECT id,username,is_admin,language,accent_color,created_at FROM users WHERE id=?", id))
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,username,is_admin,language,accent_color,created_at FROM users ORDER BY is_admin DESC,username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, e := scanUser(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUser(ctx context.Context, actor, id int64, username, language string) (User, error) {
	if err := s.execOne(ctx, "UPDATE users SET username=?,language=?,updated_at=? WHERE id=?", username, language, now(), id); err != nil {
		return User{}, err
	}
	s.Audit(ctx, actor, id, "user.update", map[string]any{"username": username, "language": language})
	return s.UserByID(ctx, id)
}

func (s *Store) SetPreferences(ctx context.Context, id int64, language, accentColor string) (User, error) {
	if err := s.execOne(ctx, "UPDATE users SET language=?,accent_color=?,updated_at=? WHERE id=?", language, accentColor, now(), id); err != nil {
		return User{}, err
	}
	s.Audit(ctx, id, id, "user.preferences", map[string]any{"language": language, "accentColor": accentColor})
	return s.UserByID(ctx, id)
}

// ResetPassword also ends every session of the user.
func (s *Store) ResetPassword(ctx context.Context, actor, id int64, hash string) error {
	tx, err := s.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := now()
	result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash=?,updated_at=? WHERE id=?", hash, stamp, id)
	if err != nil {
		return err
	}
	if err = mustChange(result); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE refresh_sessions SET revoked_at=? WHERE user_id=? AND revoked_at IS NULL", stamp, id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.Audit(ctx, actor, id, "user.password_reset", nil)
	return nil
}

// ErrAdministrator reports that the administrator cannot be deleted.
var ErrAdministrator = errors.New("administrator cannot be deleted")

func (s *Store) DeleteUser(ctx context.Context, actor, id int64) error {
	u, err := s.UserByID(ctx, id)
	if err != nil {
		return err
	}
	if u.IsAdmin {
		return ErrAdministrator
	}
	if err = s.execOne(ctx, "DELETE FROM users WHERE id=?", id); err != nil {
		return err
	}
	s.Audit(ctx, actor, id, "user.delete", map[string]any{"username": u.Username})
	return nil
}

// Audit is a best effort: the action has already happened.
func (s *Store) Audit(ctx context.Context, actor, target int64, action string, details any) {
	b, _ := json.Marshal(details)
	_, _ = s.exec(ctx, "INSERT INTO audit_log(actor_user_id,target_user_id,action,details,occurred_at) VALUES(?,?,?,?,?)", actor, target, action, string(b), now())
}
