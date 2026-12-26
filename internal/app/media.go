package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/service/analysis"
	"vodex/internal/service/captions"
	"vodex/internal/service/sound"
	"vodex/internal/store"
)

func (j *job) ffmpeg() (string, error) {
	if j.decoder != "" {
		return j.decoder, nil
	}
	path, err := j.tools.Executable("ffmpeg")
	j.decoder = path
	return path, err
}

func (j *job) transcript() ([]domain.Cue, string, error) {
	var input string
	if ok, err := store.Load(j.files.JobDir(j.id), "input", &input); err != nil {
		return nil, "", err
	} else if ok {
		return captions.Parse(input), locale.Job.ImportedCaptions, nil
	}
	folder := j.files.JobDir(j.id)
	if e := os.MkdirAll(folder, 0700); e != nil {
		return nil, "", e
	}
	duration, e := j.queries.JobDuration(j.ctx, j.id)
	if e != nil {
		return nil, "", e
	}
	audio := filepath.Join(folder, "audio")
	if _, e = os.Stat(audio); duration > 0 && e == nil {
		return j.chunks(audio, duration)
	}
	if j.mode == "audio" {
		if d, e := j.cachedAudio(audio); e != nil {
			return nil, "", e
		} else if d > 0 {
			return j.chunks(audio, d)
		}
	}
	if j.mode == "retranscribe" {
		return nil, "", errors.New(locale.Job.MissingAudio)
	}
	if e = j.Status(locale.Job.FetchingMetadata, 4); e != nil {
		return nil, "", e
	}
	meta, e := j.videos.Inspect(j.ctx, j.vid)
	if e != nil {
		return nil, "", e
	}
	if meta.Live {
		return nil, "", errors.New(locale.Job.StillLive)
	}
	if meta.Title != "" {
		if _, e = j.db.ExecContext(j.ctx, "UPDATE jobs SET title=? WHERE id=?", meta.Title, j.id); e != nil {
			return nil, "", e
		}
	}
	if j.mode != "audio" {
		if e = j.Status(locale.Job.FindingCaptions, 10); e != nil {
			return nil, "", e
		}
		cues, label, err := captions.Fetch(j.ctx, j.videos, meta, folder)
		if err != nil || len(cues) > 0 {
			return cues, label, err
		}
		if j.mode == "subs" {
			return nil, "", errors.New(locale.Job.NoCaptions)
		}
	}
	if j.cfg.Base == "" || j.cfg.ASR == "" {
		return nil, "", errors.New(locale.Job.SpeechUnavailable)
	}
	if j.mode == "auto" {
		if d, e := j.cachedAudio(audio); e != nil {
			return nil, "", e
		} else if d > 0 {
			return j.chunks(audio, d)
		}
	}
	if meta.Duration <= 0 {
		return nil, "", errors.New(locale.Job.UnknownDuration)
	}
	if _, e = j.ffmpeg(); e != nil {
		return nil, "", e
	}
	if e = j.Status(locale.Job.DownloadingAudio, 15); e != nil {
		return nil, "", e
	}
	if e = j.setDuration(meta.Duration); e != nil {
		return nil, "", e
	}
	if e = j.downloadAudio(audio); e != nil {
		return nil, "", e
	}
	return j.chunks(audio, meta.Duration)
}

// Only the source lane downloads archives. Keep its transient counters out
// of SQLite and discard them before transcription, cancellation or retry.
type activeDownload struct {
	id       int64
	changed  time.Time
	progress domain.DownloadProgress
}

func (j *job) downloadAudio(path string) error {
	current := &activeDownload{id: j.id, changed: time.Now()}
	j.download.Store(current)
	defer j.download.Store(nil)
	return j.videos.DownloadAudio(j.ctx, j.vid, path, func(p domain.DownloadProgress) {
		changed := current.changed
		if p.Bytes != current.progress.Bytes {
			changed = time.Now()
		}
		current = &activeDownload{id: j.id, changed: changed, progress: p}
		j.download.Store(current)
	})
}

func (s *Service) downloadProgress(id int64, state string) *domain.DownloadProgress {
	d := s.download.Load()
	if d == nil || d.id != id || state != "running" {
		return nil
	}
	p := d.progress
	p.IdleSeconds = int64(time.Since(d.changed) / time.Second)
	return &p
}

func (j *job) chunks(audio string, duration float64) ([]domain.Cue, string, error) {
	if e := j.pinQueued(audio, duration); e != nil {
		return nil, "", e
	}
	var out []domain.Cue
	total := int(math.Ceil(duration / 300))
	recognizer := j.recognizer()
	if j.detectSounds {
		j.track = &domain.AudioTrack{Model: sound.Model, Events: []domain.AudioEvent{}}
	}
	identity := recognizer.CacheKey(j.cfg.Base, duration)
	j.view = domain.Timeline{Source: fmt.Sprintf(locale.Job.SpeechSource, j.backend.Name()), Duration: duration, Total: total, AI: j.cfg.AI, Markers: []domain.Marker{}}
	var partial []analysis.Match

	for i := range total {
		key := store.ChunkName(i)
		var cached store.SpeechChunk
		ok, e := store.Load(j.files.JobDir(j.id), key, &cached)
		if e != nil {
			return nil, "", e
		}
		var elapsed float64
		var part []domain.Cue
		if ok && cached.Identity == identity {
			part, elapsed = cached.Cues, cached.Elapsed
		} else {
			if i == 0 {
				if e = j.SaveProgress(); e != nil {
					return nil, "", e
				}
			}
			if e = j.Status(fmt.Sprintf(locale.Job.Transcribing, i+1, total), 20+50*i/total); e != nil {
				return nil, "", e
			}
			ff, e := j.ffmpeg()
			if e != nil {
				return nil, "", e
			}
			started := time.Now()
			part, cached.Events, e = recognizer.ArchiveChunk(j.ctx, ff, audio, i)
			elapsed = time.Since(started).Seconds()
			if e != nil {
				return nil, "", e
			}
			if e = store.Save(j.files.JobDir(j.id), key, store.SpeechChunk{Identity: identity, Elapsed: elapsed, Cues: part, Events: cached.Events}); e != nil {
				return nil, "", e
			}
		}
		if j.track != nil {
			j.track.Events = sound.Append(j.track.Events, cached.Events)
		}
		j.view.Measure(i, elapsed)
		out = append(out, part...)

		if !j.only {
			partial = append(partial, analysis.Candidates(part, j.cfg.Terms, j.cfg.AI)...)
		}
		j.view.Ready = i + 1
		j.view.Lines = len(out)
		analysis.Preview(&j.view, partial, j.cfg.AI)
		if e := j.SaveProgress(); e != nil {
			return nil, "", e
		}
	}
	if len(out) == 0 && !j.cfg.DisableVAD && !j.hasSounds() {
		return nil, "", errors.New(locale.Job.NoSpeech)
	}
	return out, j.cfg.ASR, nil
}
