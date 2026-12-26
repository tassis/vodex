package provider

import (
	"context"
	"errors"

	"vodex/assets/locale"
	"vodex/internal/domain"
)

type SubtitleTrack struct {
	Language  string
	Automatic bool
	Original  bool
}

type Video struct {
	ID, Title string
	Duration  float64
	Live      bool
	Tracks    []SubtitleTrack
}

type Stream struct {
	Title, URL string
}

var ErrArchive = errors.New(locale.Media.NotLive)

var ErrDisconnected = errors.New(locale.Media.Disconnected)

// SubtitleSource returns the available text files for one caption track,
// in the order the parser should try them.
type SubtitleSource interface {
	DownloadSubtitles(ctx context.Context, id, dir string, track SubtitleTrack) ([]string, error)
}

type VideoSource interface {
	SubtitleSource
	Inspect(ctx context.Context, id string) (Video, error)
	DownloadAudio(ctx context.Context, id, path string, report func(domain.DownloadProgress)) error
	LiveStream(ctx context.Context, id string) (Stream, error)
}
