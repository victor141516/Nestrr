package integrations

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"sync"
	"sync/atomic"
	"time"
)

type Status struct {
	Configured bool   `json:"configured"`
	Healthy    bool   `json:"healthy"`
	CheckedAt  string `json:"checkedAt"`
	Message    string `json:"message,omitempty"`
}

// Manager talks to the optional services that find and download torrents.
type Manager struct {
	JackettHost, JackettKey string
	QBHost, QBUser, QBPass  string
	HTTP                    *http.Client
	Log                     *slog.Logger

	loggedIn atomic.Bool
	mu       sync.RWMutex
	statuses map[string]Status
}

func New(jackettHost, jackettKey, qbHost, qbUser, qbPass string, log *slog.Logger) *Manager {
	jar, _ := cookiejar.New(nil)
	return &Manager{
		JackettHost: jackettHost, JackettKey: jackettKey, QBHost: qbHost, QBUser: qbUser, QBPass: qbPass,
		HTTP: &http.Client{Timeout: 15 * time.Second, Jar: jar}, Log: log, statuses: map[string]Status{},
	}
}

// Run watches the health of the services until the context ends.
func (m *Manager) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		m.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Statuses returns the result of the last check.
func (m *Manager) Statuses() map[string]Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	statuses := map[string]Status{
		"jackett":     {Configured: m.JackettHost != ""},
		"qbittorrent": {Configured: m.QBHost != ""},
	}
	maps.Copy(statuses, m.statuses)
	return statuses
}

func (m *Manager) check(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var services sync.WaitGroup
	for name, service := range map[string]struct {
		host string
		ask  func(context.Context) (*http.Response, error)
	}{
		"jackett":     {m.JackettHost, m.jackettConfig},
		"qbittorrent": {m.QBHost, func(ctx context.Context) (*http.Response, error) { return m.qb(ctx, "app/version", "", nil) }},
	} {
		services.Go(func() {
			status := m.health(ctx, name, service.host, service.ask)
			m.mu.Lock()
			defer m.mu.Unlock()
			m.statuses[name] = status
		})
	}
	services.Wait()
}

func (m *Manager) health(ctx context.Context, name, host string, ask func(context.Context) (*http.Response, error)) Status {
	status := Status{Configured: host != "", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	if host == "" {
		status.Message = "not configured"
		return status
	}
	response, err := ask(ctx)
	if err != nil {
		status.Message = "unreachable"
		m.Log.Warn("integration health failed", "integration", name, "operation", "health", "error", err)
		return status
	}
	response.Body.Close()
	status.Healthy = response.StatusCode/100 == 2
	if !status.Healthy {
		status.Message = fmt.Sprintf("HTTP %d", response.StatusCode)
	}
	return status
}
