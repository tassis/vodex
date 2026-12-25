package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/store"
)

func TestFreshStoreIgnoresLegacyData(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"tasks.sqlite", "job-1/audio", "audio/1"} {
		path := filepath.Join(dir, name)
		must(t, os.MkdirAll(filepath.Dir(path), 0700))
		must(t, os.WriteFile(path, []byte("old"), 0600))
	}
	s, err := open(dir)
	must(t, err)
	defer s.db.Close()
	for _, query := range []string{"SELECT count(*) FROM jobs", "SELECT count(*) FROM transcripts", "SELECT count(*) FROM sqlite_schema WHERE name='parts'"} {
		var count int
		must(t, s.db.QueryRow(query).Scan(&count))
		if count != 0 {
			t.Fatal(query, count)
		}
	}
	for _, name := range []string{"tasks.sqlite", "job-1/audio", "audio/1"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		if string(data) != "old" {
			t.Fatal(name)
		}
	}
}

func TestPublishRollbackAndRecovery(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "café ?# data")
	s, err := open(dir)
	must(t, err)
	id, err := s.create(ctx, "", "test", "subs", sampleWorkflowSRT, &domain.Selection{Workflow: true}, 0)
	must(t, err)
	j, err := s.take(ctx)
	must(t, err)
	_, err = s.db.Exec(`CREATE TRIGGER fail_publish BEFORE UPDATE OF asset ON transcript_versions
 BEGIN SELECT raise(ABORT,'interrupt publication'); END;`)
	must(t, err)
	err = j.process()
	if err == nil || !strings.Contains(err.Error(), "interrupt publication") {
		t.Fatal(err)
	}
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcripts").Scan(&n))
	if n != 0 {
		t.Fatal("published a partial transcript")
	}
	var state string
	must(t, s.db.QueryRow("SELECT state FROM jobs WHERE id=?", id+1).Scan(&state))
	if state != "waiting" {
		t.Fatal(state)
	}
	_, err = s.db.Exec("DROP TRIGGER fail_publish")
	must(t, err)
	s.cancel()
	must(t, s.db.Close())
	s, err = open(dir)
	must(t, err)
	defer s.db.Close()
	entries, err := os.ReadDir(filepath.Join(dir, "transcripts"))
	must(t, err)
	if len(entries) != 0 {
		t.Fatal("orphaned transcript")
	}
	j, err = s.take(ctx)
	must(t, err)
	defer s.cancel()
	must(t, j.process())
	if _, err = os.Stat(s.files.JobDir(id)); !os.IsNotExist(err) {
		t.Fatalf("finished work remains: %v", err)
	}
	must(t, s.db.QueryRow("SELECT state FROM jobs WHERE id=?", id+1).Scan(&state))
	if state != "queued" {
		t.Fatal(state)
	}
}

func TestProgressAndEventsRollbackTogether(t *testing.T) {
	ctx := context.Background()
	s, err := open(t.TempDir())
	must(t, err)
	defer s.db.Close()
	id, err := s.create(ctx, "", "test", "subs", sampleWorkflowSRT, nil, 0)
	must(t, err)
	j := job{Service: s, ctx: ctx, id: id, view: domain.Timeline{Ready: 1, Markers: []domain.Marker{{Type: "chapter", Title: "Chapter one"}}}}
	must(t, j.SaveProgress())
	_, err = s.db.Exec(`CREATE TRIGGER fail_event BEFORE INSERT ON events
 BEGIN SELECT raise(ABORT,'interrupt event'); END;`)
	must(t, err)
	j.view.Ready = 2
	j.view.Markers[0].Title = "Chapter two"
	if err = j.SaveProgress(); err == nil {
		t.Fatal("expected failed event update")
	}
	got, err := s.Timeline(ctx, id)
	must(t, err)
	if got.Ready != 1 || len(got.Markers) != 1 || got.Markers[0].Title != "Chapter one" {
		t.Fatal(got)
	}
}

func TestSharedTranscriptFile(t *testing.T) {
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, "transcripts"), 0700))
	f := store.Files(dir)
	id := strings.Repeat("a", 64)
	cues := []domain.Cue{{Start: 1, End: 2, Text: "Quote"}}
	must(t, f.Publish(id, cues))
	path := filepath.Join(dir, "transcripts", id+".json.gz")
	before, err := os.Stat(path)
	must(t, err)
	must(t, f.Publish(id, cues))
	after, err := os.Stat(path)
	must(t, err)
	if !os.SameFile(before, after) {
		t.Fatal("replaced immutable transcript")
	}
	must(t, os.Truncate(path, after.Size()-3))
	if _, err = f.Read(id); err == nil {
		t.Fatal("accepted truncated transcript")
	}
	if _, err = f.Read("../config"); err == nil {
		t.Fatal("accepted invalid fingerprint")
	}
}

func TestIncompleteRestoreKeepsFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcripts", strings.Repeat("a", 64)+".json.gz")
	must(t, os.MkdirAll(filepath.Dir(path), 0700))
	must(t, os.WriteFile(path, []byte("saved"), 0600))
	if s, err := open(dir); err == nil {
		s.db.Close()
		t.Fatal("started with missing database")
	}
	b, err := os.ReadFile(path)
	must(t, err)
	if string(b) != "saved" {
		t.Fatal("lost existing transcript")
	}
}
