package captions

import (
	"context"
	"errors"
	"slices"
	"testing"

	"yt-marker/assets/locale"
	"yt-marker/internal/provider"
)

type downloadFunc func(provider.SubtitleTrack) ([]string, error)

func (f downloadFunc) DownloadSubtitles(_ context.Context, _, _ string, t provider.SubtitleTrack) ([]string, error) {
	return f(t)
}

func TestFetchTrackPriorityAndFallback(t *testing.T) {
	manual := provider.SubtitleTrack{Language: "zh-TW"}
	original := provider.SubtitleTrack{Language: "zh-orig", Original: true}
	auto := provider.SubtitleTrack{Language: "cmn-orig", Automatic: true, Original: true}
	video := provider.Video{Tracks: []provider.SubtitleTrack{
		{Language: "en"}, {Language: "yue", Automatic: true}, auto, manual, original,
	}}
	var tried []provider.SubtitleTrack
	source := downloadFunc(func(track provider.SubtitleTrack) ([]string, error) {
		tried = append(tried, track)
		switch track {
		case original:
			return nil, errors.New("download failed")
		case manual:
			return []string{"empty file"}, nil
		default:
			return []string{"WEBVTT\n", "1\n00:00:01,000 --> 00:00:02,000\nViewer took over"}, nil
		}
	})
	cues, label, err := Fetch(t.Context(), source, video, t.TempDir())
	if err != nil || label != locale.Media.AutomaticCaptions || len(cues) != 1 || cues[0].Text != "Viewer took over" {
		t.Fatal(cues, label, err)
	}
	if !slices.Equal(tried, []provider.SubtitleTrack{original, manual, auto}) {
		t.Fatal(tried)
	}
}

func TestFetchEmptyOrCancelled(t *testing.T) {
	video := provider.Video{Tracks: []provider.SubtitleTrack{{Language: "zh"}, {Language: "zh", Automatic: true}}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	source := downloadFunc(func(track provider.SubtitleTrack) ([]string, error) {
		calls++
		cancel()
		return nil, ctx.Err()
	})
	if _, _, err := Fetch(ctx, source, video, t.TempDir()); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(err, calls)
	}
	missing := downloadFunc(func(provider.SubtitleTrack) ([]string, error) { return nil, nil })
	if cues, label, err := Fetch(t.Context(), missing, video, t.TempDir()); len(cues) != 0 || label != "" || err != nil {
		t.Fatal(cues, label, err)
	}
}
