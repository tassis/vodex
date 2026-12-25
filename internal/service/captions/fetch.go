// Package captions selects and parses subtitle tracks and prepares transcript text for analysis.
package captions

import (
	"context"
	"regexp"
	"sort"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/provider"
)

var chinese = regexp.MustCompile(`^(zh|cmn|yue)(-[a-zA-Z]+)*$`)

// Fetch tries human captions before automatic ones. A missing or unusable
// track allows the next candidate, then the caller can fall back to ASR.
func Fetch(ctx context.Context, source provider.SubtitleSource, video provider.Video, dir string) ([]domain.Cue, string, error) {
	var tracks []provider.SubtitleTrack
	for _, t := range video.Tracks {
		if chinese.MatchString(t.Language) {
			tracks = append(tracks, t)
		}
	}
	sort.Slice(tracks, func(i, j int) bool {
		a, b := tracks[i], tracks[j]
		if a.Automatic != b.Automatic {
			return !a.Automatic
		}
		if a.Original != b.Original {
			return a.Original
		}
		return a.Language < b.Language
	})
	for _, t := range tracks {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		files, err := source.DownloadSubtitles(ctx, video.ID, dir, t)
		if err != nil {
			continue
		}
		for _, raw := range files {
			if cues := Parse(raw); len(cues) > 0 {
				label := locale.Media.ManualCaptions
				if t.Automatic {
					label = locale.Media.AutomaticCaptions
				}
				return cues, label, nil
			}
		}
	}
	return nil, "", ctx.Err()
}
