// Package youtube reads archive and live sources through the external yt-dlp executable.
package youtube

import (
	"context"
	"errors"
	"time"

	"vodex/assets/locale"
	"vodex/internal/media"
	"vodex/internal/provider"
)

type Source struct{ Tools media.Tools }

var errUnavailable = errors.New(locale.Media.Unavailable)

var _ provider.VideoSource = Source{}

// Resolve tools when a job needs them. Local subtitle imports need neither.
func (s Source) command(id string, args ...string) (string, []string, error) {
	yt, err := s.Tools.Executable("yt-dlp")
	if err != nil {
		return "", nil, err
	}
	node, err := s.Tools.Executable("node")
	if err != nil {
		return "", nil, err
	}
	opts := []string{"--ignore-config", "--no-playlist", "--no-cache-dir", "--no-js-runtimes", "--js-runtimes", "node:" + node, "https://www.youtube.com/watch?v=" + id}
	if s.Tools.FFmpegPath != "" {
		opts = append(opts, "--ffmpeg-location", s.Tools.FFmpegPath)
	}
	return yt, append(opts, args...), nil
}

func (s Source) run(ctx context.Context, timeout time.Duration, id string, args ...string) ([]byte, error) {
	yt, opts, err := s.command(id, args...)
	if err != nil {
		return nil, err
	}
	raw, err := media.Run(ctx, timeout, yt, opts...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errUnavailable
	}
	return raw, nil
}
