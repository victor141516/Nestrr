package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/store"
)

func TestRefreshInfrastructureFailureDoesNotClearValidCookie(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "refresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	hash, _ := auth.HashPassword("a secure password")
	user, _ := database.CreateFirstAdmin(ctx, "admin", hash, "en-US")
	manager := &auth.Manager{Store: database, Secret: []byte("12345678901234567890123456789012"), AccessTTL: time.Hour, RefreshTTL: time.Hour}
	tokens, err := manager.Issue(ctx, user, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	request.AddCookie(&http.Cookie{Name: "nestrr_refresh", Value: tokens.RefreshToken})
	response := httptest.NewRecorder()
	newTestServer(Options{Auth: manager}).refresh(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("infrastructure failure returned %d: %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Header().Get("Set-Cookie"), "nestrr_refresh=") {
		t.Fatalf("valid refresh cookie was cleared: %q", response.Header().Get("Set-Cookie"))
	}
}

func TestInvalidRefreshClearsCookie(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "refresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	manager := &auth.Manager{Store: database, Secret: []byte("12345678901234567890123456789012"), AccessTTL: time.Hour, RefreshTTL: time.Hour}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	request.AddCookie(&http.Cookie{Name: "nestrr_refresh", Value: "not-a-valid-session"})
	response := httptest.NewRecorder()
	newTestServer(Options{Auth: manager}).refresh(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("invalid refresh returned %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Header().Get("Set-Cookie"), "nestrr_refresh=") {
		t.Fatalf("invalid refresh cookie was not cleared: %q", response.Header().Get("Set-Cookie"))
	}
}

func TestTabsThatRefreshTogetherKeepTheSession(t *testing.T) {
	database := newTestStore(t)
	user, _ := database.CreateFirstAdmin(context.Background(), "admin", "hash", "en-US")
	manager := &auth.Manager{Store: database, Secret: []byte("12345678901234567890123456789012"), AccessTTL: time.Hour, RefreshTTL: time.Hour}
	tokens, err := manager.Issue(context.Background(), user, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(Options{Store: database, Auth: manager})
	refresh := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
		request.AddCookie(&http.Cookie{Name: refreshCookie, Value: tokens.RefreshToken})
		response := httptest.NewRecorder()
		s.refresh(response, request)
		return response
	}
	if first := refresh(); first.Code != http.StatusOK {
		t.Fatalf("first tab: %d %s", first.Code, first.Body)
	}
	second := refresh()
	if second.Code != http.StatusConflict || !strings.Contains(second.Body.String(), "refresh_superseded") || second.Header().Get("Set-Cookie") != "" {
		t.Fatalf("second tab: %d %s %v", second.Code, second.Body, second.Header())
	}
}

func TestAccountsAreNotRevealedNorOutlivedByTheirTokens(t *testing.T) {
	database := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashPassword("a secure password")
	admin, _ := database.CreateFirstAdmin(ctx, "admin", hash, "en-US")
	member, _ := database.CreateUser(ctx, admin.ID, "member", hash, "en-US")
	manager := &auth.Manager{Store: database, Secret: []byte("12345678901234567890123456789012"), AccessTTL: time.Hour, RefreshTTL: time.Hour}
	handler := newTestServer(Options{Store: database, Auth: manager}).Handler()
	send := func(method, path, token, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for _, body := range []string{`{"username":"admin","password":"wrong password"}`, `{"username":"nobody","password":"wrong password"}`} {
		if r := send(http.MethodPost, "/api/v1/auth/login", "", body); r.Code != http.StatusUnauthorized || !strings.Contains(r.Body.String(), "invalid_credentials") {
			t.Errorf("%s: %d %s", body, r.Code, r.Body)
		}
	}
	adminTokens, _ := manager.Issue(ctx, admin, 0)
	memberTokens, _ := manager.Issue(ctx, member, 0)
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodPost, "/api/v1/admin/users", `{"username":"Member","password":"a secure password"}`, 409, "username_unavailable"},
		{http.MethodPatch, "/api/v1/admin/users/99", `{"username":"other"}`, 404, "user_not_found"},
		{http.MethodPut, "/api/v1/admin/users/99/password", `{"password":"a secure password"}`, 404, "user_not_found"},
		{http.MethodDelete, "/api/v1/admin/users/1", "", 400, "delete_failed"},
		{http.MethodDelete, "/api/v1/admin/users/99", "", 404, "user_not_found"},
		{http.MethodDelete, "/api/v1/admin/users/2", "", 204, ""},
	} {
		if r := send(tc.method, tc.path, adminTokens.AccessToken, tc.body); r.Code != tc.status || !strings.Contains(r.Body.String(), tc.code) {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, r.Code, r.Body)
		}
	}
	if r := send(http.MethodGet, "/api/v1/me", memberTokens.AccessToken, ""); r.Code != http.StatusUnauthorized {
		t.Errorf("a deleted user is still in: %d %s", r.Code, r.Body)
	}
}

func TestNativeClientsCanLogOut(t *testing.T) {
	database := newTestStore(t)
	user, _ := database.CreateFirstAdmin(context.Background(), "admin", "hash", "en-US")
	manager := &auth.Manager{Store: database, Secret: []byte("12345678901234567890123456789012"), AccessTTL: time.Hour, RefreshTTL: time.Hour}
	tokens, _ := manager.Issue(context.Background(), user, 0)
	response := httptest.NewRecorder()
	newTestServer(Options{Store: database, Auth: manager}).logout(response, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"refreshToken":"`+tokens.RefreshToken+`"}`)))
	if _, err := manager.Rotate(context.Background(), tokens.RefreshToken); response.Code != http.StatusNoContent || !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("%d, then %v", response.Code, err)
	}
}
