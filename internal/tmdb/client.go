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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
)

// refreshWorkers is how many documents are refreshed at once. A big library
// expires all of it together, and TMDB would refuse to answer everybody.
const refreshWorkers = 3

type Client struct {
	BaseURL, Token string
	TTL            time.Duration
	HTTP           *http.Client
	Store          *store.Store
	Log            *slog.Logger

	mu         sync.Mutex
	waiting    map[string]string // expired documents to refresh, by cache key
	workers    int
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
	if _, waiting := c.waiting[key]; c.closing || waiting {
		return
	}
	if c.waiting == nil {
		c.waiting = map[string]string{}
	}
	c.waiting[key] = target
	if c.workers < refreshWorkers {
		c.workers++
		c.background.Go(c.refreshWaiting)
	}
}

// refreshWaiting refreshes documents until none is waiting.
func (c *Client) refreshWaiting() {
	for {
		c.mu.Lock()
		var key, target string
		for key, target = range c.waiting {
			break
		}
		if key == "" || c.closing {
			c.workers--
			c.mu.Unlock()
			return
		}
		delete(c.waiting, key)
		c.mu.Unlock()
		c.refresh(key, target)
	}
}

// Close waits for the refreshes that are running, and prevents others.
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

func (c *Client) refresh(key, target string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := c.fetchAndCache(ctx, key, target); err != nil {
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

const (
	fetchAttempts = 4
	maxFetchPause = 5 * time.Second
)

// fetch asks again for as long as TMDB is too busy, a few times. It returns an
// error together with the response when that is anything but success.
func (c *Client) fetch(ctx context.Context, target string) (Response, error) {
	for attempt := 1; ; attempt++ {
		response, pause, err := c.ask(ctx, target)
		if response.Status != http.StatusTooManyRequests || attempt == fetchAttempts {
			return response, err
		}
		if pause <= 0 {
			pause = time.Duration(attempt) * 500 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return response, err
		case <-time.After(min(pause, maxFetchPause)):
		}
	}
}

// ask also returns how long TMDB wants to be left alone, if it says so.
func (c *Client) ask(ctx context.Context, target string) (answer Response, pause time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Response{}, 0, err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Response{}, 0, fmt.Errorf("TMDB request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return Response{}, 0, err
	}
	response := Response{Status: res.StatusCode, ContentType: res.Header.Get("Content-Type"), Body: body}
	if response.ContentType == "" {
		response.ContentType = "application/json"
	}
	if res.StatusCode/100 != 2 {
		seconds, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		return response, time.Duration(seconds) * time.Second, fmt.Errorf("TMDB returned status %d", res.StatusCode)
	}
	return response, 0, nil
}
