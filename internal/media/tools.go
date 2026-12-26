package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"vodex/assets/locale"
	"vodex/internal/config"
)

// Tools resolves executables at use time, so an installed update takes effect
// on the next invocation without changing the process environment.
type Tools struct {
	FFmpegPath, NodePath, Downloader string
}

func managedPath(dir string) string { return filepath.Join(dir, "bin", "yt-dlp") }

func NewTools(dir string, cfg config.Settings) Tools {
	return Tools{FFmpegPath: cfg.FFmpegPath, NodePath: cfg.NodePath, Downloader: managedPath(dir)}
}

func (t Tools) resolve(name string) (string, string, error) {
	path, source := "", "config"
	switch name {
	case "ffmpeg":
		path = t.FFmpegPath
	case "node":
		path = t.NodePath
	case "yt-dlp":
		// Keep existing deployments working until the first managed installation.
		if _, err := os.Lstat(t.Downloader); !os.IsNotExist(err) {
			path, source = t.Downloader, "managed"
		}
	}
	if path != "" {
		if _, err := exec.LookPath(path); err != nil {
			return path, source, fmt.Errorf(locale.Media.InvalidToolPath, path)
		}
		return path, source, nil
	}
	p, err := LookPath(name)
	return p, "path", err
}

func (t Tools) Executable(name string) (string, error) {
	path, _, err := t.resolve(name)
	return path, err
}

func LookPath(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if name == "yt-dlp" {
		return "", errors.New(locale.Media.DownloaderMissing)
	}
	if name == "node" {
		if path, err := exec.LookPath("nodejs"); err == nil {
			return path, nil
		}
		name = locale.Media.Node
	}
	return "", fmt.Errorf(locale.Media.MissingTool, name)
}

type toolProbe struct {
	name, bin string
	args      []string
	version   *regexp.Regexp
}

// Only return a recognized version to the browser, never arbitrary command output.
var mediaProbes = []toolProbe{
	{"FFmpeg", "ffmpeg", []string{"-version"}, regexp.MustCompile(`^ffmpeg version ([[:alnum:].~_+-]{1,96})(?:\s|$)`)},
	{"Node.js", "node", []string{"--version"}, regexp.MustCompile(`^(v\d+\.\d+\.\d+[[:alnum:].+-]*)$`)},
	{"yt-dlp", "yt-dlp", []string{"--ignore-config", "--js-runtimes", "node", "--version"}, regexp.MustCompile(`^(\d{4}\.\d{1,2}\.\d{1,2}[[:alnum:].+-]*)$`)},
}

type Status struct {
	Source  string `json:"source"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Error   string `json:"error"`
}

const probeTimeout = 8 * time.Second

func (p toolProbe) check(ctx context.Context, tools Tools) Status {
	path, source, err := tools.resolve(p.bin)
	result := Status{Name: p.name, Path: path, Source: source}
	if err != nil {
		result.Error = err.Error()
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := output(ctx, path, p.args...)
	if err != nil && p.bin == "yt-dlp" && ctx.Err() == nil {
		// Older installations may have a version but lack the option used by jobs.
		out, err = output(ctx, path, "--ignore-config", "--version")
		result.Error = locale.Media.UpdateDownloader
	}
	if err != nil {
		result.Error = locale.Media.CheckFailed
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Error = locale.Media.CheckTimedOut
		}
		return result
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	match := p.version.FindStringSubmatch(strings.TrimSpace(first))
	if match == nil {
		result.Error = locale.Media.UnknownVersion
	} else {
		result.Version = match[1]
	}
	return result
}

func (t Tools) Inspect(ctx context.Context) []Status {
	results := make([]Status, len(mediaProbes))
	var wg sync.WaitGroup
	for i, p := range mediaProbes {
		wg.Go(func() { results[i] = p.check(ctx, t) })
	}
	wg.Wait()
	return results
}

func Print(w io.Writer, results []Status) bool {
	ok := true
	for _, t := range results {
		if t.Error != "" {
			ok = false
		}
		fields := []string{t.Name, "[" + t.Source + "]"}
		for _, field := range []string{t.Version, t.Path, t.Error} {
			if field != "" {
				fields = append(fields, field)
			}
		}
		fmt.Fprintln(w, strings.Join(fields, "  "))
	}
	return ok
}
