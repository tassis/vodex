package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"time"

	"vodex/assets/locale"
	"vodex/internal/config"
	"vodex/internal/domain"
	"vodex/internal/service/analysis"
	"vodex/internal/service/captions"
	"vodex/internal/service/sound"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

type job struct {
	decoder      string
	detectSounds bool
	track        *domain.AudioTrack

	*Service
	ctx             context.Context
	id              int64
	vid, mode       string
	only, keepAudio bool
	cfg             config.Settings
	view            domain.Timeline
}

const (
	sourceLane = iota
	analysisLane
	liveAnalysisLane
	laneCount
)

type workerLane struct {
	wake   chan struct{}
	active int64
	cancel context.CancelFunc
}

// Claim and register a job under the control lock. Only the capture worker
// handles mode=live. Each other lane may cancel its own current job.
func (s *Service) claim(ctx context.Context, l *workerLane, kind int) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := &job{Service: s, cfg: s.cfg}
	row, err := s.queries.ClaimJob(ctx, db.ClaimJobParams{Stage: locale.Job.LoadingProgress, Lane: kind})
	j.id, j.vid, j.mode = row.ID, row.Vid, row.Mode
	if err != nil {
		return nil, err
	}
	j.ctx, l.cancel = context.WithCancel(ctx)
	l.active = j.id
	return j, nil
}

func (s *Service) worker(ctx context.Context, kind int) {
	l := &s.lanes[kind]
	for ctx.Err() == nil {
		j, err := s.claim(ctx, l, kind)
		if err != nil {
			if err != sql.ErrNoRows {
				log.Print(err)
			}
			select {
			case <-l.wake:
			case <-time.After(3 * time.Second):
			case <-ctx.Done():
				return
			}
			continue
		}
		err = j.process()
		s.mu.Lock()
		if err != nil && j.ctx.Err() == nil {
			if _, e := s.db.Exec("UPDATE jobs SET state='failed',stage=? WHERE id=? AND state='running'", err.Error(), j.id); e != nil {
				log.Print(e)
			}
		}
		l.cancel()
		l.active = 0
		l.cancel = nil
		s.mu.Unlock()
	}
}

func (j *job) Status(stage string, progress int) error {
	_, err := j.db.ExecContext(j.ctx, "UPDATE jobs SET stage=?,progress=? WHERE id=? AND state='running'", stage, progress, j.id)
	return err
}

func (j *job) models(out *domain.Selection) error {
	raw, err := j.queries.JobModels(j.ctx, j.id)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

func (j *job) process() error {
	models := domain.Selection{AI: j.cfg.AI, ASR: j.cfg.ASR, LLM: j.cfg.LLM, VAD: !j.cfg.DisableVAD}
	if e := j.models(&models); e != nil {
		return e
	}
	j.only = models.Only
	j.keepAudio = models.KeepAudio
	j.cfg.AI = models.AI
	j.cfg.ASR = models.ASR
	j.cfg.DisableVAD = !models.VAD
	j.detectSounds = models.DetectSounds
	j.cfg.LLM = models.LLM
	models.Defaults()
	if j.mode == "rejudge" && models.LiveMinutes > 0 {
		return j.analyzeLive(models)
	}
	cues, source, e := j.loadTranscript()
	if e != nil {
		return e
	}
	if len(cues) == 0 && !j.hasSounds() {
		return errors.New(locale.Job.MissingTranscript)
	}
	if j.only {
		return nil
	}
	// Keep the original transcript and timeline, including flagged passages.
	if models.Profile != nil || j.view.Total == 0 {
		if e = j.subtitlesView(cues, source); e != nil {
			return e
		}
	}
	if models.Engine >= 5 {
		cues = captions.AnalysisCues(cues)
	}
	if models.Profile != nil {
		return j.runProfile(cues, models, 0)
	}
	stage, err := j.analysisRun(models).Keywords(j.ctx, cues, source, j.cfg.Terms)
	if err != nil {
		return err
	}
	return j.complete(stage, j.view.Markers)
}

func (j *job) analysisRun(models domain.Selection) *analysis.Run {
	return &analysis.Run{
		Progress: j, Backend: j.backend, Selection: models,
		Endpoint: j.cfg.Base, Dir: j.files.JobDir(j.id), View: &j.view,
	}
}

func (j *job) runProfile(c []domain.Cue, models domain.Selection, through float64) error {
	if j.hasSounds() {
		c = sound.Annotate(c, j.track.Events)
	}
	old, err := j.Timeline(j.ctx, j.id)
	if err != nil {
		return err
	}
	if err = j.analysisRun(models).Profile(j.ctx, c, through, old); err != nil {
		return err
	}
	if through > 0 {
		return j.waitForLive()
	}
	return j.complete(models.Profile.Name+" · "+models.LLM, j.view.Markers)
}

func (j *job) complete(source string, out []domain.Marker) error {
	tx, err := j.db.BeginTx(j.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	n, err := j.queries.WithTx(tx).FinishJob(j.ctx, db.FinishJobParams{ID: j.id, Stage: source})
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New(locale.Job.Stopped)
	}
	j.view.Markers = out
	if err = store.WriteView(j.ctx, tx, j.id, j.view); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	j.cleanWork()
	return nil
}
