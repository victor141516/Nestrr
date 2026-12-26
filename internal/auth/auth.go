package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/victor141516/Nestrr/internal/store"
)

type Claims struct {
	UserID       int64 `json:"uid"`
	ActorAdminID int64 `json:"actor,omitempty"`
	IsAdmin      bool  `json:"admin"`
	jwt.RegisteredClaims
}
type Manager struct {
	Store                 *store.Store
	Secret                []byte
	AccessTTL, RefreshTTL time.Duration
}
type Tokens struct {
	AccessToken   string     `json:"accessToken"`
	ExpiresIn     int64      `json:"expiresIn"`
	RefreshToken  string     `json:"refreshToken,omitempty"`
	User          store.User `json:"user"`
	Impersonating bool       `json:"impersonating"`
}

var (
	ErrInvalidRefresh = errors.New("refresh token is invalid or expired")
	// ErrSupersededRefresh reports a token that was exchanged a moment ago.
	ErrSupersededRefresh = errors.New("refresh token was just exchanged")
)

func HashPassword(password string) (string, error) {
	if len(password) < 10 {
		return "", errors.New("password must contain at least 10 characters")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// absentHash belongs to no account.
var absentHash = sync.OnceValue(func() string {
	hash, _ := HashPassword(random(16))
	return hash
})

// CheckPassword compares a password with the hash of an account. Without an
// account it takes the same time to say no, so it does not reveal who exists.
func CheckPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword([]byte(absentHash()), []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// Issue begins a session of a user, on behalf of the administrator if there is
// an actor.
func (m *Manager) Issue(ctx context.Context, user store.User, actorAdminID int64) (Tokens, error) {
	tokens, session, err := m.mint(user, actorAdminID)
	if err != nil {
		return Tokens{}, err
	}
	return tokens, m.Store.SaveRefresh(ctx, session)
}

// Rotate exchanges a refresh token, which only works once.
func (m *Manager) Rotate(ctx context.Context, raw string) (Tokens, error) {
	tokens, err := m.rotate(ctx, raw)
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrRefreshSessionInvalid):
		return Tokens{}, ErrInvalidRefresh
	case errors.Is(err, store.ErrRefreshSessionSuperseded):
		return Tokens{}, ErrSupersededRefresh
	}
	return tokens, err
}

func (m *Manager) rotate(ctx context.Context, raw string) (Tokens, error) {
	old, err := m.Store.RefreshByHash(ctx, tokenHash(raw))
	if err != nil {
		return Tokens{}, err
	}
	user, err := m.Store.UserByID(ctx, old.UserID)
	if err != nil {
		return Tokens{}, err
	}
	actor := int64(0)
	if old.ActorAdminID != nil {
		actor = *old.ActorAdminID
	}
	tokens, next, err := m.mint(user, actor)
	if err != nil {
		return Tokens{}, err
	}
	return tokens, m.Store.RotateRefresh(ctx, old.TokenHash, next)
}

// mint creates the tokens of a session, which is not valid until it is stored.
func (m *Manager) mint(user store.User, actorAdminID int64) (Tokens, store.RefreshSession, error) {
	now := time.Now().UTC()
	claims := Claims{UserID: user.ID, ActorAdminID: actorAdminID, IsAdmin: user.IsAdmin && actorAdminID == 0, RegisteredClaims: jwt.RegisteredClaims{Subject: strconv.FormatInt(user.ID, 10), Issuer: "nestrr", Audience: jwt.ClaimStrings{"nestrr-client"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(m.AccessTTL)), ID: random(16)}}
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.Secret)
	if err != nil {
		return Tokens{}, store.RefreshSession{}, err
	}
	raw := random(32)
	session := store.RefreshSession{ID: random(16), TokenHash: tokenHash(raw), UserID: user.ID, ExpiresAt: now.Add(m.RefreshTTL).Format(time.RFC3339Nano)}
	if actorAdminID != 0 {
		session.ActorAdminID = &actorAdminID
	}
	return Tokens{AccessToken: access, ExpiresIn: int64(m.AccessTTL.Seconds()), RefreshToken: raw, User: user, Impersonating: actorAdminID != 0}, session, nil
}

func (m *Manager) Parse(raw string) (Claims, error) {
	var c Claims
	t, err := jwt.ParseWithClaims(raw, &c, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return m.Secret, nil
	}, jwt.WithAudience("nestrr-client"), jwt.WithIssuer("nestrr"), jwt.WithExpirationRequired())
	if err != nil || !t.Valid {
		return c, errors.New("invalid access token")
	}
	return c, nil
}
func (m *Manager) Revoke(ctx context.Context, raw string) error {
	return m.Store.RevokeRefresh(ctx, tokenHash(raw))
}
func tokenHash(raw string) string { v := sha256.Sum256([]byte(raw)); return hex.EncodeToString(v[:]) }
func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
