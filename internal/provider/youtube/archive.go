package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/media"
	"vodex/internal/provider"
)

type track struct{ URL string }

type metadata struct {
	Title     string
	Duration  float64
	Live      bool `json:"is_live"`
	Subtitles map[string][]track
	Automatic map[string][]track `json:"automatic_captions"`
}

func (s Source) archive(ctx context.Context, timeout time.Duration, id string, args ...string) ([]byte, error) {
	opts := []string{"--no-progress", "--retries", "2", "--socket-timeout", "20"}
	return s.run(ctx, timeout, id, append(opts, args...)...)
}

func (s Source) Inspect(ctx context.Context, id string) (provider.Video, error) {
	raw, err := s.archive(ctx, 150*time.Second, id, "--dump-single-json", "--skip-download")
	if err != nil {
		return provider.Video{}, err
	}
	var meta metadata
	if json.Unmarshal(raw, &meta) != nil {
		return provider.Video{}, errUnavailable
	}
	video := provider.Video{ID: id, Title: meta.Title, Duration: meta.Duration, Live: meta.Live}
	video.Tracks = appendTracks(video.Tracks, meta.Subtitles, false)
	video.Tracks = appendTracks(video.Tracks, meta.Automatic, true)
	return video, nil
}

// yt-dlp may list machine translations alongside original caption tracks.
func appendTracks(out []provider.SubtitleTrack, tracks map[string][]track, automatic bool) []provider.SubtitleTrack {
	for lang, formats := range tracks {
		for _, f := range formats {
			u, err := url.Parse(f.URL)
			if err == nil && !u.Query().Has("tlang") {
				out = append(out, provider.SubtitleTrack{Language: lang, Automatic: automatic, Original: strings.HasSuffix(lang, "-orig")})
				break
			}
		}
	}
	return out
}

const progressTemplate = "download:vodex:%(progress.{downloaded_bytes,total_bytes,total_bytes_estimate,speed})j"

func parseProgress(line string) (domain.DownloadProgress, bool) {
	payload, ok := strings.CutPrefix(line, "vodex:")
	var data struct {
		Bytes    *int64  `json:"downloaded_bytes"`
		Total    int64   `json:"total_bytes"`
		Estimate float64 `json:"total_bytes_estimate"`
		Speed    float64 `json:"speed"`
	}
	if !ok || json.Unmarshal([]byte(payload), &data) != nil || data.Bytes == nil || *data.Bytes < 0 {
		return domain.DownloadProgress{}, false
	}
	p := domain.DownloadProgress{Bytes: *data.Bytes, Total: max(0, data.Total), BytesPerSecond: max(0, data.Speed)}
	if p.Total == 0 && data.Estimate >= 1 {
		p.Total = int64(data.Estimate)
		p.Estimated = true
	}
	return p, true
}

func (s Source) DownloadAudio(ctx context.Context, id, path string, report func(domain.DownloadProgress)) error {
	yt, opts, err := s.command(id, "--retries", "2", "--socket-timeout", "20",
		"--quiet", "--progress", "--newline", "--progress-delta", "1", "--progress-template", progressTemplate,
		"-f", "bestaudio/best", "-o", path, "--fixup", "never")
	if err != nil {
		return err
	}
	err = media.RunLines(ctx, 2*time.Hour, func(line string) {
		if p, ok := parseProgress(line); ok {
			report(p)
		}
	}, yt, opts...)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New(locale.Media.DownloadFailed)
	}
	return nil
}

func (s Source) DownloadSubtitles(ctx context.Context, id, dir string, t provider.SubtitleTrack) ([]string, error) {
	flag := "--write-subs"
	if t.Automatic {
		flag = "--write-auto-subs"
	}
	// A failed manual track and an automatic track can share the same language.
	folder, err := os.MkdirTemp(dir, "subs-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	_, err = s.archive(ctx, 150*time.Second, id, "--skip-download", flag, "--sub-langs", t.Language, "--sub-format", "vtt/srt", "--force-overwrites", "-o", filepath.Join(folder, "source.%(ext)s"))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, ext := range []string{"vtt", "srt"} {
		data, err := os.ReadFile(filepath.Join(folder, "source."+t.Language+"."+ext))
		if err == nil {
			files = append(files, string(data))
		}
	}
	return files, nil
}
