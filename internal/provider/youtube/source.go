// Package youtube reads archive and live sources through the external yt-dlp executable.
package youtube

import (
	"context"
	"errors"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/media"
	"yt-marker/internal/provider"
)

type Source struct{}

var errUnavailable = errors.New(locale.Media.Unavailable)

var _ provider.VideoSource = Source{}

// Resolve tools when a job needs them. Local subtitle imports need neither.
func run(ctx context.Context, timeout time.Duration, id string, args ...string) ([]byte, error) {
	yt, err := media.LookPath("yt-dlp")
	if err != nil {
		return nil, err
	}
	node, err := media.LookPath("node")
	if err != nil {
		return nil, err
	}
	opts := []string{"--ignore-config", "--no-playlist", "--no-cache-dir", "--js-runtimes", "node:" + node, "https://www.youtube.com/watch?v=" + id}
	raw, err := media.Run(ctx, timeout, yt, append(opts, args...)...)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errUnavailable
	}
	return raw, nil
}
