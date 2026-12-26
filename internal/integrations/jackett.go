package integrations

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/victor141516/Nestrr/internal/upstream"
)

type torznab struct {
	Items []struct {
		Title     string `xml:"title"`
		Link      string `xml:"link"`
		Guid      string `xml:"guid"`
		Indexer   string `xml:"jackettindexer"`
		Enclosure struct {
			URL    string `xml:"url,attr"`
			Length int64  `xml:"length,attr"`
		} `xml:"enclosure"`
		Attrs []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"attr"`
	} `xml:"channel>item"`
}

type SearchResult struct {
	ID, Title, Tracker, Link, MagnetURI string
	Seeders                             int
	Size                                int64
	Published                           string
}

func (m *Manager) get(ctx context.Context, target string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("invalid Jackett URL")
	}
	return upstream.Do(m.HTTP, request)
}

// checkJackett asks what can be searched for. That needs a valid API key, but
// unlike the rest of the API, no administrator session.
func (m *Manager) checkJackett(ctx context.Context) (problem string, err error) {
	response, err := m.get(ctx, m.JackettHost+"/api/v2.0/indexers/all/results/torznab/api?t=caps&apikey="+url.QueryEscape(m.JackettKey))
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return fmt.Sprintf("HTTP %d", response.StatusCode), nil
	}
	// Errors, such as an invalid key, are also answered with success.
	var answer struct {
		XMLName     xml.Name
		Description string `xml:"description,attr"`
	}
	if err := xml.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&answer); err != nil {
		return "invalid response", nil
	}
	if answer.XMLName.Local == "error" {
		return cmp.Or(answer.Description, "rejected"), nil
	}
	return "", nil
}

func (m *Manager) Search(ctx context.Context, query string) ([]SearchResult, error) {
	if m.JackettHost == "" || m.JackettKey == "" {
		return nil, errors.New("Jackett is not configured")
	}
	u := m.JackettHost + "/api/v2.0/indexers/all/results/torznab/api?apikey=" + url.QueryEscape(m.JackettKey) + "&t=search&q=" + url.QueryEscape(query)
	res, err := m.get(ctx, u)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, fmt.Errorf("Jackett returned HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var feed torznab
	if err = xml.Unmarshal(b, &feed); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, len(feed.Items))
	for i, item := range feed.Items {
		r := SearchResult{ID: strconv.Itoa(i), Title: item.Title, Link: item.Enclosure.URL, Size: item.Enclosure.Length}
		if r.Link == "" {
			r.Link = item.Link
		}
		for _, a := range item.Attrs {
			switch strings.ToLower(a.Name) {
			case "seeders":
				r.Seeders, _ = strconv.Atoi(a.Value)
			case "size":
				r.Size, _ = strconv.ParseInt(a.Value, 10, 64)
			case "magneturl":
				r.MagnetURI = a.Value
			case "tracker":
				r.Tracker = a.Value
			case "publishdate":
				r.Published = a.Value
			}
		}
		if r.Tracker == "" {
			r.Tracker = item.Indexer
		}
		if r.Tracker == "" {
			r.Tracker = item.Guid
		}
		out = append(out, r)
	}
	return out, nil
}

var ErrTorrentDownload = errors.New("torrent metadata download failed")

const maxTorrentFileSize = 16 << 20

func (m *Manager) downloadTorrent(ctx context.Context, rawURL string) ([]byte, string, error) {
	target, err := url.Parse(rawURL)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, "", fmt.Errorf("%w: invalid Jackett download URL", ErrTorrentDownload)
	}
	jackett, err := url.Parse(m.JackettHost)
	if err != nil || jackett.Host == "" || !strings.EqualFold(target.Host, jackett.Host) {
		return nil, "", fmt.Errorf("%w: download URL is not served by Jackett", ErrTorrentDownload)
	}
	res, err := m.get(ctx, target.String())
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrTorrentDownload, err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return nil, "", fmt.Errorf("%w: Jackett returned HTTP %d", ErrTorrentDownload, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxTorrentFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: response could not be read", ErrTorrentDownload)
	}
	if len(b) > maxTorrentFileSize {
		return nil, "", fmt.Errorf("%w: torrent file is too large", ErrTorrentDownload)
	}
	hash, err := torrentInfoHash(b)
	if err != nil {
		return nil, "", fmt.Errorf("%w: Jackett did not return a valid torrent file", ErrTorrentDownload)
	}
	return b, hash, nil
}
