package server

import "net/http"

func (s *Server) adminState(w http.ResponseWriter, r *http.Request) {
	counts, err := s.Store.DebugCounts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"counts": counts, "integrations": s.Integrations.Statuses(), "config": map[string]any{
		"movieLibraryRoot": s.Config.MovieLibraryRoot, "showLibraryRoot": s.Config.ShowLibraryRoot, "imageCacheDir": s.Config.ImageCacheDir,
		"plarrHost": s.Config.PlarrHost, "tmdbConfigured": s.Config.TMDBBearerToken != "",
		"movieCategory": s.Config.QBittorrentMovieCategory, "showCategory": s.Config.QBittorrentShowCategory,
	}})
}

func (s *Server) clearMetadata(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.ClearMetadata(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) recommendationCatalogStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.Recommendations.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	jsonResponse(w, http.StatusOK, status)
}

func (s *Server) runRecommendationCatalog(w http.ResponseWriter, r *http.Request) {
	status, started, err := s.Recommendations.RunAsync()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	code := http.StatusOK
	if started {
		code = http.StatusAccepted
	}
	jsonResponse(w, code, status)
}
