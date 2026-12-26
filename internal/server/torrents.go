package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/victor141516/Nestrr/internal/integrations"
)

func (s *Server) torrentSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		problem(w, http.StatusBadRequest, "query_required", "A search query is required.")
		return
	}
	results, err := s.Integrations.Search(r.Context(), query)
	if err != nil {
		s.logger(r).Error("Jackett search failed", "operation", "jackett.search", "error", err)
		problem(w, http.StatusBadGateway, "torrent_search_failed", "The torrent search service could not complete the request.")
		return
	}
	jsonResponse(w, http.StatusOK, map[string]any{"results": results, "query": query})
}

func (s *Server) torrentSubmit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL, Category, MediaType string
		TMDBID                   int
	}
	if !decode(w, r, &in) {
		return
	}
	if in.URL == "" || (in.Category != s.Config.QBittorrentMovieCategory && in.Category != s.Config.QBittorrentShowCategory) {
		problem(w, http.StatusBadRequest, "invalid_submission", "A result URL and category are required.")
		return
	}
	hash, err := s.Integrations.Submit(r.Context(), integrations.SubmitRequest{URL: in.URL, Category: in.Category})
	if errors.Is(err, integrations.ErrTorrentDownload) {
		s.logger(r).Error("Jackett torrent download failed", "operation", "jackett.download", "error", err)
		problem(w, http.StatusBadGateway, "torrent_download_failed", "Jackett could not download this torrent. Try another search result.")
		return
	}
	if err != nil {
		s.logger(r).Error("qBittorrent submission failed", "operation", "qbittorrent.submit", "error", err)
		problem(w, http.StatusBadGateway, "torrent_submission_failed", "qBittorrent did not accept the torrent.")
		return
	}
	if hash != "" && in.TMDBID > 0 {
		// The download has begun: without this, its progress is just not shown.
		if err := s.Store.AssociateTorrent(r.Context(), sessionOf(r).User.ID, torrentKind(in.MediaType), in.TMDBID, hash, in.Category); err != nil {
			s.logger(r).Error("torrent could not be associated", "operation", "torrents.associate", "tmdbId", in.TMDBID, "error", err)
		}
	}
	jsonResponse(w, http.StatusAccepted, map[string]any{"accepted": true, "infoHash": hash})
}

// torrentKind returns the name under which the torrents of a title are stored.
func torrentKind(mediaType string) string {
	if mediaType == "tv" {
		return "show"
	}
	return mediaType
}

func canForceStart(state string) bool { return state == "stalledDL" || state == "queuedDL" }

func (s *Server) torrentForceStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MediaType string
		TMDBID    int
	}
	if !decode(w, r, &in) {
		return
	}
	if in.TMDBID <= 0 || !slices.Contains([]string{"movie", "tv", "show", "episode"}, in.MediaType) {
		problem(w, http.StatusBadRequest, "invalid_torrent", "A valid media item is required.")
		return
	}
	associations, err := s.Store.TorrentAssociations(r.Context(), sessionOf(r).User.ID, torrentKind(in.MediaType), in.TMDBID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(associations) == 0 {
		problem(w, http.StatusNotFound, "torrent_not_found", "No torrent is associated with this media item.")
		return
	}
	hashes, forceable := []string{}, false
	for _, association := range associations {
		torrent, found, err := s.Integrations.Torrent(r.Context(), association.InfoHash)
		if err != nil {
			s.logger(r).Error("torrent status failed", "operation", "qbittorrent.status", "error", err)
			problem(w, http.StatusBadGateway, "torrent_status_failed", "qBittorrent could not report an associated torrent.")
			return
		}
		if found {
			hashes = append(hashes, association.InfoHash)
			forceable = forceable || canForceStart(torrent.State)
		}
	}
	if len(hashes) == 0 {
		problem(w, http.StatusNotFound, "torrent_not_found", "The associated torrent no longer exists in qBittorrent.")
		return
	}
	if !forceable {
		problem(w, http.StatusConflict, "torrent_not_forceable", "Only a stalled or queued download can be force started.")
		return
	}
	if err := s.Integrations.ForceStartMany(r.Context(), hashes); err != nil {
		s.logger(r).Error("torrent force start failed", "operation", "qbittorrent.force_start", "error", err)
		problem(w, http.StatusBadGateway, "torrent_force_start_failed", "qBittorrent could not force start this torrent.")
		return
	}
	jsonResponse(w, http.StatusAccepted, map[string]any{"accepted": true, "forced": len(hashes)})
}
