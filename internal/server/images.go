package server

import (
	"cmp"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"

	"github.com/victor141516/Nestrr/internal/images"
)

// image serves a stored image by its name.
func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "asset")
	if !images.ValidName(name) {
		problem(w, http.StatusBadRequest, "invalid_asset", "Invalid asset name.")
		return
	}
	if _, err := os.Stat(s.images.File(name)); err != nil {
		problem(w, http.StatusNotFound, "asset_not_found", "Cached image not found.")
		return
	}
	s.serveImage(w, r, name)
}

// imageProxy serves an image of TMDB. Browsers load it without a token.
func (s *Server) imageProxy(w http.ResponseWriter, r *http.Request) {
	path, size := r.URL.Query().Get("path"), cmp.Or(r.URL.Query().Get("size"), "w500")
	if !images.ValidSize(size) {
		problem(w, http.StatusBadRequest, "invalid_image_size", "Invalid artwork size.")
		return
	}
	if !images.ValidPath(path) {
		problem(w, http.StatusBadRequest, "invalid_image_path", "Invalid artwork path.")
		return
	}
	name, err := s.images.Ensure(r.Context(), path, size)
	if err != nil {
		if r.Context().Err() == nil {
			s.logger(r).Warn("artwork could not be cached", "operation", "images.cache", "path", path, "size", size, "error", err)
		}
		problem(w, http.StatusBadGateway, "image_unavailable", "The artwork could not be cached.")
		return
	}
	s.serveImage(w, r, name)
}

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", images.ETag(name))
	http.ServeFile(w, r, s.images.File(name))
}
