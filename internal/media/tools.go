package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Jobs and diagnostics must resolve the same executable in the service's PATH.
func LookPath(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if name == "node" {
		if path, err := exec.LookPath("nodejs"); err == nil {
			return path, nil
		}
		name = "Node.js（node 或 nodejs）"
	}
	return "", fmt.Errorf("找不到可執行的 %s，請確認已安裝並加入服務帳號的 PATH", name)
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
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Error   string `json:"error"`
}

const probeTimeout = 8 * time.Second

func (p toolProbe) check(ctx context.Context) Status {
	result := Status{Name: p.name}
	path, err := LookPath(p.bin)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Path = path
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := output(ctx, path, p.args...)
	if err != nil && p.bin == "yt-dlp" && ctx.Err() == nil {
		// Older installations may have a version but lack the option used by jobs.
		out, err = output(ctx, path, "--ignore-config", "--version")
		result.Error = "無法使用 --js-runtimes，請更新 yt-dlp"
	}
	if err != nil {
		result.Error = "無法執行版本檢查，請確認安裝與執行權限"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Error = "版本檢查逾時，請稍後再試"
		}
		return result
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	match := p.version.FindStringSubmatch(strings.TrimSpace(first))
	if match == nil {
		result.Error = "無法辨識版本，請確認執行檔是否正確"
	} else {
		result.Version = match[1]
	}
	return result
}

func Inspect(ctx context.Context) []Status {
	results := make([]Status, len(mediaProbes))
	var wg sync.WaitGroup
	for i, p := range mediaProbes {
		wg.Go(func() { results[i] = p.check(ctx) })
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
		fields := []string{t.Name}
		for _, field := range []string{t.Version, t.Path, t.Error} {
			if field != "" {
				fields = append(fields, field)
			}
		}
		fmt.Fprintln(w, strings.Join(fields, "  "))
	}
	return ok
}
