package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/store"
)

func TestSetupPublishesRatingCapability(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "setup.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/setup", nil)

	response := httptest.NewRecorder()
	newTestServer(Options{Store: database}).setup(response, request)
	var disabled map[string]any
	json.Unmarshal(response.Body.Bytes(), &disabled)
	if disabled["rottenTomatoesEnabled"] != false {
		t.Fatalf("unconfigured ratings were advertised: %s", response.Body.String())
	}

	response = httptest.NewRecorder()
	newTestServer(Options{Store: database, Ratings: &ratings.Service{MDBListAPIKey: "key"}}).setup(response, request)
	var enabled map[string]any
	json.Unmarshal(response.Body.Bytes(), &enabled)
	if enabled["rottenTomatoesEnabled"] != true {
		t.Fatalf("configured ratings were hidden: %s", response.Body.String())
	}
}
