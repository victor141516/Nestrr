package tmdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
)

type Client struct {
	BaseURL, Token string
	TTL            time.Duration
	HTTP           *http.Client
	Store          *store.Store
	Log            *slog.Logger
	refreshing     sync.Map

	mu         sync.Mutex
	closing    bool
	background sync.WaitGroup
}
type Response struct {
	Status      int
	ContentType string
	Body        []byte
	Stale       bool
}

// Get returns a document, from the cache unless force is set. An expired one is
// returned at once, marked as stale, while it is refreshed in the background.
func (c *Client) Get(ctx context.Context, path string, query url.Values, force bool) (Response, error) {
	target, err := c.url(path, query)
	if err != nil {
		return Response{}, err
	}
	key := cacheKey(target)
	if !force {
		if cached, err := c.Store.GetCache(ctx, key); err == nil {
			response := Response{Status: cached.Status, ContentType: cached.ContentType, Body: cached.Body}
			if !time.Now().Before(cached.ExpiresAt) {
				response.Stale = true
				c.refreshLater(key, target)
			}
			return response, nil
		}
	}
	return c.fetchAndCache(ctx, key, target)
}

// GetUncached always asks TMDB and leaves no trace in the cache. It is meant
// for documents that are stored elsewhere.
func (c *Client) GetUncached(ctx context.Context, path string, query url.Values) (Response, error) {
	target, err := c.url(path, query)
	if err != nil {
		return Response{}, err
	}
	return c.fetch(ctx, target)
}

func (c *Client) refreshLater(key, target string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closing {
		c.background.Go(func() { c.refresh(key, target) })
	}
}

// Close waits for the refreshes in the background, and prevents others.
func (c *Client) Close() {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	c.background.Wait()
}

func (c *Client) url(path string, query url.Values) (string, error) {
	if c.Token == "" && strings.Contains(c.BaseURL, "themoviedb.org") {
		return "", errors.New("TMDB is not configured")
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u, err := url.Parse(c.BaseURL + path)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, vals := range query {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	for k := range q {
		sort.Strings(q[k])
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func cacheKey(target string) string {
	sum := sha256.Sum256([]byte(target))
	return hex.EncodeToString(sum[:])
}

func (c *Client) refresh(key, u string) {
	if _, loaded := c.refreshing.LoadOrStore(key, true); loaded {
		return
	}
	defer c.refreshing.Delete(key)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := c.fetchAndCache(ctx, key, u); err != nil {
		c.Log.Warn("TMDB stale cache refresh failed", "operation", "tmdb.refresh", "error", err)
	}
}
func (c *Client) fetchAndCache(ctx context.Context, key, target string) (Response, error) {
	response, err := c.fetch(ctx, target)
	if err != nil {
		return response, err
	}
	now := time.Now().UTC()
	if err := c.Store.PutCache(ctx, key, store.CacheEntry{Status: response.Status, ContentType: response.ContentType, Body: response.Body, FetchedAt: now, ExpiresAt: now.Add(c.TTL)}); err != nil && ctx.Err() == nil {
		c.Log.Warn("TMDB response could not be cached", "operation", "tmdb.cache", "error", err)
	}
	return response, nil
}

// fetch returns an error together with the response when TMDB answers with
// anything but success.
func (c *Client) fetch(ctx context.Context, target string) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Response{}, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("TMDB request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return Response{}, err
	}
	response := Response{Status: res.StatusCode, ContentType: res.Header.Get("Content-Type"), Body: body}
	if response.ContentType == "" {
		response.ContentType = "application/json"
	}
	if res.StatusCode/100 != 2 {
		return response, fmt.Errorf("TMDB returned status %d", res.StatusCode)
	}
	return response, nil
}
