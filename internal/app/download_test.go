package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDownloadProgressWhileRunning(t *testing.T) {
	bin := t.TempDir()
	for name, script := range map[string]string{
		"node":   "exit 0",
		"ffmpeg": "exit 1",
		"yt-dlp": `
case "$*" in
 *--dump-single-json*) echo '{"duration": 300}'; exit 0;;
 *--progress-template*) echo 'vodex:{"downloaded_bytes":1024,"total_bytes":4096,"speed":512}'; exec /bin/sleep 30;;
 *) exit 1;;
esac`,
	} {
		must(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0700))
	}
	t.Setenv("PATH", bin)
	s, err := open(t.TempDir())
	must(t, err)
	defer s.Close()
	s.useModelServer("http://localhost:1/v1", "")
	s.cfg.ASR = "test"
	s.cfg.LLM = "test"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	task, err := s.SubmitTask(ctx, "https://youtu.be/abcdefghijk", "audio")
	must(t, err)
	j, err := s.take(ctx)
	must(t, err)
	done := make(chan error, 1)
	go func() { done <- j.process() }()
	for {
		current, err := s.Task(ctx, task.TaskID)
		must(t, err)
		if d := current.Download; d != nil && d.Bytes > 0 {
			if d.Total != 4096 || d.Bytes != 1024 || d.BytesPerSecond != 512 || d.Estimated {
				t.Fatal(d)
			}
			break
		}
		select {
		case err := <-done:
			t.Fatalf("download finished before reporting progress: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	jobs, err := s.Jobs(ctx)
	must(t, err)
	for _, row := range jobs {
		if (row["id"] == j.id) != (row["download"] != nil) {
			t.Fatal(row)
		}
	}
	_, err = s.ChangeJob(ctx, j.id, "cancel", "")
	must(t, err)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if s.download.Load() != nil {
		t.Fatal("stale progress after cancellation")
	}
}
