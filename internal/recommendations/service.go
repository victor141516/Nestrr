package recommendations

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/victor141516/Nestrr/internal/store"
	"github.com/victor141516/Nestrr/internal/tmdb"
)

const (
	weeklyInterval   = 7 * 24 * time.Hour
	hydrationWorkers = 6
	requestPace      = 60 * time.Millisecond
)

type SignalCounts struct {
	Genres    int `json:"genres"`
	Keywords  int `json:"keywords"`
	Actors    int `json:"actors"`
	Directors int `json:"directors"`
	Companies int `json:"companies"`
}

type WorkProgress struct {
	Total  int `json:"total"`
	Done   int `json:"done"`
	Found  int `json:"found,omitempty"`
	Added  int `json:"added,omitempty"`
	Failed int `json:"failed"`
}

type RunStatus struct {
	ID           int64        `json:"id,omitempty"`
	State        string       `json:"state"`
	Phase        string       `json:"phase"`
	StartedAt    string       `json:"startedAt,omitempty"`
	UpdatedAt    string       `json:"updatedAt,omitempty"`
	FinishedAt   string       `json:"finishedAt,omitempty"`
	UsersScanned int          `json:"usersScanned"`
	Signals      SignalCounts `json:"signals"`
	Discovery    WorkProgress `json:"discovery"`
	Hydration    WorkProgress `json:"hydration"`
	CatalogCount int          `json:"catalogCount"`
	Pending      int          `json:"pending"`
	LastError    string       `json:"lastError,omitempty"`
}

// Service keeps a catalogue of titles similar to those that the users like, and
// recommends from it.
type Service struct {
	Store *store.Store
	TMDB  *tmdb.Client
	Log   *slog.Logger

	mu                sync.RWMutex
	persist           sync.Mutex
	running           bool
	status            RunStatus
	runs              sync.WaitGroup
	ctx               context.Context // of every run
	limiter           *time.Ticker
	lastStatusPersist time.Time
}

// New returns a service whose runs end with the context.
func New(ctx context.Context, database *store.Store, client *tmdb.Client, log *slog.Logger) *Service {
	return &Service{Store: database, TMDB: client, Log: log, ctx: ctx, limiter: time.NewTicker(requestPace)}
}

// Run rebuilds the catalogue whenever it is due, until the context of the
// service ends and the current run has stopped.
func (s *Service) Run() {
	ctx := s.ctx
	defer s.stopped()
	check := time.NewTimer(30 * time.Second)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			check.Reset(12 * time.Hour)
		}
		latest, err := s.Store.LatestRecommendationRun(ctx)
		if errors.Is(err, store.ErrNotFound) || (err == nil && runIsDue(latest)) {
			if _, _, err := s.RunAsync(); err != nil {
				s.Log.Warn("recommendation run could not start", "operation", "recommendations.run", "error", err)
			}
		}
	}
}

// stopped waits for the current run. Whoever is starting one holds the lock, so
// none can begin afterwards.
func (s *Service) stopped() {
	s.mu.Lock()
	s.mu.Unlock() //nolint:staticcheck // only waits for RunAsync
	s.runs.Wait()
}

// runIsDue tells whether the last run is old, or did not get to the end.
func runIsDue(last store.RecommendationRunRecord) bool {
	finished, err := time.Parse(time.RFC3339Nano, last.FinishedAt)
	return last.State != "completed" || err != nil || time.Since(finished) >= weeklyInterval
}

// RunAsync starts a run, unless there is one already.
func (s *Service) RunAsync() (RunStatus, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return s.status, false, nil
	}
	ctx := s.ctx
	if ctx.Err() != nil {
		return RunStatus{}, false, ctx.Err()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	status := RunStatus{State: "running", Phase: "signals", StartedAt: now, UpdatedAt: now}
	payload, _ := json.Marshal(status)
	id, err := s.Store.CreateRecommendationRun(ctx, status.State, payload)
	if err != nil {
		return RunStatus{}, false, err
	}
	status.ID = id
	s.status = status
	s.running = true
	s.runs.Go(func() { s.run(ctx, id) })
	return status, true, nil
}

func (s *Service) Status(ctx context.Context) (RunStatus, error) {
	s.mu.RLock()
	if s.running {
		status := s.status
		s.mu.RUnlock()
		return status, nil
	}
	s.mu.RUnlock()
	record, err := s.Store.LatestRecommendationRun(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return RunStatus{}, err
	}
	status := RunStatus{State: "idle", Phase: "idle"}
	if err == nil {
		if decodeErr := json.Unmarshal(record.Payload, &status); decodeErr != nil {
			return RunStatus{}, decodeErr
		}
	}
	status.CatalogCount, _ = s.Store.CatalogMediaCount(ctx)
	counts, _ := s.Store.RecommendationCandidateCounts(ctx)
	status.Pending = counts["pending"] + counts["processing"] + counts["failed"]
	return status, nil
}

func (s *Service) run(ctx context.Context, id int64) {
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	s.finish(ctx, id, s.build(ctx, id))
}

// build completes what the users like, looks for titles that share something
// with it, and completes those.
func (s *Service) build(ctx context.Context, id int64) error {
	if err := s.Store.ResetRecommendationCandidates(ctx); err != nil {
		return err
	}
	seeds, err := s.Store.RecommendationSeeds(ctx, 0)
	if err != nil {
		return err
	}
	users, seedKeys := distinctSeeds(seeds)
	catalogCount, _ := s.Store.CatalogMediaCount(ctx)
	s.update(ctx, id, func(status *RunStatus) {
		status.UsersScanned = len(users)
		status.CatalogCount = catalogCount
	})
	missing, err := s.Store.MissingCatalogKeys(ctx, seedKeys)
	if err != nil {
		return err
	}
	if _, err = s.Store.AddRecommendationCandidates(ctx, missing); err != nil {
		return err
	}
	s.setPhase(ctx, id, "hydration")
	if err = s.hydratePending(ctx, id); err != nil {
		return err
	}

	seedFeatures, err := s.Store.CatalogFeaturesForKeys(ctx, seedKeys)
	if err != nil {
		return err
	}
	signals := signalsForSeeds(seedFeatures, seeds)
	tasks := discoveryTasks(signals)
	s.update(ctx, id, func(status *RunStatus) {
		status.Phase = "discovery"
		status.Signals = signals.counts()
		status.Discovery = WorkProgress{Total: len(tasks)}
	})
	for _, task := range tasks {
		keys, discoverErr := s.discoverTask(ctx, task)
		if discoverErr != nil {
			s.Log.Warn("recommendation discovery failed", "mediaType", task.MediaType, "signal", task.SignalType, "signalId", task.SignalID, "error", discoverErr)
			s.update(ctx, id, func(status *RunStatus) { status.Discovery.Done++; status.Discovery.Failed++ })
			continue
		}
		added, addErr := s.Store.AddRecommendationCandidates(ctx, keys)
		if addErr != nil {
			return addErr
		}
		s.update(ctx, id, func(status *RunStatus) {
			status.Discovery.Done++
			status.Discovery.Found += len(keys)
			status.Discovery.Added += added
		})
	}
	s.setPhase(ctx, id, "hydration")
	return s.hydratePending(ctx, id)
}

func distinctSeeds(seeds []store.RecommendationSeed) (map[int64]bool, []store.CatalogKey) {
	users := map[int64]bool{}
	seen := map[store.CatalogKey]bool{}
	keys := []store.CatalogKey{}
	for _, seed := range seeds {
		users[seed.UserID] = true
		if !seen[seed.CatalogKey] {
			seen[seed.CatalogKey] = true
			keys = append(keys, seed.CatalogKey)
		}
	}
	return users, keys
}

func (s *Service) setPhase(ctx context.Context, id int64, phase string) {
	s.update(ctx, id, func(status *RunStatus) { status.Phase = phase })
	s.persistCurrentStatus(ctx, id)
}

func (s *Service) update(ctx context.Context, id int64, mutate func(*RunStatus)) {
	s.mu.Lock()
	mutate(&s.status)
	s.status.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	shouldPersist := time.Since(s.lastStatusPersist) >= time.Second
	if shouldPersist {
		s.lastStatusPersist = time.Now()
	}
	s.mu.Unlock()
	if shouldPersist {
		s.persistCurrentStatus(ctx, id)
	}
}

func (s *Service) persistCurrentStatus(ctx context.Context, id int64) {
	s.persist.Lock()
	defer s.persist.Unlock()
	s.mu.RLock()
	status := s.status
	s.mu.RUnlock()
	payload, _ := json.Marshal(status)
	if err := s.Store.UpdateRecommendationRun(ctx, id, status.State, payload, false); err != nil {
		s.Log.Warn("recommendation run status persistence failed", "runId", id, "error", err)
	}
}

// finish records how a run ended, even when it was interrupted.
func (s *Service) finish(ctx context.Context, id int64, runErr error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	catalogCount, _ := s.Store.CatalogMediaCount(ctx)
	counts, _ := s.Store.RecommendationCandidateCounts(ctx)
	s.mu.Lock()
	if runErr != nil {
		s.status.State = "failed"
		s.status.LastError = runErr.Error()
	} else {
		s.status.State = "completed"
		s.status.Phase = "completed"
	}
	s.status.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	s.status.UpdatedAt = s.status.FinishedAt
	s.status.CatalogCount = catalogCount
	s.status.Pending = counts["pending"] + counts["processing"] + counts["failed"]
	status := s.status
	s.mu.Unlock()
	s.persist.Lock()
	defer s.persist.Unlock()
	payload, _ := json.Marshal(status)
	if err := s.Store.UpdateRecommendationRun(ctx, id, status.State, payload, true); err != nil {
		s.Log.Warn("recommendation run final status persistence failed", "runId", id, "error", err)
	}
}
