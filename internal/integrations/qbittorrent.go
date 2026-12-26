package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

const formType = "application/x-www-form-urlencoded"

// qb calls the qBittorrent API, posting the body if there is one. Its session
// is kept until qBittorrent stops accepting it.
func (m *Manager) qb(ctx context.Context, path, contentType string, body []byte) (*http.Response, error) {
	if m.QBHost == "" {
		return nil, errors.New("qBittorrent is not configured")
	}
	if !m.loggedIn.Load() {
		if err := m.loginQB(ctx); err != nil {
			return nil, err
		}
	}
	response, err := m.sendQB(ctx, path, contentType, body)
	if err != nil || response.StatusCode != http.StatusForbidden {
		return response, err
	}
	response.Body.Close()
	m.loggedIn.Store(false)
	if err := m.loginQB(ctx); err != nil {
		return nil, err
	}
	return m.sendQB(ctx, path, contentType, body)
}

func (m *Manager) sendQB(ctx context.Context, path, contentType string, body []byte) (*http.Response, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	request, err := http.NewRequestWithContext(ctx, method, m.QBHost+"/api/v2/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	request.Header.Set("Referer", m.QBHost)
	return m.HTTP.Do(request)
}

func (m *Manager) checkQB(ctx context.Context) (problem string, err error) {
	response, err := m.qb(ctx, "app/version", "", nil)
	if err != nil {
		return "", err
	}
	response.Body.Close()
	if response.StatusCode/100 != 2 {
		problem = fmt.Sprintf("HTTP %d", response.StatusCode)
	}
	return problem, nil
}

func (m *Manager) loginQB(ctx context.Context) error {
	form := url.Values{"username": {m.QBUser}, "password": {m.QBPass}}
	response, err := m.sendQB(ctx, "auth/login", formType, []byte(form.Encode()))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	// qBittorrent 5.2 answers a successful login with 204 No Content, and older
	// releases with 200 and "Ok.".
	answer := strings.TrimSpace(string(body))
	if response.StatusCode/100 != 2 || (answer != "" && !strings.EqualFold(answer, "Ok.")) {
		return errors.New("qBittorrent authentication failed")
	}
	m.loggedIn.Store(true)
	return nil
}

type SubmitRequest struct{ URL, Category string }

type TorrentInfo struct {
	Hash     string  `json:"infoHash"`
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
}

// Submit adds a magnet link, or a torrent file that Jackett serves.
func (m *Manager) Submit(ctx context.Context, in SubmitRequest) (string, error) {
	hash, isMagnet := magnetInfoHash(in.URL)
	var torrentFile []byte
	if !isMagnet {
		var err error
		torrentFile, hash, err = m.downloadTorrent(ctx, in.URL)
		if err != nil {
			return "", err
		}
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if len(torrentFile) > 0 {
		part, err := w.CreateFormFile("torrents", "download.torrent")
		if err != nil {
			return "", err
		}
		if _, err = part.Write(torrentFile); err != nil {
			return "", err
		}
	} else if err := w.WriteField("urls", in.URL); err != nil {
		return "", err
	}
	if err := w.WriteField("category", in.Category); err != nil {
		return "", err
	}
	if err := w.WriteField("autoTMM", "true"); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	res, err := m.qb(ctx, "torrents/add", w.FormDataContentType(), body.Bytes())
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("qBittorrent rejected submission")
	}

	response := strings.TrimSpace(string(b))
	if response == "" || strings.EqualFold(response, "Ok.") {
		return hash, nil
	}

	// qBittorrent 5.2 returns a JSON submission report instead of "Ok.".
	var report struct {
		AddedTorrentIDs []string `json:"added_torrent_ids"`
		FailureCount    int      `json:"failure_count"`
		PendingCount    int      `json:"pending_count"`
		SuccessCount    int      `json:"success_count"`
	}
	// A pending remote URL is not a successful add: qBittorrent can acknowledge
	// it and then fail to fetch it later. HTTP results are uploaded as .torrent
	// files above, so success here means the torrent was actually parsed/added.
	if err := json.Unmarshal(b, &report); err != nil || report.FailureCount > 0 || report.PendingCount > 0 || report.SuccessCount < 1 {
		return "", fmt.Errorf("qBittorrent rejected submission")
	}
	if len(report.AddedTorrentIDs) > 0 {
		hash = report.AddedTorrentIDs[0]
	}
	return hash, nil
}

func (m *Manager) Torrent(ctx context.Context, hash string) (TorrentInfo, bool, error) {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if !validInfoHash(hash) {
		return TorrentInfo{}, false, errors.New("invalid torrent info hash")
	}
	res, err := m.qb(ctx, "torrents/info?"+url.Values{"hashes": {hash}}.Encode(), "", nil)
	if err != nil {
		return TorrentInfo{}, false, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return TorrentInfo{}, false, fmt.Errorf("qBittorrent rejected torrent status request")
	}
	var torrents []struct {
		Hash     string  `json:"hash"`
		Name     string  `json:"name"`
		State    string  `json:"state"`
		Progress float64 `json:"progress"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&torrents); err != nil {
		return TorrentInfo{}, false, fmt.Errorf("invalid qBittorrent torrent status response: %w", err)
	}
	for _, torrent := range torrents {
		if strings.EqualFold(torrent.Hash, hash) {
			return TorrentInfo{Hash: strings.ToLower(torrent.Hash), Name: torrent.Name, State: torrent.State, Progress: torrent.Progress}, true, nil
		}
	}
	return TorrentInfo{}, false, nil
}

func (m *Manager) ForceStartMany(ctx context.Context, hashes []string) error {
	normalized := make([]string, 0, len(hashes))
	seen := map[string]bool{}
	for _, hash := range hashes {
		hash = strings.ToLower(strings.TrimSpace(hash))
		if !validInfoHash(hash) {
			return errors.New("invalid torrent info hash")
		}
		if !seen[hash] {
			seen[hash] = true
			normalized = append(normalized, hash)
		}
	}
	if len(normalized) == 0 {
		return errors.New("at least one torrent info hash is required")
	}
	form := url.Values{"hashes": {strings.Join(normalized, "|")}, "value": {"true"}}
	res, err := m.qb(ctx, "torrents/setForceStart", formType, []byte(form.Encode()))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("qBittorrent rejected force start")
	}
	return nil
}
