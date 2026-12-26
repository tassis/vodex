package youtube

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"vodex/internal/provider"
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

func TestProgressTemplate(t *testing.T) {
	for _, line := range []string{"[download] 5%", "vodex:{}", "vodex:invalid", `vodex:{"downloaded_bytes":-1}`} {
		if _, ok := parseProgress(line); ok {
			t.Fatalf("unexpected progress: %s", line)
		}
	}
	p, ok := parseProgress(`vodex:{"downloaded_bytes":1024,"speed":null}`)
	if !ok || p.Bytes != 1024 || p.Total != 0 || p.Estimated || p.BytesPerSecond != 0 {
		t.Fatal(p)
	}
	p, ok = parseProgress(`vodex:{"downloaded_bytes":2048,"total_bytes_estimate":8100.5,"speed":1100.25}`)
	if !ok || p.Total != 8100 || !p.Estimated || p.BytesPerSecond != 1100.25 {
		t.Fatal(p)
	}
	p, ok = parseProgress(`vodex:{"downloaded_bytes":4096,"total_bytes_estimate":8100.5,"total_bytes":8192}`)
	if !ok || p.Total != 8192 || p.Estimated {
		t.Fatal(p)
	}
}
