package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/config"
	"github.com/victor141516/Nestrr/internal/integrations"
	"github.com/victor141516/Nestrr/internal/keywords"
	"github.com/victor141516/Nestrr/internal/ratings"
	"github.com/victor141516/Nestrr/internal/recommendations"
	"github.com/victor141516/Nestrr/internal/server"
	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

const (
	shutdownGrace    = 15 * time.Second
	sessionRetention = 7 * 24 * time.Hour
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("Nestrr stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	db, err := store.Open(cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	client := &http.Client{Timeout: 20 * time.Second}
	services := integrations.New(cfg.JackettHost, cfg.JackettAPIKey, cfg.QBittorrentHost, cfg.QBittorrentUsername, cfg.QBittorrentPassword, log)
	keywordCatalog := keywords.New(db, client, log)
	tmdbClient := &tmdb.Client{BaseURL: cfg.TMDBBaseURL, Token: cfg.TMDBBearerToken, TTL: cfg.TMDBCacheTTL, HTTP: client, Store: db, Log: log}
	recommendationService := recommendations.New(db, tmdbClient, log)
	app := server.New(server.Options{
		Config: cfg, Store: db, TMDB: tmdbClient, Recommendations: recommendationService, Keywords: keywordCatalog, Integrations: services, Log: log, HTTP: client,
		Auth:    &auth.Manager{Store: db, Secret: []byte(cfg.JWTSecret), AccessTTL: cfg.AccessTTL, RefreshTTL: cfg.RefreshTTL},
		Ratings: &ratings.Service{MDBListBaseURL: cfg.MDBListBaseURL, MDBListAPIKey: cfg.MDBListAPIKey, OMDbBaseURL: cfg.OMDbBaseURL, OMDbAPIKey: cfg.OMDbAPIKey, TMDB: tmdbClient, HTTP: client, Store: db, Log: log},
	})

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	log.Info("Nestrr listening", "address", cfg.ListenAddr, "publicOrigin", cfg.PublicOrigin)
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	srv.RegisterOnShutdown(app.StopStreams)

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var background sync.WaitGroup
	for _, task := range []func(context.Context){services.Run, keywordCatalog.Run, recommendationService.Run, func(ctx context.Context) { pruneSessions(ctx, db, log) }} {
		background.Go(func() { task(ctx) })
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()

	select {
	case err = <-served: // it was not asked to stop
		stop()
	case <-ctx.Done():
		grace, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		err = srv.Shutdown(grace)
	}
	// The database closes after everything that uses it.
	background.Wait()
	tmdbClient.Wait()
	if errors.Is(err, context.DeadlineExceeded) {
		log.Warn("some requests did not finish in time")
		return nil
	}
	return err
}

func pruneSessions(ctx context.Context, db *store.Store, log *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if err := db.PruneRefreshSessions(ctx, time.Now().Add(-sessionRetention)); err != nil && ctx.Err() == nil {
			log.Warn("old sessions could not be deleted", "operation", "sessions.prune", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
