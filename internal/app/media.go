package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"yt-marker/internal/domain"
	"yt-marker/internal/media"
	"yt-marker/internal/service/analysis"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/store"
)

func (j *job) ffmpeg() (string, error) {
	if j.decoder != "" {
		return j.decoder, nil
	}
	path, err := media.LookPath("ffmpeg")
	j.decoder = path
	return path, err
}

func (j *job) transcript() ([]domain.Cue, string, error) {
	var input string
	if ok, err := store.Load(j.files.JobDir(j.id), "input", &input); err != nil {
		return nil, "", err
	} else if ok {
		return captions.Parse(input), "匯入字幕", nil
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
		return nil, "", errors.New("找不到重轉所需的音訊")
	}
	if e = j.Status("取得影片資訊", 4); e != nil {
		return nil, "", e
	}
	meta, e := j.videos.Inspect(j.ctx, j.vid)
	if e != nil {
		return nil, "", e
	}
	if meta.Live {
		return nil, "", errors.New("直播進行中，請在總覽選「直播追錄」開始記錄")
	}
	if meta.Title != "" {
		if _, e = j.db.ExecContext(j.ctx, "UPDATE jobs SET title=? WHERE id=?", meta.Title, j.id); e != nil {
			return nil, "", e
		}
	}
	if j.mode != "audio" {
		if e = j.Status("尋找中文字幕", 10); e != nil {
			return nil, "", e
		}
		cues, label, err := captions.Fetch(j.ctx, j.videos, meta, folder)
		if err != nil || len(cues) > 0 {
			return cues, label, err
		}
		if j.mode == "subs" {
			return nil, "", errors.New("沒有可用中文字幕，請改用語音轉錄或匯入字幕")
		}
	}
	if j.cfg.Base == "" || j.cfg.ASR == "" {
		return nil, "", errors.New("目前無法使用語音轉錄，請確認語音模型或匯入字幕")
	}
	if j.mode == "auto" {
		if d, e := j.cachedAudio(audio); e != nil {
			return nil, "", e
		} else if d > 0 {
			return j.chunks(audio, d)
		}
	}
	if meta.Duration <= 0 {
		return nil, "", errors.New("無法確認影片長度")
	}
	if _, e = j.ffmpeg(); e != nil {
		return nil, "", e
	}
	if e = j.Status("下載音訊", 15); e != nil {
		return nil, "", e
	}
	if e = j.setDuration(meta.Duration); e != nil {
		return nil, "", e
	}
	if e = j.videos.DownloadAudio(j.ctx, j.vid, audio); e != nil {
		return nil, "", e
	}
	return j.chunks(audio, meta.Duration)
}

func (j *job) chunks(audio string, duration float64) ([]domain.Cue, string, error) {
	if e := j.pinQueued(audio, duration); e != nil {
		return nil, "", e
	}
	var out []domain.Cue
	total := int(math.Ceil(duration / 300))
	recognizer := j.recognizer()
	identity := recognizer.CacheKey(j.cfg.Base, duration)
	j.view = domain.Timeline{Source: j.backend.Name() + " 語音", Duration: duration, Total: total, AI: j.cfg.AI, Markers: []domain.Marker{}}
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
			if e = j.Status(fmt.Sprintf("語音轉錄 %d / %d", i+1, total), 20+50*i/total); e != nil {
				return nil, "", e
			}
			ff, e := j.ffmpeg()
			if e != nil {
				return nil, "", e
			}
			started := time.Now()
			part, e = recognizer.ArchiveChunk(j.ctx, ff, audio, i)
			elapsed = time.Since(started).Seconds()
			if e != nil {
				return nil, "", e
			}
			if e = store.Save(j.files.JobDir(j.id), key, store.SpeechChunk{Identity: identity, Elapsed: elapsed, Cues: part}); e != nil {
				return nil, "", e
			}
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
	if len(out) == 0 && !j.cfg.DisableVAD {
		return nil, "", errors.New("沒有可辨識的發言。若有微弱人聲，可在伺服器設定 disableVAD 後重新轉錄。")
	}
	return out, j.cfg.ASR, nil
}
