package app

import (
	"errors"
	"math"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/store"
)

func (j *job) subtitlesView(cues []domain.Cue, source string) error {
	end := j.view.Duration
	for _, q := range cues {
		end = max(end, q.End)
	}
	if end > 86400*30 {
		return errors.New(locale.Job.CaptionOutOfRange)
	}
	total := int(math.Ceil(end / 300))
	j.view = domain.Timeline{Source: source, Duration: end, AI: j.cfg.AI, Total: total, Ready: total, Lines: len(cues), AudioSeconds: j.view.AudioSeconds, WorkSeconds: j.view.WorkSeconds}
	return nil
}

func (j *job) SaveProgress() error {
	tx, err := j.db.BeginTx(j.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = store.WriteView(j.ctx, tx, j.id, j.view); err != nil {
		return err
	}
	return tx.Commit()
}
