package app

import (
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/service/captions"
	"vodex/internal/store/db"
)

func (j *job) liveInput() ([]domain.Cue, float64, error) {
	j.assetsMu.RLock()
	defer j.assetsMu.RUnlock()
	src, err := j.queries.LiveInput(j.ctx, j.id)
	if err != nil {
		return nil, 0, err
	}
	if src.Published {
		c, _, err := j.loadTranscript()
		return c, 0, err
	}
	if src.Through == 0 {
		return nil, 0, nil
	}
	j.view.Duration = src.Duration
	if err = j.loadLiveSounds(src.Producer, int(src.Chunks)); err != nil {
		return nil, 0, err
	}
	c, err := j.files.LiveCues(src.Producer, int(src.Chunks))
	return c, src.Through, err
}

func (j *job) analyzeLive(models domain.Selection) error {
	c, through, err := j.liveInput()
	if err != nil {
		return err
	}
	if len(c) == 0 && !j.hasSounds() {
		return j.waitForLive()
	}
	if err = j.subtitlesView(c, locale.Live.TimeOrigin); err != nil {
		return err
	}
	return j.runProfile(captions.AnalysisCues(c), models, through)
}

// Publication can race the last inference. Whichever transaction finishes
// second must leave a published analysis runnable, never stranded in waiting.
func (j *job) waitForLive() error {
	return j.queries.WaitForLive(j.ctx, db.WaitForLiveParams{Stage: locale.Live.WaitingForTranscript, ID: j.id})
}

func (j *job) waitForASR() error {
	for j.liveASR.Load() {
		select {
		case <-j.ctx.Done():
			return j.ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return j.ctx.Err()
}
