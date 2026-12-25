// Package app manages video, transcript and analysis workflows.
package app

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/config"
	"yt-marker/internal/media"
	"yt-marker/internal/provider"
	"yt-marker/internal/service/chat"
	"yt-marker/internal/service/library"
	"yt-marker/internal/service/profile"
	"yt-marker/internal/store"
	"yt-marker/internal/store/db"
)

// Service coordinates the local queue, storage and background workers.
type Service struct {
	*profile.Manager
	*chat.Editor
	*library.Catalog

	backend  provider.ModelProvider
	videos   provider.VideoSource
	queries  *db.Queries
	files    store.Files
	assetsMu sync.RWMutex

	checkingTools atomic.Bool
	retryDelays   []time.Duration
	db            *sql.DB
	dir           string
	mu            sync.Mutex
	cfg           config.Settings
	lanes         [laneCount]workerLane
	judgeSlot     chan struct{}
	liveWake      chan struct{}
	liveASR       atomic.Bool
	liveID        int64
	stopCapture   context.CancelFunc
}

func (s *Service) notify() {
	select {
	case s.liveWake <- struct{}{}:
	default:
	}
	for i := range s.lanes {
		select {
		case s.lanes[i].wake <- struct{}{}:
		default:
		}
	}
}

func (s *Service) CheckTools(ctx context.Context) ([]media.Status, error) {
	if !s.checkingTools.CompareAndSwap(false, true) {
		return nil, errors.New(locale.Job.HealthCheckBusy)
	}
	defer s.checkingTools.Store(false)
	return media.Inspect(ctx), nil
}

// RunWorkers blocks until cancellation and waits for all lanes to stop.
func (s *Service) RunWorkers(ctx context.Context) {
	var workers sync.WaitGroup
	for i := range s.lanes {
		workers.Go(func() { s.worker(ctx, i) })
	}
	workers.Go(func() { s.liveWorker(ctx) })
	workers.Wait()
}

func (s *Service) Close() error { return s.db.Close() }

func (s *Service) Models(ctx context.Context) ([]provider.Model, error) {
	return s.backend.Models(ctx)
}
