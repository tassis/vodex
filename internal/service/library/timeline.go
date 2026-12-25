package library

import (
	"context"
	"database/sql"
	"errors"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/store"
)

func (s *Catalog) Timeline(ctx context.Context, id int64) (domain.Timeline, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return domain.Timeline{}, err
	}
	defer tx.Rollback()
	return store.ReadView(ctx, s.queries.WithTx(tx), id)
}

// Read a consistent snapshot. Keyword candidates are previews, not verified events.
func (s *Catalog) Results(ctx context.Context, id int64) ([]domain.Marker, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var visible bool
	err = tx.QueryRow("SELECT j.state='done' OR p.sections!='null' FROM jobs j JOIN job_progress p ON p.job=j.id WHERE j.id=?", id).Scan(&visible)
	if err != nil {
		return nil, err
	}
	if !visible {
		return []domain.Marker{}, nil
	}
	return store.ReadEvents(ctx, s.queries.WithTx(tx), id)
}

// The page is a projection of a transcript, never a second stored copy.
// Until publication use only chunks covered by the producer's committed progress.
func (s *Catalog) Page(ctx context.Context, id int64, index int) ([]domain.Cue, error) {
	s.assetsMu.RLock()
	defer s.assetsMu.RUnlock()
	page, err := s.queries.TranscriptPage(ctx, id)
	if err != nil {
		return nil, err
	}
	if index < 0 || int64(index) >= page.Ready {
		return nil, errors.New(locale.Job.SegmentNotReady)
	}
	if page.Fingerprint != "" {
		return s.files.Read(page.Fingerprint)
	}
	if page.Chunks > 0 {
		return s.files.LiveCues(page.Producer, int(page.Chunks))
	}
	var part store.SpeechChunk
	ok, err := store.Load(s.files.JobDir(page.Producer), store.ChunkName(index), &part)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New(locale.Job.SegmentNotReady)
	}
	return part.Cues, nil
}

func (s *Catalog) Segment(ctx context.Context, id int64, i int) ([]domain.Phrase, error) {
	cues, err := s.Page(ctx, id, i)
	if err != nil {
		return nil, err
	}
	start := float64(i * 300)
	lines := make([]domain.Phrase, 0)
	var selected []domain.Cue
	for _, q := range cues {
		if q.Start >= start && q.Start < start+300 {
			selected = append(selected, q)
		}
	}
	flags := captions.SuspectLines(selected)
	for n, q := range selected {
		lines = append(lines, domain.Phrase{At: q.Start, End: q.End, Text: q.Text, Suspect: flags[n]})
	}
	return lines, nil
}
