package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

func (s *Service) RejudgeJob(ctx context.Context, jobID int64, models *domain.Selection) (int64, error) {
	var id int64
	if err := s.db.QueryRowContext(ctx, "SELECT asset FROM job_sources WHERE job=?", jobID).Scan(&id); err != nil {
		return 0, errors.New(locale.Job.IncompleteTranscript)
	}
	return s.RejudgeAsset(ctx, id, models)
}

func (s *Service) RejudgeAsset(ctx context.Context, id int64, models *domain.Selection) (int64, error) {
	var vid, title string
	if s.db.QueryRowContext(ctx, "SELECT title,vid FROM transcripts WHERE id=?", id).Scan(&title, &vid) != nil {
		return 0, errors.New(locale.Job.IncompleteTranscript)
	}
	if models != nil && models.Only {
		return 0, errors.New(locale.Job.SelectAnalysis)
	}
	return s.create(ctx, vid, title, "rejudge", "", models, id)
}

// Publish the file first. Jobs can only see a complete asset after commit.
func (j *job) publish(cues []domain.Cue, source string) error {
	if len(cues) == 0 && !j.hasSounds() {
		return errors.New(locale.Job.EmptyTranscript)
	}
	if j.view.Total == 0 {
		if err := j.subtitlesView(cues, source); err != nil {
			return err
		}
	}
	if j.only {
		j.view.Markers = []domain.Marker{}
	}
	identity := []any{j.vid, cues}
	if j.track != nil {
		identity = append(identity, j.track)
	}
	fingerprint := store.Signature(identity)
	j.assetsMu.Lock()
	defer j.assetsMu.Unlock()
	if j.track != nil {
		if err := j.files.PublishSounds(fingerprint, j.track); err != nil {
			return err
		}
	}
	if err := j.files.Publish(fingerprint, cues); err != nil {
		return err
	}
	tx, err := j.db.BeginTx(j.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := j.queries.WithTx(tx)
	assetID, err := q.SaveTranscript(j.ctx, db.SaveTranscriptParams{Fingerprint: fingerprint, Source: source, Lines: int64(len(cues)), Duration: j.view.Duration, JobID: j.id})
	if err != nil {
		return err
	}
	if err = j.publishVersion(q, assetID, source); err != nil {
		return err
	}
	if err = store.WriteView(j.ctx, tx, j.id, j.view); err != nil {
		return err
	}
	if j.only || j.mode == "live" {
		label := fmt.Sprintf(locale.Job.TranscriptSaved, source)
		if j.mode == "live" {
			label = locale.Job.LiveTranscriptSaved
		}
		n, err := q.FinishTranscription(j.ctx, db.FinishTranscriptionParams{Stage: label, ID: j.id})
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New(locale.Job.TranscriptionStopped)
		}
	} else if err = q.QueueCleanup(j.ctx, j.id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}

	j.notify()
	return nil
}

func (j *job) loadTranscript() ([]domain.Cue, string, error) {
	row, err := j.queries.LoadTranscript(j.ctx, sql.NullInt64{Int64: j.id, Valid: true})
	if err == sql.ErrNoRows && j.mode != "rejudge" {
		cues, label, e := j.transcript()
		if e != nil {
			return nil, "", e
		}
		if e = j.publish(cues, label); e != nil {
			return nil, "", e
		}
		j.releaseAudio()
		return cues, j.view.Source, nil
	}
	if err != nil {
		return nil, "", err
	}
	cues, err := j.files.Read(row.Fingerprint)
	if err != nil {
		return nil, "", err
	}
	j.track, err = j.files.Sounds(row.Fingerprint)
	if err != nil {
		return nil, "", err
	}
	j.view.Duration = row.Duration
	source := row.Source
	if j.mode == "rejudge" {
		source = locale.Job.ReusingTranscript
	} else {
		p, err := j.queries.Progress(j.ctx, j.id)
		if err != nil {
			return nil, "", err
		}
		j.view.AudioSeconds, j.view.WorkSeconds = p.AudioSeconds, p.WorkSeconds
		if p.Source != "" {
			source = p.Source
		}
	}
	return cues, source, nil
}
