package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"yt-marker/internal/provider"
)

type liveFormat struct {
	URL, Protocol, Vcodec, Acodec string
	Height                        int
}

type liveMeta struct {
	Title   string
	Live    bool   `json:"is_live"`
	Status  string `json:"live_status"`
	Formats []liveFormat
}

func (m liveMeta) streamURL() string {
	var best string
	score := 1 << 30
	for _, f := range m.Formats {
		if !strings.HasPrefix(f.Protocol, "m3u8") || f.Acodec == "none" {
			continue
		}
		u, err := url.Parse(f.URL)
		if err != nil || u.Scheme != "https" || u.User != nil || (!strings.HasSuffix(u.Hostname(), ".googlevideo.com") && !strings.HasSuffix(u.Hostname(), ".youtube.com")) {
			continue
		}
		rank := f.Height
		if f.Vcodec == "none" {
			rank = -1
		}
		if rank < score {
			best = f.URL
			score = rank
		}
	}
	return best
}

func (Source) LiveStream(ctx context.Context, id string) (provider.Stream, error) {
	data, err := run(ctx, 35*time.Second, id, "--no-live-from-start", "--retries", "1", "--socket-timeout", "10", "--dump-single-json", "--skip-download")
	if errors.Is(err, errUnavailable) {
		return provider.Stream{}, provider.ErrDisconnected
	}
	if err != nil {
		return provider.Stream{}, err
	}
	var meta liveMeta
	if json.Unmarshal(data, &meta) != nil {
		return provider.Stream{}, provider.ErrDisconnected
	}
	if !meta.Live && meta.Status != "is_live" {
		if meta.Status == "is_upcoming" {
			return provider.Stream{}, provider.ErrDisconnected
		}
		return provider.Stream{}, provider.ErrArchive
	}
	src := meta.streamURL()
	if src == "" {
		return provider.Stream{}, provider.ErrDisconnected
	}
	return provider.Stream{Title: meta.Title, URL: src}, nil
}
