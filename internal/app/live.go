package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/provider"
	"vodex/internal/service/analysis"
	"vodex/internal/service/sound"
)

const liveGrace = 10 * time.Minute

// One independent live lane. An archive backlog should never delay a live start.
// Caller holds s.mu for control, claim and creation.
func (s *Service) canStartLive(except int64) error {
	var busy bool
	if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM jobs WHERE mode='live' AND state IN ('queued','running') AND id!=?)", except).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return errors.New(locale.Live.AlreadyRecording)
	}
	return nil
}

// Control persists even if the process restarts between the request and the
// capture loop. Cancel only the reader; let ASR finish its in-flight audio.
func (s *Service) controlLive(id int64, vid string) (bool, error) {
	if err := s.canStartLive(id); err != nil {
		return false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var state string
	var waiting, finishing bool
	err = tx.QueryRow("SELECT state,wait_since>0,finishing FROM jobs WHERE id=?", id).Scan(&state, &waiting, &finishing)
	if err != nil {
		return false, err
	}
	if state == "done" || state == "cancelled" || (finishing && state != "failed") {
		return false, errors.New(locale.Live.AlreadyFinished)
	}
	if state == "failed" {
		state = "queued"
	}
	if vid != "" {
		if !waiting || finishing {
			return false, errors.New(locale.Live.CannotSwitchURL)
		}
		_, err = tx.Exec("UPDATE jobs SET state=?,vid=?,stage=?,wait_since=? WHERE id=?", state, vid, locale.Live.ConnectingResume, time.Now().UnixMilli(), id)
	} else {
		_, err = tx.Exec("UPDATE jobs SET state=?,stage=?,finishing=1 WHERE id=?", state, locale.Live.Saving, id)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	if s.liveID == id && s.stopCapture != nil {
		s.stopCapture()
	}
	s.notify()
	return true, nil
}

func (s *Service) retryLive(id int64) (bool, error) {
	if err := s.canStartLive(id); err != nil {
		return false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE jobs SET state='queued',stage=? WHERE id=? AND state IN ('failed','cancelled')", locale.Live.ReconnectPending, id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, errors.New(locale.Live.CannotRetry)
	}
	// A user-initiated retry has a new deadline. Do not reuse an expired
	// automatic recovery window or a stop request from an empty capture.
	if _, err = tx.Exec(`UPDATE jobs SET finishing=0,wait_since=CASE WHEN EXISTS
 (SELECT 1 FROM job_progress WHERE job=jobs.id AND revision>0) THEN ? ELSE 0 END WHERE id=?`, time.Now().UnixMilli(), id); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	s.notify()
	return true, nil
}

func (s *Service) takeLive(ctx context.Context) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := &job{Service: s, cfg: s.cfg, ctx: ctx, mode: "live", only: true}
	err := s.db.QueryRowContext(ctx, `UPDATE jobs SET state='running',stage=?
 WHERE id=(SELECT id FROM jobs WHERE state='queued' AND mode='live' ORDER BY id LIMIT 1)
 RETURNING id,vid`, locale.Live.Connecting).Scan(&j.id, &j.vid)
	if err != nil {
		return nil, err
	}
	s.liveID = j.id
	return j, nil
}

func (s *Service) liveWorker(ctx context.Context) {
	for ctx.Err() == nil {
		j, err := s.takeLive(ctx)
		if err != nil {
			if err != sql.ErrNoRows && ctx.Err() == nil {
				log.Print(err)
			}
			select {
			case <-ctx.Done():
				return
			case <-s.liveWake:
			case <-time.After(3 * time.Second):
			}
			continue
		}
		err = j.processLive(j.readStream)
		s.mu.Lock()
		if err != nil && ctx.Err() == nil {
			if _, e := s.db.Exec("UPDATE jobs SET state='failed',stage=? WHERE id=? AND state='running'", err.Error(), j.id); e != nil {
				log.Print(e)
			}
		}
		s.liveID = 0
		s.stopCapture = nil
		s.mu.Unlock()
	}
}

type audioPiece struct {
	pcm   []byte
	first bool
	at    int64 // wall time the first audio arrived, in milliseconds
}

type streamReader func(context.Context, string, func() error, func(audioPiece) error) error

func liveDelay(wait time.Duration) time.Duration {
	if wait <= 0 {
		return 0
	}
	if wait < time.Minute {
		return 3 * time.Second
	}
	return 15 * time.Second
}

func (j *job) liveAttempt(ctx context.Context, read streamReader, send func(audioPiece) error, started bool) (bool, error) {
	// Re-read the source and stop flag each attempt, including after a URL switch.
	j.mu.Lock()
	attempt, cancel := context.WithCancel(ctx)
	j.stopCapture = cancel
	defer cancel()
	var vid string
	var waiting int64
	var done bool
	err := j.db.QueryRowContext(ctx, "SELECT vid,wait_since,finishing FROM jobs WHERE id=?", j.id).Scan(&vid, &waiting, &done)
	j.mu.Unlock()
	if err != nil || done {
		return true, err
	}
	var deadline *time.Timer
	if waiting > 0 {
		left := time.Until(time.UnixMilli(waiting).Add(liveGrace))
		if left <= 0 {
			j.mu.Lock()
			defer j.mu.Unlock()
			if attempt.Err() != nil {
				return false, nil
			}
			return true, j.finishLive()
		}
		deadline = time.AfterFunc(left, cancel)
		defer deadline.Stop()
	}
	connected := false
	ready := func() error {
		j.mu.Lock()
		defer j.mu.Unlock()
		if attempt.Err() != nil {
			return attempt.Err()
		}
		if deadline != nil {
			deadline.Stop()
		}
		if _, e := j.db.ExecContext(attempt, "UPDATE jobs SET wait_since=0 WHERE id=?", j.id); e != nil {
			return e
		}
		connected = true
		return j.Status(locale.Live.Recording, 0)
	}
	err = read(attempt, vid, ready, send)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	if attempt.Err() != nil {
		return false, nil
	}
	if errors.Is(err, provider.ErrArchive) && !started && !connected && waiting == 0 {
		return true, err
	}
	if err != nil && !errors.Is(err, provider.ErrArchive) && !errors.Is(err, provider.ErrDisconnected) {
		return true, err
	}
	if waiting == 0 || connected {
		if _, err = j.db.ExecContext(ctx, "UPDATE jobs SET wait_since=? WHERE id=?", time.Now().UnixMilli(), j.id); err != nil {
			return true, err
		}
		return false, j.Status(locale.Live.Reconnecting, 0)
	}
	delay := min(liveDelay(time.Since(time.UnixMilli(waiting))), time.Until(time.UnixMilli(waiting).Add(liveGrace)))
	select {
	case <-attempt.Done():
	case <-time.After(delay):
	}
	return false, nil
}

func (j *job) finishLive() error {
	_, err := j.db.ExecContext(j.ctx, "UPDATE jobs SET finishing=1 WHERE id=?", j.id)
	return err
}

func (j *job) processLive(read streamReader) error {
	var models domain.Selection
	if err := j.models(&models); err != nil {
		return err
	}
	j.cfg.ASR = models.ASR
	j.cfg.DisableVAD = !models.VAD
	j.detectSounds = models.DetectSounds
	var err error
	j.view, err = j.Timeline(j.ctx, j.id)
	if err != nil {
		return err
	}
	if j.view.Source == "" {
		j.view.Source = locale.Live.Source
	}
	cues, err := j.files.LiveCues(j.id, j.view.LiveChunks)
	if err != nil {
		return err
	}
	if err = j.loadLiveSounds(j.id, j.view.LiveChunks); err != nil {
		return err
	}
	if j.view.LastAudio > 0 {
		if _, err := j.db.ExecContext(j.ctx, "UPDATE jobs SET wait_since=? WHERE id=? AND wait_since=0", j.view.LastAudio, j.id); err != nil {
			return err
		}
	}
	// The reader and recognizer run independently. Backpressure bounds memory.
	capture, stop := context.WithCancel(j.ctx)
	pieces := make(chan audioPiece, 10)
	result := make(chan error, 1)
	exited := make(chan struct{})
	started := j.view.LiveChunks > 0
	go func() {
		defer close(exited)
		defer close(pieces)
		send := func(p audioPiece) error {
			select {
			case pieces <- p:
				started = true
				return nil
			case <-capture.Done():
				return capture.Err()
			}
		}
		for {
			done, e := j.liveAttempt(capture, read, send, started)
			if e != nil || done {
				result <- e
				return
			}
		}
	}()
	defer func() { stop(); <-exited }()
	defer j.liveASR.Store(false)
	for p := range pieces {
		j.liveASR.Store(true)
		var err error
		cues, err = j.transcribePiece(cues, p, models)
		j.liveASR.Store(len(pieces) > 0)
		if err != nil {
			return err
		}
	}
	if err := <-result; err != nil {
		return err
	}
	if len(cues) == 0 && !j.hasSounds() {
		_, err := j.db.ExecContext(j.ctx, `UPDATE jobs SET state='cancelled',stage=?
		 WHERE id=? OR (state='waiting' AND id IN (SELECT job FROM analyses a JOIN transcript_versions v ON a.version=v.id WHERE v.producer=?))`, locale.Live.NoSpeech, j.id, j.id)
		return err
	}
	if err := j.finishLive(); err != nil {
		return err
	}
	if err := j.publish(cues, fmt.Sprintf(locale.Live.ModelSource, j.cfg.ASR)); err != nil {
		return err
	}
	j.releaseAudio()
	return nil
}

func (j *job) transcribePiece(cues []domain.Cue, p audioPiece, models domain.Selection) ([]domain.Cue, error) {
	seconds := float64(len(p.pcm)) / 32000
	rows, events, err := j.recognizer().Recognize(j.ctx, p.pcm, p.pcm, fmt.Sprintf(locale.Live.Chunk, j.view.LiveChunks+1), true)
	if err != nil {
		return nil, fmt.Errorf(locale.Live.TranscriptionFailed, err)
	}
	offset := j.view.Duration
	start := len(cues)
	if p.first && j.view.LastAudio > 0 {
		gap := max(0, float64(p.at-j.view.LastAudio)/1000)
		if gap >= 1 {
			j.view.LiveGaps = append(j.view.LiveGaps, domain.Excerpt{Start: offset, End: offset + gap})
			if len(cues) > 0 {
				cues = append(cues, domain.Cue{Start: offset, End: offset + gap, Text: fmt.Sprintf(locale.Live.Gap, gap)})
			}
			offset += gap
		}
	}
	for _, q := range rows {
		if q.Start >= seconds {
			continue
		}
		q.Start += offset
		q.End = offset + min(seconds, q.End)
		for k := range q.Words {
			q.Words[k].Start += offset
		}
		cues = append(cues, q)
	}
	sort.SliceStable(cues[start:], func(a, b int) bool { return cues[start+a].Start < cues[start+b].Start })
	if j.track != nil {
		sound.Offset(events, offset)
		if err = j.files.SaveLiveSounds(j.id, j.view.LiveChunks, events); err != nil {
			return nil, err
		}
		j.track.Events = sound.Append(j.track.Events, events)
	}
	if err = j.files.SaveLive(j.id, j.view.LiveChunks, cues[start:]); err != nil {
		return nil, err
	}
	j.view.Duration = offset + seconds
	j.view.LastAudio = p.at + int64(seconds*1000)
	j.view.LiveChunks++
	j.view.Total = int(math.Ceil(j.view.Duration / 300))
	j.view.Ready = j.view.Total
	j.view.Lines = len(cues)
	if models.LiveMinutes > 0 && (len(cues) > 0 || j.hasSounds()) {
		j.view.LiveThrough = analysis.LiveBoundary(j.view, models.LiveMinutes, models.After, cues)
	}
	err = j.SaveProgress()
	if err == nil && j.view.LiveThrough > 0 {
		j.Service.notify()
	}
	return cues, err
}
