package media

import (
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"vodex/internal/config"
)

func TestInstallDownloader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "yt-dlp")
	if err := os.WriteFile(path, []byte("old"), 0700); err != nil {
		t.Fatal(err)
	}
	const candidate = "#!/bin/sh\necho 2026.12.12\n"
	digest := sha256.Sum256([]byte(candidate))
	write := func(w io.Writer) error { _, err := io.WriteString(w, candidate); return err }
	for _, tc := range []struct {
		version  string
		sum      []byte
		download func(io.Writer) error
	}{
		{"2026.12.12", digest[:], func(io.Writer) error { return io.ErrUnexpectedEOF }},
		{"2026.12.12", []byte("wrong"), write},
		{"2026.12.13", digest[:], write},
	} {
		if err := install(t.Context(), path, tc.version, tc.sum, tc.download); err == nil {
			t.Fatal("bad release accepted")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "old" {
			t.Fatal("old binary changed")
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
			t.Fatal("update left a partial file")
		}
	}
	if err := install(t.Context(), path, "2026.12.12", digest[:], write); err != nil || !installed(path, digest[:]) {
		t.Fatal("installation failed", err)
	}
	if _, err := verifiedDigest([]byte("unsigned"), nil); err == nil {
		t.Fatal("missing signature accepted")
	}
}

func TestUpdateBusy(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if _, err = update(t.Context(), http.DefaultClient, filepath.Join(dir, "yt-dlp")); !errors.Is(err, ErrUpdating) {
		t.Fatal(err)
	}
}

func TestMediaToolPriority(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	tools := NewTools(root, config.Settings{NodePath: filepath.Join(root, "node"), FFmpegPath: filepath.Join(root, "ffmpeg")})
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"node", "ffmpeg", "yt-dlp"} {
		write(filepath.Join(bin, name))
	}
	for _, name := range []string{"node", "ffmpeg"} {
		if _, err := tools.Executable(name); err == nil {
			t.Fatal("configured path fell back to PATH")
		}
		path := filepath.Join(root, name)
		write(path)
		if got, source, err := tools.resolve(name); err != nil || got != path || source != "config" {
			t.Fatal(got, source, err)
		}
	}
	if got, source, err := tools.resolve("yt-dlp"); err != nil || got != filepath.Join(bin, "yt-dlp") || source != "path" {
		t.Fatal(got, source, err)
	}
	if err := os.Mkdir(filepath.Dir(tools.Downloader), 0700); err != nil {
		t.Fatal(err)
	}
	write(tools.Downloader)
	if got, source, err := tools.resolve("yt-dlp"); err != nil || got != tools.Downloader || source != "managed" {
		t.Fatal(got, source, err)
	}
}
