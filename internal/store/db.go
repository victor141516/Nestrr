package store

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrNotFound reports that the requested row does not exist, or belongs to
// somebody else.
var ErrNotFound = sql.ErrNoRows

// ErrConflict reports that a unique value is already taken.
var ErrConflict = errors.New("the value is already in use")

// Store is the only access to the database. Any number of readers work in
// parallel; writers of this process take turns. busy_timeout cannot retry
// SQLITE_BUSY_SNAPSHOT, so leaving the turns to the driver would occasionally
// fail a write with "database is locked".
type Store struct {
	DB      *sql.DB
	writing chan struct{}
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	s := &Store{DB: db, writing: make(chan struct{}, 1)}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.DB.PingContext(ctx) }

// acquireWrite waits for the turn to write, for as long as the caller is
// interested, and returns how to give it back.
func (s *Store) acquireWrite(ctx context.Context) (release func(), err error) {
	select {
	case s.writing <- struct{}{}:
		return sync.OnceFunc(func() { <-s.writing }), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// writeTx is a transaction that holds the turn to write until it ends.
type writeTx struct {
	*sql.Tx
	release func()
}

func (tx *writeTx) Commit() error {
	defer tx.release()
	return tx.Tx.Commit()
}

func (tx *writeTx) Rollback() error {
	defer tx.release()
	return tx.Tx.Rollback()
}

// beginWrite starts a transaction. Callers defer Rollback, which does nothing
// after a Commit.
func (s *Store) beginWrite(ctx context.Context) (*writeTx, error) {
	release, err := s.acquireWrite(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		release()
		return nil, err
	}
	return &writeTx{Tx: tx, release: release}, nil
}

// exec runs a single writing statement.
func (s *Store) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	release, err := s.acquireWrite(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	result, err := s.DB.ExecContext(ctx, query, args...)
	return result, conflict(err)
}

// execOne is exec for statements that must change a row.
func (s *Store) execOne(ctx context.Context, query string, args ...any) error {
	result, err := s.exec(ctx, query, args...)
	if err != nil {
		return err
	}
	return mustChange(result)
}

func mustChange(result sql.Result) error {
	if changed, err := result.RowsAffected(); err != nil || changed > 0 {
		return err
	}
	return ErrNotFound
}

func conflict(err error) error {
	var failure *sqlite.Error
	if errors.As(err, &failure) && failure.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrConflict
	}
	return err
}

// now is the current time as every table stores it: these strings are compared
// in SQL, where their order is chronological.
func now() string { return timestamp(time.Now()) }

func timestamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

type scanner interface{ Scan(...any) error }
