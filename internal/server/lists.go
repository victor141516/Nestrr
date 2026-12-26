package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/victor141516/Nestrr/internal/lists"
	"github.com/victor141516/Nestrr/internal/store"
)

var (
	listNotFound       = on(store.ErrNotFound, http.StatusNotFound, "list_not_found", "The list does not exist.")
	customListNotFound = on(store.ErrNotFound, http.StatusNotFound, "list_not_found", "The custom list does not exist.")
	listNameExists     = on(store.ErrConflict, http.StatusConflict, "list_name_exists", "A custom list with that name already exists.")
)

func listIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return idParam(w, r, "listID", "invalid_list", "Invalid list identifier.")
}

// listName reads the name that a request gives to a list.
func listName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return "", false
	}
	name := strings.TrimSpace(in.Name)
	if length := len([]rune(name)); length < 1 || length > 60 {
		problem(w, http.StatusBadRequest, "invalid_list_name", "List names must contain between 1 and 60 characters.")
		return "", false
	}
	return name, true
}

func (s *Server) listMediaLists(w http.ResponseWriter, r *http.Request) {
	found, err := s.Store.MediaLists(r.Context(), sessionOf(r).User.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"lists": found})
}

func (s *Server) createMediaList(w http.ResponseWriter, r *http.Request) {
	name, ok := listName(w, r)
	if !ok {
		return
	}
	list, err := s.Store.CreateMediaList(r.Context(), sessionOf(r).User.ID, name)
	if err != nil {
		s.fail(w, r, err, listNameExists)
		return
	}
	jsonResponse(w, http.StatusCreated, list)
}

func (s *Server) renameMediaList(w http.ResponseWriter, r *http.Request) {
	id, ok := listIDParam(w, r)
	if !ok {
		return
	}
	name, ok := listName(w, r)
	if !ok {
		return
	}
	list, err := s.Store.RenameMediaList(r.Context(), sessionOf(r).User.ID, id, name)
	if err != nil {
		s.fail(w, r, err, customListNotFound, listNameExists)
		return
	}
	jsonResponse(w, http.StatusOK, list)
}

func (s *Server) deleteMediaList(w http.ResponseWriter, r *http.Request) {
	id, ok := listIDParam(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteMediaList(r.Context(), sessionOf(r).User.ID, id); err != nil {
		s.fail(w, r, err, customListNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listMediaListItems(w http.ResponseWriter, r *http.Request) {
	id, ok := listIDParam(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	list, items, err := s.lists.Items(r.Context(), sessionOf(r).User, id, query.Get("mediaType"), query.Get("sort"), query.Get("direction"))
	if err != nil {
		s.fail(w, r, err, listNotFound)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"list": list, "items": items})
}

func (s *Server) addMediaListItem(w http.ResponseWriter, r *http.Request) {
	id, ok := listIDParam(w, r)
	if !ok {
		return
	}
	var item store.MediaListItem
	if !decode(w, r, &item) {
		return
	}
	if (item.MediaType != "movie" && item.MediaType != "tv") || item.TMDBID <= 0 {
		problem(w, http.StatusBadRequest, "invalid_list_item", "A movie or series catalog item is required.")
		return
	}
	if item.AddedAt != "" {
		addedAt, err := time.Parse(time.RFC3339Nano, item.AddedAt)
		if err != nil {
			problem(w, http.StatusBadRequest, "invalid_added_at", "The original inclusion date is invalid.")
			return
		}
		item.AddedAt = addedAt.UTC().Format(time.RFC3339Nano)
	}
	if err := s.lists.Add(r.Context(), sessionOf(r).User, id, item); err != nil {
		s.fail(w, r, err, listNotFound)
		return
	}
	jsonResponse(w, http.StatusCreated, map[string]any{"added": true})
}

func (s *Server) removeMediaListItem(w http.ResponseWriter, r *http.Request) {
	listID, ok := listIDParam(w, r)
	if !ok {
		return
	}
	id, ok := mediaIDParam(w, r)
	if !ok {
		return
	}
	kind := chi.URLParam(r, "kind")
	if kind != "movie" && kind != "tv" {
		problem(w, http.StatusBadRequest, "invalid_list_item", "Only movies and series belong to lists.")
		return
	}
	if err := s.Store.RemoveMediaListItem(r.Context(), sessionOf(r).User.ID, listID, kind, id); err != nil {
		s.fail(w, r, err, on(store.ErrNotFound, http.StatusNotFound, "list_item_not_found", "The item is not in this list."))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listMemberships(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListMemberships(r.Context(), sessionOf(r).User.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"items": items})
}

const maxBulkImportTitles = 500

func (s *Server) bulkImportMediaList(w http.ResponseWriter, r *http.Request) {
	listID, ok := listIDParam(w, r)
	if !ok {
		return
	}
	var in struct {
		Titles string `json:"titles"`
	}
	if !decode(w, r, &in) {
		return
	}
	titles := []string{}
	for line := range strings.Lines(in.Titles) {
		if line = strings.TrimSpace(line); line != "" {
			titles = append(titles, line)
		}
	}
	if len(titles) == 0 || len(titles) > maxBulkImportTitles {
		problem(w, http.StatusBadRequest, "invalid_bulk_import", "Provide between 1 and 500 titles.")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		problem(w, http.StatusInternalServerError, "streaming_unavailable", "Streaming is unavailable.")
		return
	}
	bulk, err := s.lists.PrepareBulkImport(r.Context(), sessionOf(r).User, listID)
	if err != nil {
		s.fail(w, r, err, listNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	ctx, cancel := s.streamContext(r)
	defer cancel()
	events := json.NewEncoder(w)
	// Once the answer has begun, a client that is gone is all that can fail.
	_ = bulk.Run(ctx, titles, func(event lists.BulkEvent) error {
		if err := events.Encode(event); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	})
}
