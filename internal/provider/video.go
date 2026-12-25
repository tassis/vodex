package provider

import (
	"context"
	"errors"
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

var ErrArchive = errors.New("這個網址不是進行中的直播，存檔請用自動模式")

var ErrDisconnected = errors.New("直播串流中斷")

// SubtitleSource returns the available text files for one caption track,
// in the order the parser should try them.
type SubtitleSource interface {
	DownloadSubtitles(ctx context.Context, id, dir string, track SubtitleTrack) ([]string, error)
}

type VideoSource interface {
	SubtitleSource
	Inspect(ctx context.Context, id string) (Video, error)
	DownloadAudio(ctx context.Context, id, path string) error
	LiveStream(ctx context.Context, id string) (Stream, error)
}
