package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victor141516/Nestrr/internal/config"
)

func TestWhatEveryAnswerHasInCommon(t *testing.T) {
	frontend := t.TempDir()
	for name, content := range map[string]string{"index.html": "<app>", "app.js": "code"} {
		if err := os.WriteFile(filepath.Join(frontend, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	database := newTestStore(t)
	handler := newTestServer(Options{Store: database, Config: config.Config{FrontendDir: frontend, PublicOrigin: "https://nestrr.test", PlarrHost: "https://plarr.test/x"}}).Handler()
	send := func(method, path, origin, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Origin", origin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for path, want := range map[string]string{"/": "<app>", "/lists/3": "<app>", "/api/v1/nothing": "<app>", "/app.js": "code"} {
		if r := send(http.MethodGet, path, "", ""); r.Code != http.StatusOK || r.Body.String() != want {
			t.Errorf("%s: %d %q", path, r.Code, r.Body)
		}
	}
	r := send(http.MethodGet, "/healthz", "https://nestrr.test/", "")
	if policy := r.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "frame-src 'self' https://plarr.test;") || r.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("security headers: %v", r.Header())
	}
	if r.Header().Get("Access-Control-Allow-Origin") == "" || send(http.MethodGet, "/healthz", "https://other.test", "").Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("only the public origin may read the answers")
	}
	if r := send(http.MethodOptions, "/api/v1/me", "https://nestrr.test", ""); r.Code != http.StatusNoContent {
		t.Errorf("preflight: %d", r.Code)
	}
	for _, body := range []string{`{"username":"admin","password":"x","unknown":1}`, `{`, `{"username":"` + strings.Repeat("a", 1<<20) + `"}`} {
		if r := send(http.MethodPost, "/api/v1/auth/login", "", body); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "invalid_json") {
			t.Errorf("body of %d bytes: %d %s", len(body), r.Code, r.Body)
		}
	}
	if r := send(http.MethodGet, "/api/v1/me", "", ""); r.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", r.Code)
	}
}
