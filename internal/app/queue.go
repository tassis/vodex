package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/service/analysis"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

const currentEngine = 6

func (s *Service) create(ctx context.Context, vid, title, mode, sub string, models *domain.Selection, assetID int64) (int64, error) {
	if models == nil {
		c := s.cfg
		models = &domain.Selection{ASR: c.ASR, LLM: c.LLM, AI: c.AI}
	}
	models.EditedFrom, models.ChatModel = 0, ""
	models.LLM = strings.TrimSpace(models.LLM)
	models.ASR = strings.TrimSpace(models.ASR)
	if mode != "retranscribe" {
		models.Recording = 0
	}
	if (mode != "audio" && mode != "auto") || sub != "" {
		models.KeepAudio = false
	}
	if mode != "live" {
		models.LiveMinutes = 0
	}
	if mode == "live" {
		if vid == "" || sub != "" {
			return 0, errors.New(locale.Live.URLRequired)
		}
		if models.LiveMinutes == 0 {
			models.Only = true
		} else {
			if models.LiveMinutes != 10 && models.LiveMinutes != 15 && models.LiveMinutes != 20 {
				return 0, errors.New(locale.Live.InvalidWindow)
			}
			if models.Only || !models.AI || models.Profile == nil {
				return 0, errors.New(locale.Live.MissingProfile)
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if e := s.canStartLive(0); e != nil {
			return 0, e
		}
	}
	if mode == "subs" || mode == "rejudge" || sub != "" {
		models.ASR = ""
	}
	if models.Only {
		models.AI = false
	}
	if !models.AI {
		models.Discover = false
		models.LLM = ""
	}
	if models.AI && models.LLM == "" {
		return 0, errors.New(locale.Job.SelectAnalysisModel)
	}
	if (mode == "audio" || mode == "live" || mode == "retranscribe") && sub == "" && models.ASR == "" {
		return 0, errors.New(locale.Job.SelectSpeechModel)
	}
	if len(models.ASR) > 512 || len(models.LLM) > 512 {
		return 0, errors.New(locale.Job.ModelNameTooLong)
	}
	if !models.AI {
		models.Profile = nil
	}
	models.DetectSounds = models.ASR != "" && !s.cfg.DisableAudioEvents
	models.VAD = models.ASR != "" && !s.cfg.DisableVAD
	models.Engine = currentEngine
	if models.Profile != nil {
		p := models.Profile
		p.ETag = ""
		if e := p.Validate(); e != nil {
			return 0, e
		}
		models.Before, models.After, models.Discover = p.Before, p.After, p.Chapters || p.Highlights
		models.Workflow = true
	}
	models.Defaults()
	split := mode != "rejudge" && !models.Only && models.Workflow
	producer := *models
	token := models.Request
	if len(token) > 100 {
		return 0, errors.New(locale.Job.TokenTooLong)
	}
	producer.Request = ""
	if split {
		producer = domain.Selection{DetectSounds: models.DetectSounds, VAD: models.VAD, Workflow: true, Only: true, ASR: models.ASR, KeepAudio: models.KeepAudio, Recording: models.Recording}
	}
	if models.LiveMinutes > 0 {
		producer.LiveMinutes = models.LiveMinutes
		producer.After = analysis.LiveBuffer(models.Profile)
	}
	opts, e := json.Marshal(producer)
	if e != nil {
		return 0, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	q := s.queries.WithTx(tx)
	request := sql.NullString{String: token, Valid: token != ""}
	if request.Valid {
		prev, err := q.PreviousRequest(ctx, request)
		if err == nil {
			return prev, nil
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	id, e := q.CreateJob(ctx, db.CreateJobParams{Stage: locale.Job.Pending, Vid: vid, Title: title, Mode: mode, Models: string(opts), RequestToken: request})
	if e != nil {
		return 0, e
	}
	if mode == "rejudge" {
		version := models.Version
		if version == 0 {
			if version, e = q.VersionForAsset(ctx, sql.NullInt64{Int64: assetID, Valid: true}); e != nil {
				return 0, errors.New(locale.Job.MissingSource)
			}
		}
		if e = store.AttachAnalysis(ctx, q, id, version); e != nil {
			return 0, e
		}
	} else {
		version, err := newVersion(ctx, q, id, vid, title, mode)
		if err != nil {
			return 0, err
		}
		if split {
			a := *models
			a.ASR = ""
			a.VAD = false
			a.Request = ""
			a.Recording = 0
			a.KeepAudio = false
			data, _ := json.Marshal(a)

			childVID := vid
			if mode == "live" {
				// Live timestamps are relative to capture and may span multiple URLs.
				childVID = ""
			}
			child, e := q.CreateJob(ctx, db.CreateJobParams{Stage: locale.Job.Pending, Vid: childVID, Title: title, Mode: "rejudge", Models: string(data)})
			if e != nil {
				return 0, e
			}
			if e = store.AttachAnalysis(ctx, q, child, version); e != nil {
				return 0, e
			}
			if e = q.LinkTask(ctx, db.LinkTaskParams{Producer: id, Analysis: sql.NullInt64{Int64: child, Valid: true}}); e != nil {
				return 0, e
			}
		} else if !models.Only {
			if e = q.CreateAnalysis(ctx, db.CreateAnalysisParams{Job: id, Version: version}); e != nil {
				return 0, e
			}
		}
	}
	var linked string
	// Pin at enqueue time, so releasing the library link cannot break an
	// explicitly queued ASR job that has not started yet.
	reuse := models.Recording
	if mode == "audio" && sub == "" && models.Workflow {
		e = tx.QueryRow("SELECT id FROM recordings WHERE vid=? ORDER BY seq DESC LIMIT 1", vid).Scan(&reuse)
		if e != nil && e != sql.ErrNoRows {
			return 0, e
		}
	}
	if mode == "retranscribe" || reuse > 0 {
		// Pin a separate directory entry before the worker can take this job.
		if _, e = tx.Exec("UPDATE jobs SET audio_duration=(SELECT duration FROM recordings WHERE id=?) WHERE id=?", reuse, id); e != nil {
			return 0, e
		}
		dir := s.files.JobDir(id)
		if e = os.Mkdir(dir, 0700); e != nil {
			return 0, e
		}
		linked = filepath.Join(dir, "audio")
		if e = os.Link(s.audioPath(reuse), linked); e != nil {
			os.Remove(dir)
			return 0, errors.New(locale.Job.ReadRecording)
		}
	}
	if sub != "" {
		if e = store.Save(s.files.JobDir(id), "input", sub); e != nil {
			return 0, e
		}
	}
	if e = tx.Commit(); e != nil {
		if sub != "" {
			os.RemoveAll(s.files.JobDir(id))
		}
		if linked != "" {
			os.Remove(linked)
			os.Remove(s.files.JobDir(id))
		}
		return 0, e
	}
	s.notify()
	return id, nil
}
