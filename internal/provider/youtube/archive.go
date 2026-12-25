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

	"yt-marker/assets/locale"
	"yt-marker/internal/provider"
)

type track struct{ URL string }

type metadata struct {
	Title     string
	Duration  float64
	Live      bool `json:"is_live"`
	Subtitles map[string][]track
	Automatic map[string][]track `json:"automatic_captions"`
}

func archive(ctx context.Context, timeout time.Duration, id string, args ...string) ([]byte, error) {
	opts := []string{"--no-progress", "--retries", "2", "--socket-timeout", "20"}
	return run(ctx, timeout, id, append(opts, args...)...)
}

func (Source) Inspect(ctx context.Context, id string) (provider.Video, error) {
	raw, err := archive(ctx, 150*time.Second, id, "--dump-single-json", "--skip-download")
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

func (Source) DownloadAudio(ctx context.Context, id, path string) error {
	_, err := archive(ctx, 2*time.Hour, id, "-f", "bestaudio/best", "-o", path, "--fixup", "never")
	if err != nil {
		return errors.New(locale.Media.DownloadFailed)
	}
	return nil
}

func (Source) DownloadSubtitles(ctx context.Context, id, dir string, t provider.SubtitleTrack) ([]string, error) {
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
	_, err = archive(ctx, 150*time.Second, id, "--skip-download", flag, "--sub-langs", t.Language, "--sub-format", "vtt/srt", "--force-overwrites", "-o", filepath.Join(folder, "source.%(ext)s"))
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
