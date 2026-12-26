package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/victor141516/Nestrr/internal/availability"
)

const maxAvailabilityItems = 200

func (s *Server) checkAvailability(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []availability.Input `json:"items"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Items) > maxAvailabilityItems {
		problem(w, http.StatusBadRequest, "too_many_items", "At most 200 items may be checked at once.")
		return
	}
	items := make([]availability.Output, 0, len(in.Items))
	err := s.availability.ResolveEach(r.Context(), sessionOf(r).User.ID, in.Items, func(item availability.Output) error {
		items = append(items, item)
		return nil
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) streamAvailability(w http.ResponseWriter, r *http.Request) {
	raw, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("items"))
	if err != nil {
		problem(w, http.StatusBadRequest, "invalid_items", "Items must be base64url-encoded JSON.")
		return
	}
	var items []availability.Input
	if json.Unmarshal(raw, &items) != nil || len(items) > maxAvailabilityItems {
		problem(w, http.StatusBadRequest, "invalid_items", "Invalid availability items.")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		problem(w, http.StatusInternalServerError, "stream_unsupported", "Streaming is unavailable.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := s.streamContext(r)
	defer cancel()
	// Once the answer has begun, a client that is gone is all that can fail.
	_ = s.availability.ResolveEach(ctx, sessionOf(r).User.ID, items, func(item availability.Output) error {
		data, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "event: availability\ndata: %s\n\n", data); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	})
}

func (s *Server) library(w http.ResponseWriter, r *http.Request) {
	items, err := s.availability.Library(r.Context(), sessionOf(r).Language)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mediaTypes, documents := []string{}, []*json.RawMessage{}
	for i := range items {
		if items[i].TMDBID > 0 {
			mediaTypes, documents = append(mediaTypes, items[i].MediaType), append(documents, &items[i].Metadata)
		}
	}
	s.catalog.EnrichDocuments(r.Context(), mediaTypes, documents)
	jsonResponse(w, http.StatusOK, map[string]any{"items": items})
}
