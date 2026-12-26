package youtube

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"vodex/internal/media"
)

func TestConfiguredExecutables(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", "")
	tools := media.Tools{Downloader: filepath.Join(dir, "yt-dlp"), NodePath: filepath.Join(dir, "node"), FFmpegPath: filepath.Join(dir, "ffmpeg")}
	for _, path := range []string{tools.Downloader, tools.NodePath, tools.FFmpegPath} {
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	bin, args, err := (Source{Tools: tools}).command("abcdefghijk")
	if err != nil || bin != tools.Downloader || !slices.Contains(args, "node:"+tools.NodePath) || !slices.Contains(args, tools.FFmpegPath) {
		t.Fatal(bin, args, err)
	}
}
