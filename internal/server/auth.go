package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/store"
)

const refreshCookie = "nestrr_refresh"

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Language string `json:"language"`
	Native   bool   `json:"native"`
}

// register validates what a new account needs.
func (c credentials) register() (username, hash, language string, err *known) {
	username = strings.TrimSpace(c.Username)
	if err := validateUsername(username); err != nil {
		return "", "", "", &known{status: http.StatusBadRequest, code: "invalid_username", message: err.Error()}
	}
	hash, hashErr := auth.HashPassword(c.Password)
	if hashErr != nil {
		return "", "", "", &known{status: http.StatusBadRequest, code: "invalid_password", message: hashErr.Error()}
	}
	return username, hash, cmp.Or(c.Language, "en-US"), nil
}

func validateUsername(username string) error {
	if len(username) < 2 || len(username) > 40 {
		return errors.New("username must contain between 2 and 40 characters")
	}
	return nil
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	username, hash, language, invalid := in.register()
	if invalid != nil {
		problem(w, invalid.status, invalid.code, invalid.message)
		return
	}
	user, err := s.Store.CreateFirstAdmin(r.Context(), username, hash, language)
	if err != nil {
		s.fail(w, r, err, on(store.ErrConflict, http.StatusConflict, "bootstrap_unavailable", "The administrator has already been created."))
		return
	}
	s.issue(w, r, user, 0, in.Native)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	user, hash, err := s.Store.UserByUsername(r.Context(), strings.TrimSpace(in.Username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	// Unknown users have no hash, but checking them takes just as long.
	if !auth.CheckPassword(hash, in.Password) {
		problem(w, http.StatusUnauthorized, "invalid_credentials", "Username or password is incorrect.")
		return
	}
	s.issue(w, r, user, 0, in.Native)
}

// issue begins a session of a user, on behalf of the administrator if there is
// an actor.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, user store.User, actor int64, native bool) {
	tokens, err := s.Auth.Issue(r.Context(), user, actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sendTokens(w, tokens, native)
}

// presentedRefresh returns the token of a browser, from its cookie, or that of
// a native client, from the request. It answers by itself when the request is
// invalid.
func presentedRefresh(w http.ResponseWriter, r *http.Request) (token string, native, ok bool) {
	if cookie, err := r.Cookie(refreshCookie); err == nil && cookie.Value != "" {
		return cookie.Value, false, true
	}
	var in struct {
		RefreshToken string `json:"refreshToken"`
		Native       bool   `json:"native"`
	}
	if !decode(w, r, &in) {
		return "", false, false
	}
	return in.RefreshToken, in.Native, true
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	if !s.validOrigin(r) {
		problem(w, http.StatusForbidden, "origin_rejected", "Refresh requests must originate from the configured Nestrr origin.")
		return
	}
	token, native, ok := presentedRefresh(w, r)
	if !ok {
		return
	}
	if token == "" {
		problem(w, http.StatusUnauthorized, "refresh_required", "A refresh token is required.")
		return
	}
	tokens, err := s.Auth.Rotate(r.Context(), token)
	switch {
	case err == nil:
		s.sendTokens(w, tokens, native)
	case errors.Is(err, auth.ErrInvalidRefresh):
		s.setRefreshCookie(w, "", -1)
		problem(w, http.StatusUnauthorized, "invalid_refresh", "The refresh session is invalid or expired.")
	case errors.Is(err, auth.ErrSupersededRefresh):
		// The browser already has the cookie that replaced this one.
		problem(w, http.StatusConflict, "refresh_superseded", "The session has just been refreshed.")
	default:
		s.logger(r).Error("refresh session rotation failed", "operation", "auth.refresh", "error", err)
		problem(w, http.StatusServiceUnavailable, "refresh_unavailable", "The session could not be refreshed right now.")
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	token := ""
	if cookie, err := r.Cookie(refreshCookie); err == nil {
		token = cookie.Value
	} else {
		var in struct {
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) // browsers send none
		token = in.RefreshToken
	}
	if token != "" {
		if err := s.Auth.Revoke(r.Context(), token); err != nil {
			s.logger(r).Error("session could not be revoked", "operation", "auth.logout", "error", err)
		}
	}
	s.setRefreshCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sendTokens(w http.ResponseWriter, tokens auth.Tokens, native bool) {
	if !native {
		s.setRefreshCookie(w, tokens.RefreshToken, int(s.Config.RefreshTTL.Seconds()))
		tokens.RefreshToken = ""
	}
	jsonResponse(w, http.StatusOK, tokens)
}

func (s *Server) setRefreshCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Value: value, Path: "/api/v1/auth", HttpOnly: true, Secure: s.Config.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}

func (s *Server) validOrigin(r *http.Request) bool {
	o := strings.TrimRight(r.Header.Get("Origin"), "/")
	return o == "" || strings.EqualFold(o, s.Config.PublicOrigin)
}
