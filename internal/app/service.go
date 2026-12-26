// Package app manages video, transcript and analysis workflows.
package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"vodex/assets/locale"
	"vodex/internal/config"
	"vodex/internal/media"
	"vodex/internal/provider"
	"vodex/internal/service/chat"
	"vodex/internal/service/library"
	"vodex/internal/service/profile"
	"vodex/internal/store"
	"vodex/internal/store/db"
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

	download      atomic.Pointer[activeDownload]
	checkingTools atomic.Bool
	tools         media.Tools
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
	return s.tools.Inspect(ctx), nil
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

func (s *Service) UpdateDownloader(ctx context.Context) (media.UpdateResult, error) {
	result, err := media.UpdateDownloader(ctx, s.dir)
	if errors.Is(err, media.ErrUpdating) {
		return result, errors.New(locale.Media.UpdaterBusy)
	}
	if err != nil {
		log.Printf("yt-dlp update failed: %v", err)
		return result, errors.New(locale.Media.UpdaterFailed)
	}
	return result, nil
}
