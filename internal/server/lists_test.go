package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/victor141516/Nestrr/internal/store"
)

func TestAddListItemRejectsInvalidRestoreDate(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "nestrr.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	user, _ := db.CreateFirstAdmin(ctx, "admin", "hash", "es-ES")
	list, _ := db.SystemMediaList(ctx, user.ID, "favorites")

	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/lists/%d/items", list.ID), bytes.NewBufferString(`{"mediaType":"movie","tmdbId":550,"title":"Fight Club","addedAt":"yesterday"}`))
	req = as(user, req, "listID", fmt.Sprint(list.ID))
	response := httptest.NewRecorder()

	newTestServer(Options{Store: db}).addMediaListItem(response, req)
	if response.Code != 400 {
		t.Fatalf("invalid inclusion date returned %d: %s", response.Code, response.Body.String())
	}
}

func TestListPresentationFollowsUserLanguageFromSharedMetadata(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "nestrr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	user, err := db.CreateFirstAdmin(ctx, "admin", "hash", "es-ES")
	if err != nil {
		t.Fatal(err)
	}
	list, _ := db.SystemMediaList(ctx, user.ID, "favorites")
	if _, _, err := db.AddMediaListItem(ctx, user.ID, list.ID, store.MediaListItem{MediaType: "movie", TMDBID: 7, Title: "Stale snapshot"}); err != nil {
		t.Fatal(err)
	}
	if err := db.PutMetadata(ctx, "movie", 7, "es-ES", []byte(`{"id":7,"title":"Título español","overview":"ES"}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.PutMetadata(ctx, "movie", 7, "en-US", []byte(`{"id":7,"title":"English title","overview":"EN"}`)); err != nil {
		t.Fatal(err)
	}
	server := newTestServer(Options{Store: db})
	requestItems := func() string {
		req := httptest.NewRequest("GET", fmt.Sprintf("/api/v1/lists/%d/items", list.ID), nil)
		req = as(user, req, "listID", fmt.Sprint(list.ID))
		response := httptest.NewRecorder()
		server.listMediaListItems(response, req)
		if response.Code != 200 {
			t.Fatalf("list response %d: %s", response.Code, response.Body.String())
		}
		var body struct {
			Items []store.MediaListItem `json:"items"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body.Items) != 1 {
			t.Fatalf("invalid list response: %s %v", response.Body.String(), err)
		}
		return body.Items[0].Title
	}
	if title := requestItems(); title != "Título español" {
		t.Fatalf("Spanish shared translation not used: %q", title)
	}
	if user, err = db.SetPreferences(ctx, user.ID, "en-US", "#ff624f"); err != nil {
		t.Fatal(err)
	}
	if title := requestItems(); title != "English title" {
		t.Fatalf("language change did not select shared translation: %q", title)
	}
}
