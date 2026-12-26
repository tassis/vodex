package app

import (
	"time"

	"vodex/internal/config"
	"vodex/internal/media"
	"vodex/internal/provider"
	"vodex/internal/service/chat"
	"vodex/internal/service/library"
	"vodex/internal/service/profile"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

func Open(dir string, cfg config.Settings, backend provider.ModelProvider, videos provider.VideoSource) (*Service, error) {
	s := &Service{
		tools:       media.NewTools(dir, cfg),
		backend:     backend,
		videos:      videos,
		retryDelays: []time.Duration{3 * time.Second, 10 * time.Second, 30 * time.Second},
		dir:         dir,
		cfg:         cfg,
		judgeSlot:   make(chan struct{}, 1),
		liveWake:    make(chan struct{}, 1),
	}
	for i := range s.lanes {
		s.lanes[i].wake = make(chan struct{}, 1)
	}
	var err error
	s.db, err = store.Open(dir)
	if err != nil {
		return nil, err
	}
	s.queries = db.New(s.db)
	s.files = store.Files(dir)
	s.Manager = profile.New(s.db)
	s.Catalog = library.New(s.db, s.files, &s.assetsMu)
	s.Editor = chat.New(s.db, s.files, s.backend, s.retryDelays)
	if err := s.initialize(); err != nil {
		s.db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Service) initialize() error {
	if err := s.Manager.Seed(); err != nil {
		return err
	}
	if err := s.pruneAudio(); err != nil {
		return err
	}
	return s.recoverAudio()
}
