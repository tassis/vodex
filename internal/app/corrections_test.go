package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestCorrectionVersions(t *testing.T) {
	dir := t.TempDir()
	s, err := open(dir)
	must(t, err)
	defer func() { s.db.Close() }()
	ctx := context.Background()
	_, err = s.create(ctx, "", "test", "subs", strings.ReplaceAll(sampleWorkflowSRT, "Save this bit", "Jon"), nil, 0)
	must(t, err)
	j, err := s.take(ctx)
	must(t, err)
	must(t, j.process())
	s.cancel()
	j.ctx = ctx
	j.view.Markers = []domain.Marker{{Type: "chapter", Title: "Jon", Summary: "Jon", Text: "Jon"}}
	must(t, j.SaveProgress())
	call := func(path, body string) string {
		t.Helper()
		req := httptest.NewRequest("POST", "http://localhost/api/jobs/"+path, strings.NewReader(body))
		req.Header.Set("X-YT-Marker", "1")
		rec := httptest.NewRecorder()
		s.handler().ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatal(path, rec.Body.String())
		}
		return strings.TrimSpace(rec.Body.String())
	}
	call("1/final", "{}")
	turn := call("1/corrections", `{"replacements":[{"from":"Jon","to":"John"}]}`)
	for range 2 {
		if call("1/chat/"+turn, `{"action":"apply"}`) != "2" {
			t.Fatal("not idempotent")
		}
	}
	check := func(id int) {
		t.Helper()
		list, err := s.Jobs(context.Background())
		must(t, err)
		data, err := json.Marshal(list)
		must(t, err)
		var jobs []struct {
			ID    int
			Final bool
		}
		must(t, json.Unmarshal(data, &jobs))
		if len(jobs) != 2 {
			t.Fatal(jobs)
		}
		for _, j := range jobs {
			if j.Final != (id == j.ID) {
				t.Fatal(jobs)
			}
		}
	}
	check(1)
	call("2/final", "{}")
	check(2)
	must(t, s.db.Close())
	s, err = open(dir)
	must(t, err)
	check(2)
	files, err := os.ReadDir(filepath.Join(dir, "transcripts"))
	must(t, err)
	if len(files) != 1 {
		t.Fatal("chat revision copied the transcript")
	}
	c, err := s.Page(ctx, 2, 0)
	must(t, err)
	if len(c) != 1 || c[0].Text != "Jon" {
		t.Fatal(c)
	}
	var title, text, orig string
	must(t, s.db.QueryRow(`SELECT json_extract(data,'$.title'),json_extract(data,'$.text'),(SELECT json_extract(data,'$.title') FROM events WHERE job=1) FROM events WHERE job=2`).Scan(&title, &text, &orig))
	if title != "John" || text != "Jon" || orig != "Jon" {
		t.Fatal(title, text, orig)
	}
	call("2/unfinal", "{}")
	check(0)
}
