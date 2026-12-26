package server

import (
	"net/http"
	"time"

	"github.com/victor141516/Nestrr/internal/integrations"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.Ping(r.Context()); err != nil {
		problem(w, http.StatusServiceUnavailable, "database_unavailable", "Database unavailable.")
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"status": "ok", "service": "nestrr"})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	exists, err := s.Store.AdminExists(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"needsBootstrap": !exists, "plarrConfigured": s.plarr.Configured(), "rottenTomatoesEnabled": s.Ratings.Enabled()})
}

func (s *Server) integrationStatus(w http.ResponseWriter, r *http.Request) {
	statuses := s.Integrations.Statuses()
	player := integrations.Status{Configured: s.plarr.Configured(), CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	switch {
	case !player.Configured:
		player.Message = "not configured"
	case s.plarr.Healthy(r.Context()):
		player.Healthy = true
	default:
		player.Message = "unreachable"
	}
	statuses["plarr"] = player
	jsonResponse(w, http.StatusOK, map[string]any{"integrations": statuses, "categories": map[string]string{"movie": s.Config.QBittorrentMovieCategory, "show": s.Config.QBittorrentShowCategory}})
}
