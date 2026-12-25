package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/profile"
)

const sampleWorkflowSRT = "1\n00:00:01,000 --> 00:00:02,000\nSave this bit"

func TestVersionDependencies(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, e := open(dir)
	must(t, e)
	create := func(token string) int64 {
		id, e := s.create(ctx, "abcdefghijk", "test", "subs", sampleWorkflowSRT, &domain.Selection{Request: token, Workflow: true}, 0)
		must(t, e)
		return id
	}
	id := create("a")
	if create("a") != id {
		t.Fatal("duplicate job")
	}
	other := create("b")
	count := func(q string, want int) {
		t.Helper()
		var n int
		must(t, s.db.QueryRow("SELECT count(*) FROM "+q).Scan(&n))
		if n != want {
			t.Fatalf("%s = %d, want %d", q, n, want)
		}
	}
	count("videos", 1)
	count("transcript_versions", 2)
	count("jobs WHERE state='waiting'", 2)
	process := func(want int64) {
		t.Helper()
		j, e := s.take(ctx)
		must(t, e)
		if j.id != want {
			t.Fatalf("unexpected job %d, want %d", j.id, want)
		}
		must(t, j.process())
		s.cancel()
	}
	process(id)
	count("jobs WHERE state='waiting'", 1)
	count("job_sources WHERE asset IS NOT NULL", 2)
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	defer s.db.Close()
	process(id + 1)
	process(other)
	process(other + 1)
	count("transcripts", 1)
	count("transcript_versions", 2)
	count("analyses", 2)
	count("jobs WHERE state='done'", 4)
	count("videos", 1)
	videos, e := s.Videos(ctx)
	must(t, e)
	data, e := json.Marshal(videos)
	must(t, e)
	if strings.Count(string(data), `"producer"`) != 2 {
		t.Fatal(string(data))
	}
	rows, e := s.Jobs(context.Background())
	must(t, e)
	list := rows
	if list[0]["version"] != list[1]["version"] || list[0]["version"] == list[2]["version"] {
		t.Fatal("identical cues crossed versions")
	}
	_, e = s.JudgeVersion(ctx, 1, domain.Selection{})
	must(t, e)
	process(5)
	count("analyses WHERE version=1", 2)
	for _, folder := range []string{"transcripts", "work"} {
		files, err := os.ReadDir(filepath.Join(dir, folder))
		must(t, err)
		if folder == "transcripts" && len(files) != 1 || folder == "work" && len(files) != 0 {
			t.Fatalf("%s: %v", folder, files)
		}
	}
	_, e = s.db.Exec("DELETE FROM jobs WHERE id=1")
	must(t, e)
	cues, e := s.Page(ctx, 5, 0)
	must(t, e)
	if len(cues) != 1 || cues[0].Text != "Save this bit" {
		t.Fatal(cues)
	}
	if _, err := s.DeleteVersion(ctx, 1); err == nil {
		t.Fatal("deleted a version still in use")
	}
	_, e = s.db.Exec("DELETE FROM jobs WHERE id IN (2,5)")
	must(t, e)
	_, e = s.DeleteVersion(ctx, 1)
	must(t, e)
	count("transcripts", 1)
	count("transcript_versions", 1)
	_, e = s.Page(ctx, 4, 0)
	must(t, e)
	_, e = s.db.Exec("DELETE FROM jobs WHERE id IN (3,4)")
	must(t, e)
	_, e = s.DeleteVersion(ctx, 2)
	must(t, e)
	count("transcripts", 0)
	files, err := os.ReadDir(filepath.Join(dir, "transcripts"))
	must(t, err)
	if len(files) != 0 {
		t.Fatal("unreferenced transcript", files)
	}
	count("pragma_foreign_key_check", 0)
}

func TestProfilePartialResume(t *testing.T) {
	var chapter, command, highlight atomic.Int32
	mac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("invalid chat")
			return
		}
		prompt := req.Messages[0].Content
		var raw string
		switch {
		case strings.Contains(prompt, `"chapters"`):
			if chapter.Add(1) == 1 {
				w.WriteHeader(400)
				return
			}
			raw = `{"chapters":[{"title":"Opening","summary":"Interview","from":1}]}`
		case strings.Contains(prompt, `"commands"`):
			if !strings.Contains(prompt, "Custom rule") || !strings.Contains(req.Messages[1].Content, "Save this bit") {
				t.Error("wrong snapshot or coverage")
			}
			if command.Add(1) == 1 {
				w.WriteHeader(409)
				fmt.Fprint(w, `{"error":{"message":"Model is busy; cannot reload runtime settings variant"}}`)
				return
			}
			raw = `{"commands":[{"type":"mark","category":"Editor","summary":"test","from":1,"focus":1,"to":1}]}`
		case strings.Contains(prompt, `"highlights"`):
			highlight.Add(1)
			raw = `{"highlights":[{"title":"Story","summary":"test","reason":"Funny","from":1,"focus":1,"to":1}]}`
		default:
			t.Error(prompt)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
	}))
	defer mac.Close()
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	p := profile.Standard()
	p.Full = true
	p.Prompt = "Custom rule"
	p.Default = false
	p.ID, e = s.SaveProfile(context.Background(), p)
	must(t, e)
	p.Revision = 1
	_, e = s.create(context.Background(), "", "test", "subs", sampleWorkflowSRT, &domain.Selection{AI: true, LLM: "demo", Profile: &p}, 0)
	must(t, e)
	_, e = s.db.Exec("DELETE FROM analysis_profiles WHERE id=?", p.ID)
	must(t, e)
	take := func() *job {
		s.useModelServer(mac.URL, "")
		s.retryDelays = []time.Duration{0, 0, 0}
		j, e := s.take(context.Background())
		must(t, e)
		return j
	}
	must(t, take().process())
	s.cancel()
	j := take()
	if err := j.process(); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatal(err)
	}
	if j.view.Sections["chapter"].State != "failed" || j.view.Sections["highlight"].State != "done" || len(j.view.Markers) != 2 {
		t.Fatal(j.view)
	}
	s.cancel()
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	defer s.db.Close()
	j = take()
	defer s.cancel()
	must(t, j.process())
	if chapter.Load() != 2 || command.Load() != 2 || highlight.Load() != 1 || len(j.view.Markers) != 3 {
		t.Fatal("successful passes repeated or dropped", j.view)
	}
	var result string
	must(t, s.db.QueryRow("SELECT json_group_array(json(data)) FROM (SELECT data FROM events WHERE job=2 ORDER BY ordinal)").Scan(&result))
	if !strings.Contains(result, "Editor") || !strings.Contains(result, "Funny") {
		t.Fatal(result)
	}
	p.Commands, p.Highlights = false, false
	_, e = s.create(context.Background(), "", "test", "rejudge", "", &domain.Selection{Version: 1, AI: true, LLM: "demo", Profile: &p}, 1)
	must(t, e)
	j = take()
	defer s.cancel()
	must(t, j.process())
	if len(j.view.Sections) != 1 || len(j.view.Markers) != 1 || chapter.Load() != 3 {
		t.Fatal(j.view)
	}
	p.Chapters = false
	if p.Validate() == nil {
		t.Fatal("empty profile")
	}
}

func TestAudioQueueAcrossEviction(t *testing.T) {
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	defer s.db.Close()
	ctx := context.Background()
	create := func(vid string) int64 {
		id, e := s.create(ctx, vid, vid, "audio", "", &domain.Selection{ASR: "demo", Only: true, Workflow: true}, 0)
		must(t, e)
		return id
	}
	seed := func(id int64, vid string) *job {
		j := &job{Service: s, id: id, ctx: ctx, vid: vid, mode: "audio"}
		must(t, os.Mkdir(s.files.JobDir(id), 0700))
		must(t, os.WriteFile(filepath.Join(s.files.JobDir(id), "audio"), []byte(vid), 0600))
		must(t, j.setDuration(32))
		return j
	}
	first := seed(create("abcdefghijk"), "abcdefghijk")
	first.releaseAudio()
	next := seed(create("abcdefghijl"), "abcdefghijl")
	queued := create("abcdefghijl")
	must(t, next.pinQueued(filepath.Join(s.files.JobDir(next.id), "audio"), 32))
	if _, e = os.Stat(s.audioPath(first.id)); e != nil {
		t.Fatal("premature eviction")
	}
	next.releaseAudio()
	if _, e = os.Stat(s.audioPath(first.id)); !os.IsNotExist(e) {
		t.Fatal("expired file retained")
	}
	after := create("abcdefghijl")
	must(t, s.deleteAudio(next.id))
	for _, id := range []int64{queued, after} {
		b, e := os.ReadFile(filepath.Join(s.files.JobDir(id), "audio"))
		must(t, e)
		if string(b) != "abcdefghijl" {
			t.Fatal("lost reference", id)
		}
	}
}

func TestWaitingCannotRunOrLoseSource(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	ctx := context.Background()
	_, e = s.create(ctx, "", "local", "subs", sampleWorkflowSRT, &domain.Selection{Workflow: true}, 0)
	must(t, e)
	change := func(id int, action string) int {
		req := httptest.NewRequest("POST", fmt.Sprintf("http://localhost:8787/api/jobs/%d/%s", id, action), nil)
		req.Header.Set("X-YT-Marker", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, req)
		return w.Code
	}
	if change(1, "cancel") != 200 || change(1, "delete") != 400 {
		t.Fatal("source deleted")
	}
	if j, _ := s.take(ctx); j != nil {
		t.Fatal("dependency skipped")
	}
	if change(2, "delete") != 200 || change(1, "delete") != 200 {
		t.Fatal("failed to delete empty version")
	}
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcript_versions").Scan(&n))
	if n != 0 {
		t.Fatal("orphan version")
	}
}
