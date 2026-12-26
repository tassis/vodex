// Package library reads transcripts and analysis results and manages version deletion.
package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/service/captions"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

type Catalog struct {
	db       *sql.DB
	queries  *db.Queries
	files    store.Files
	assetsMu *sync.RWMutex
}

func New(conn *sql.DB, files store.Files, mu *sync.RWMutex) *Catalog {
	return &Catalog{db: conn, queries: db.New(conn), files: files, assetsMu: mu}
}

func (s *Catalog) Transcript(ctx context.Context, id int64) ([]domain.Cue, error) {
	s.assetsMu.RLock()
	defer s.assetsMu.RUnlock()
	var fingerprint string
	if err := s.db.QueryRowContext(ctx, "SELECT fingerprint FROM transcripts WHERE id=?", id).Scan(&fingerprint); err != nil {
		return nil, err
	}
	return s.files.Read(fingerprint)
}

func (s *Catalog) AudioEvents(ctx context.Context, id int64) (*domain.AudioTrack, error) {
	s.assetsMu.RLock()
	defer s.assetsMu.RUnlock()
	var fingerprint string
	if err := s.db.QueryRowContext(ctx, "SELECT fingerprint FROM transcripts WHERE id=?", id).Scan(&fingerprint); err != nil {
		return nil, err
	}
	return s.files.Sounds(fingerprint)
}

func (s *Catalog) TranscriptLines(ctx context.Context, id int64) ([]domain.TranscriptLine, error) {
	cues, err := s.Transcript(ctx, id)
	if err != nil {
		return nil, err
	}
	flags := captions.SuspectLines(cues)
	lines := make([]domain.TranscriptLine, len(cues))
	for i, q := range cues {
		lines[i] = domain.TranscriptLine{Start: q.Start, Text: q.Text, Suspect: flags[i]}
	}
	return lines, nil
}

func (s *Catalog) Transcripts(ctx context.Context) ([]domain.Asset, error) {
	rows, e := s.db.QueryContext(ctx, "SELECT id,vid,title,source,lines,duration FROM transcripts ORDER BY id DESC")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	list := []domain.Asset{}
	for rows.Next() {
		var v domain.Asset
		if e = rows.Scan(&v.ID, &v.Vid, &v.Title, &v.Source, &v.Lines, &v.Duration); e != nil {
			return nil, e
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (s *Catalog) DeleteTranscript(ctx context.Context, id int64) (bool, error) {
	return s.dropTranscript(ctx, id, false)
}

func (s *Catalog) DeleteVersion(ctx context.Context, id int64) (bool, error) {
	return s.dropTranscript(ctx, id, true)
}

// Only the last reference releases the shared compressed file. SQL decides
// ownership before unlinking it, serialized against publication.
func (s *Catalog) dropTranscript(ctx context.Context, id int64, version bool) (bool, error) {
	s.assetsMu.Lock()
	defer s.assetsMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	q := s.queries.WithTx(tx)
	if version {
		asset, err := q.UnlinkVersion(ctx, id)
		if err == sql.ErrNoRows {
			return false, errors.New(locale.Job.RemoveLinkedJobs)
		}
		if err != nil {
			return false, err
		}
		id = asset.Int64
	}
	fingerprint, err := q.DeleteUnusedTranscript(ctx, db.DeleteUnusedTranscriptParams{ID: id, KeepVersions: version})
	if err == sql.ErrNoRows {
		if !version {
			return false, errors.New(locale.Job.RemoveDependentJobs)
		}
		return true, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, s.files.Delete(fingerprint)
}

func (s *Catalog) Videos(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListVideos(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, v := range rows {
		out = append(out, map[string]any{"id": v.ID, "title": v.Title, "kind": v.Kind, "vid": v.Vid, "versions": json.RawMessage(v.Versions)})
	}
	return out, nil
}
