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
	"testing"

	"vodex/internal/api"
	"vodex/internal/auth"
	"vodex/internal/domain"
)

// Exercise real HTTP handlers, queue claims, captions, analysis and rendering.
// Only the downloader and inference server are fixtures.
func TestAutomaticTask(t *testing.T) {
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "node"), []byte("#!/bin/sh\nexit 0\n"), 0700))
	must(t, os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(`#!/bin/sh
while [ "$#" -gt 0 ]; do
 case "$1" in
 --dump-single-json)
   echo '{"title":"Test stream","subtitles":{"zh":[{"url":"fixture"}]}}'
   exit 0;;
 -o)
   printf 'WEBVTT\n\n00:01.000 --> 00:05.000\nA viewer takes over\n' > "${2%/*}/source.zh.vtt"
   exit 0;;
 esac
 shift
done
exit 1
`), 0700))
	t.Setenv("PATH", bin)
	mac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) < 2 || req.Model != "test-llm" {
			t.Error("bad model request")
			w.WriteHeader(400)
			return
		}
		system := req.Messages[0].Content
		var raw string
		switch {
		case strings.Contains(system, `"chapters"`):
			raw = `{"chapters":[{"title":"Host change","summary":"Viewer host","from":1}]}`
		case strings.Contains(system, `"events"`):
			raw = `{"events":[]}`
		case strings.Contains(system, `"highlights"`):
			raw = `{"highlights":[]}`
		default:
			t.Error("unexpected system prompt")
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
	}))
	defer mac.Close()
	dir := t.TempDir()
	s, err := open(dir)
	must(t, err)
	defer func() { s.db.Close() }()
	s.useModelServer(mac.URL+"/v1", "")
	s.cfg.LLM = "test-llm"
	must(t, auth.SavePassword(dir, []byte("sample")))
	key, err := auth.GenerateTaskKey(dir)
	must(t, err)
	handler := func() http.Handler {
		creds, err := auth.Load(dir)
		must(t, err)
		return api.New(s, s.cfg, creds)
	}
	h := handler()
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("X-Vodex", "1")
		if strings.HasPrefix(path, "/api/jobs/") {
			r.SetBasicAuth("admin", "sample")
		} else {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		if method == "POST" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %.400s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	const base = "/api/tasks"
	spec := call("GET", "/api/openapi.json", "", 200).Body.String()
	for _, key := range []string{"X-Vodex", "vodex Tasks", "/api/tasks/{id}/guide.html", "taskId", "analysisId", "htmlUrl", "text/html"} {
		if !strings.Contains(spec, key) {
			t.Errorf("missing %s in spec", key)
		}
	}
	call("POST", base, `{"url":"https://example.org/abcdefghijk"}`, 400)
	call("POST", base, `{"url":"https://youtu.be/abcdefghijk","mode":"live"}`, 422)
	call("GET", base+"/999", "", 404)
	submitted := call("POST", base, `{"url":"https://youtu.be/abcdefghijk"}`, 202)
	type status struct {
		domain.Task
		StatusURL, HTMLURL string
	}
	decode := func(w *httptest.ResponseRecorder) status {
		var result status
		must(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	initial := decode(submitted)
	url := initial.StatusURL
	if initial.TaskID != 1 || initial.AnalysisID != 2 || url != base+"/1" || submitted.Header().Get("Location") != url || initial.Phase != "transcription" || initial.State != "queued" || initial.HTMLURL != "" {
		t.Fatal(initial, submitted.Header())
	}
	call("GET", url+"/guide.html", "", 409)
	ctx := context.Background()
	run := func(id int64) {
		t.Helper()
		j, err := s.take(ctx)
		must(t, err)
		defer s.cancel()
		if j.id != id {
			t.Fatal(j.id)
		}
		must(t, j.process())
	}
	run(initial.TaskID)
	if got := decode(call("GET", url, "", 200)); got.Phase != "analysis" || got.State != "queued" || got.HTMLURL != "" {
		t.Fatal(got)
	}
	must(t, s.db.Close())
	s, err = open(dir)
	must(t, err)
	s.useModelServer(mac.URL+"/v1", "")
	h = handler()
	run(initial.AnalysisID)
	finished := decode(call("GET", url, "", 200))
	if finished.State != "done" || finished.EventCount != 1 || finished.Progress != 100 || finished.HTMLURL != url+"/guide.html" {
		t.Fatal(finished)
	}
	call("POST", fmt.Sprintf("/api/jobs/%d/rejudge", finished.AnalysisID), `{"models":{"ai":false}}`, 200)
	run(3)
	html := call("GET", finished.HTMLURL, "", 200)
	if !strings.Contains(html.Body.String(), "Host change") || !strings.Contains(html.Body.String(), "https://youtu.be/abcdefghijk") || !strings.HasPrefix(html.Header().Get("Content-Type"), "text/html") || !strings.Contains(html.Header().Get("Content-Disposition"), "vodex-A2.html") || !strings.Contains(html.Header().Get("Content-Security-Policy"), "sha256-") {
		t.Fatalf("invalid download: %v %.200s", html.Header(), html.Body.String())
	}
	call("POST", "/api/jobs/2/delete", "{}", 200)
	if got := decode(call("GET", url, "", 200)); got.State != "failed" || got.HTMLURL != "" {
		t.Fatal(got)
	}
	call("GET", url+"/guide.html", "", 409)
}
