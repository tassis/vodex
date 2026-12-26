package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestToolCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, p := range mediaProbes {
		if err := os.WriteFile(filepath.Join(dir, p.bin), []byte("#!/bin/sh\nexit 0"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range (Tools{}).Inspect(ctx) {
		if r.Error == "" {
			t.Fatal(r)
		}
	}
}
