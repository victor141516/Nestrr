package recommendations

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/victor141516/Nestrr/internal/catalog"
	"github.com/victor141516/Nestrr/internal/store"
)

func (s *Service) hydratePending(ctx context.Context, runID int64) error {
	keys, err := s.Store.PendingRecommendationCandidates(ctx, 0)
	if err != nil {
		return err
	}
	s.update(ctx, runID, func(status *RunStatus) {
		status.Hydration.Total += len(keys)
		status.Pending += len(keys)
	})
	jobs := make(chan store.CatalogKey)
	var workers sync.WaitGroup
	for range hydrationWorkers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for key := range jobs {
				if startErr := s.Store.StartRecommendationCandidate(ctx, key); startErr != nil {
					s.recordHydration(ctx, runID, true)
					continue
				}
				if hydrateErr := s.hydrate(ctx, key); hydrateErr != nil {
					_ = s.Store.FailRecommendationCandidate(ctx, key, hydrateErr.Error())
					s.Log.Warn("recommendation candidate hydration failed", "mediaType", key.MediaType, "tmdbId", key.TMDBID, "error", hydrateErr)
					s.recordHydration(ctx, runID, true)
					continue
				}
				s.recordHydration(ctx, runID, false)
			}
		}()
	}
	for _, key := range keys {
		select {
		case <-ctx.Done():
			close(jobs)
			workers.Wait()
			return ctx.Err()
		case jobs <- key:
		}
	}
	close(jobs)
	workers.Wait()
	return ctx.Err()
}

func (s *Service) recordHydration(ctx context.Context, runID int64, failed bool) {
	refreshCatalog := false
	s.update(ctx, runID, func(status *RunStatus) {
		status.Hydration.Done++
		if failed {
			status.Hydration.Failed++
		}
		if status.Pending > 0 {
			status.Pending--
		}
		refreshCatalog = status.Hydration.Done%25 == 0
	})
	if !refreshCatalog {
		return
	}
	count, err := s.Store.CatalogMediaCount(ctx)
	if err != nil {
		return
	}
	s.update(ctx, runID, func(status *RunStatus) { status.CatalogCount = count })
}

// hydrate stores the complete document of a title. Listings are never enough.
func (s *Service) hydrate(ctx context.Context, key store.CatalogKey) error {
	payload, err := s.tmdbGet(ctx, fmt.Sprintf("/%s/%d", key.MediaType, key.TMDBID), url.Values{"language": {"en-US"}, "append_to_response": {catalog.CompleteResources(key.MediaType)}})
	if err != nil {
		return err
	}
	complete, err := catalog.ParseComplete(key.MediaType, key.TMDBID, payload)
	if err != nil {
		return err
	}
	return s.Store.PutCompleteMedia(ctx, complete)
}

// tmdbGet asks at a pace that TMDB accepts, and insists when it is busy. The
// answers are stored by whoever asks, or are of no further use.
func (s *Service) tmdbGet(ctx context.Context, path string, query url.Values) ([]byte, error) {
	s.mu.RLock()
	limiter := s.limiter
	s.mu.RUnlock()
	if limiter != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-limiter.C:
		}
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		response, err := s.TMDB.GetUncached(ctx, path, query)
		if err == nil {
			return response.Body, nil
		}
		last = err
		if response.Status != 429 && response.Status < 500 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	return nil, last
}
