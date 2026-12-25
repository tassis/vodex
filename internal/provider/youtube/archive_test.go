package youtube

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"yt-marker/internal/provider"
)

func TestExcludeTranslatedTracks(t *testing.T) {
	tracks := map[string][]track{
		"zh":      {{URL: "https://example.test/subs?tlang=zh"}},
		"zh-orig": {{URL: "https://example.test/subs?lang=zh"}, {URL: "https://example.test/subs?lang=zh&fmt=srt"}},
	}
	got := appendTracks(nil, tracks, true)
	want := provider.SubtitleTrack{Language: "zh-orig", Original: true, Automatic: true}
	if len(got) != 1 || got[0] != want {
		t.Fatal(got)
	}
}

func TestDownloadsDoNotReuseOtherTracks(t *testing.T) {
	bin, work := t.TempDir(), t.TempDir()
	for name, script := range map[string]string{
		"node": "exit 0",
		"yt-dlp": `
while [ "$#" -gt 0 ]; do
 case "$1" in
 --write-subs) kind=manual;;
 --write-auto-subs) kind=auto;;
 -o)
  if [ "$kind" = manual ]; then
   printf 'stale' > "${2%/*}/source.zh.vtt"
   exit 1
  fi
  printf 'fresh' > "${2%/*}/source.zh.srt"
  exit 0;;
 esac
 shift
done
exit 1`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	source := Source{}
	track := provider.SubtitleTrack{Language: "zh"}
	if _, err := source.DownloadSubtitles(t.Context(), "abcdefghijk", work, track); err == nil {
		t.Fatal("manual download should fail")
	}
	track.Automatic = true
	got, err := source.DownloadSubtitles(t.Context(), "abcdefghijk", work, track)
	if err != nil || !slices.Equal(got, []string{"fresh"}) {
		t.Fatal(got, err)
	}
	if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}
