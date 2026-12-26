package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func (s *Server) logger(r *http.Request) *slog.Logger {
	return s.Log.With("requestId", middleware.GetReqID(r.Context()))
}

// known is how an expected error is explained to the client.
type known struct {
	err           error
	status        int
	code, message string
}

func on(err error, status int, code, message string) known { return known{err, status, code, message} }

// fail answers a request that could not be completed. Errors that the handler
// does not expect are faults, so their details only go to the log.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error, expected ...known) {
	for _, k := range expected {
		if errors.Is(err, k.err) {
			problem(w, k.status, k.code, k.message)
			return
		}
	}
	if r.Context().Err() == nil { // otherwise nobody is waiting any more
		s.logger(r).Error("request failed", "path", r.URL.Path, "error", err)
	}
	problem(w, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		problem(w, 400, "invalid_json", "The request body is invalid.")
		return false
	}
	return true
}

func jsonResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonBytes(w http.ResponseWriter, status int, contentType string, b []byte) {
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func problem(w http.ResponseWriter, status int, code, message string) {
	jsonResponse(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}

// idParam reads an identifier from the path, or answers that it is invalid.
func idParam(w http.ResponseWriter, r *http.Request, name, code, message string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil {
		problem(w, http.StatusBadRequest, code, message)
	}
	return id, err == nil
}

func mediaIDParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, ok := idParam(w, r, "id", "invalid_item", "Invalid catalog identifier.")
	return int(id), ok
}
