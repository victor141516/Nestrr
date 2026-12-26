package server

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/store"
)

var accentColors = map[string]bool{
	"#ff624f": true,
	"#f59e0b": true,
	"#84cc16": true,
	"#14b8a6": true,
	"#38bdf8": true,
	"#818cf8": true,
	"#a78bfa": true,
	"#f472b6": true,
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	current := sessionOf(r)
	jsonResponse(w, http.StatusOK, map[string]any{"user": current.User, "impersonating": current.ActorAdminID != 0, "actorAdminId": current.ActorAdminID})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Language    *string `json:"language"`
		AccentColor *string `json:"accentColor"`
	}
	if !decode(w, r, &in) {
		return
	}
	user := sessionOf(r).User
	language, accentColor := user.Language, user.AccentColor
	if in.Language != nil {
		language = strings.TrimSpace(*in.Language)
		if len(language) < 2 || len(language) > 20 {
			problem(w, 400, "invalid_language", "Language must be a BCP 47 language tag.")
			return
		}
	}
	if in.AccentColor != nil {
		accentColor = strings.ToLower(strings.TrimSpace(*in.AccentColor))
		if !accentColors[accentColor] {
			problem(w, 400, "invalid_accent_color", "Accent color is not supported.")
			return
		}
	}
	user, err := s.Store.SetPreferences(r.Context(), user.ID, language, accentColor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, 200, user)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	username, hash, language, invalid := in.register()
	if invalid != nil {
		problem(w, invalid.status, invalid.code, invalid.message)
		return
	}
	user, err := s.Store.CreateUser(r.Context(), sessionOf(r).actor(), username, hash, language)
	if err != nil {
		s.fail(w, r, err, on(store.ErrConflict, http.StatusConflict, "username_unavailable", "That username is already in use."))
		return
	}
	jsonResponse(w, http.StatusCreated, user)
}

func userIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return idParam(w, r, "id", "invalid_user", "Invalid user identifier.")
}

var userNotFound = on(store.ErrNotFound, http.StatusNotFound, "user_not_found", "The user does not exist.")

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userIDParam(w, r)
	if !ok {
		return
	}
	var in struct{ Username, Language string }
	if !decode(w, r, &in) {
		return
	}
	existing, err := s.Store.UserByID(r.Context(), id)
	if err != nil {
		s.fail(w, r, err, userNotFound)
		return
	}
	username := cmp.Or(strings.TrimSpace(in.Username), existing.Username)
	language := cmp.Or(strings.TrimSpace(in.Language), existing.Language)
	if err = validateUsername(username); err != nil {
		problem(w, http.StatusBadRequest, "invalid_username", err.Error())
		return
	}
	user, err := s.Store.UpdateUser(r.Context(), sessionOf(r).actor(), id, username, language)
	if err != nil {
		s.fail(w, r, err, userNotFound, on(store.ErrConflict, http.StatusConflict, "update_failed", "The user could not be updated."))
		return
	}
	jsonResponse(w, http.StatusOK, user)
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := userIDParam(w, r)
	if !ok {
		return
	}
	var in struct{ Password string }
	if !decode(w, r, &in) {
		return
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		problem(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	if err = s.Store.ResetPassword(r.Context(), sessionOf(r).actor(), id, hash); err != nil {
		s.fail(w, r, err, userNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userIDParam(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteUser(r.Context(), sessionOf(r).actor(), id); err != nil {
		s.fail(w, r, err, userNotFound, on(store.ErrAdministrator, http.StatusBadRequest, "delete_failed", store.ErrAdministrator.Error()))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) impersonate(w http.ResponseWriter, r *http.Request) {
	id, ok := userIDParam(w, r)
	if !ok {
		return
	}
	user, err := s.Store.UserByID(r.Context(), id)
	if err == nil && user.IsAdmin {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err, on(store.ErrNotFound, http.StatusBadRequest, "invalid_impersonation", "Only a normal user can be impersonated."))
		return
	}
	actor := sessionOf(r).actor()
	s.Store.Audit(r.Context(), actor, id, "user.impersonate", nil)
	s.issue(w, r, user, actor, false)
}

func (s *Server) stopImpersonation(w http.ResponseWriter, r *http.Request) {
	current := sessionOf(r)
	if current.ActorAdminID == 0 {
		problem(w, http.StatusBadRequest, "not_impersonating", "This session is not impersonating a user.")
		return
	}
	admin, err := s.Store.UserByID(r.Context(), current.ActorAdminID)
	if err == nil && !admin.IsAdmin {
		err = store.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err, on(store.ErrNotFound, http.StatusForbidden, "administrator_missing", "The administrator identity is unavailable."))
		return
	}
	s.Store.Audit(r.Context(), admin.ID, current.User.ID, "user.impersonation_stop", nil)
	s.issue(w, r, admin, 0, false)
}
