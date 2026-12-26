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

	"vodex/internal/api"
	"vodex/internal/config"
	"vodex/internal/domain"
	"vodex/internal/media"
	"vodex/internal/provider/omlx"
	"vodex/internal/provider/youtube"
	"vodex/internal/service/chat"
	"vodex/internal/testutil"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func TestRestart(t *testing.T) {
	ff := requireFFmpeg(t)
	dir := t.TempDir()
	var asr, ai atomic.Int32
	mac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer demo" {
			t.Error("missing auth")
		}
		switch r.URL.Path {
		case "/v1/audio/transcriptions":
			file, _, err := r.FormFile("file")
			if err != nil || r.FormValue("word_timestamps") != "true" {
				t.Error("invalid multipart")
				w.WriteHeader(400)
				return
			}
			file.Close()
			n := asr.Add(1)
			if n >= 2 && n <= 5 {
				w.WriteHeader(503)
				return
			}
			fmt.Fprint(w, `{"segments":[{"start":5,"end":6,"text":"a short","words":[{"word":"a","start":5},{"word":"short","start":5.2}]}]}`)
		case "/v1/chat/completions":
			if n := ai.Add(1); n >= 2 && n <= 5 {
				w.WriteHeader(500)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"type\":\"clip\",\"summary\":\"Sample description\",\"from\":1,\"to\":1}"}}]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer mac.Close()
	ctx := context.Background()
	reopen := func() *Service {
		s, e := open(dir)
		must(t, e)
		s.cfg.DisableVAD = true // Silent fixture exercises ASR retries and timing.
		s.cfg.AI = true
		s.useModelServer(mac.URL+"/v1", "demo")
		s.retryDelays = []time.Duration{0, 0, 0}
		return s
	}
	s := reopen()
	_, e := s.create(ctx, "abcdefghijk", "original", "audio", "", nil, 0)
	must(t, e)
	j, e := s.take(ctx)
	must(t, e)
	must(t, j.setDuration(310))
	must(t, os.MkdirAll(s.files.JobDir(1), 0700))
	// Silent media fixture with two chunks; no network or physical audio input.
	_, e = media.Run(ctx, time.Minute, ff, "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono", "-t", "310", "-f", "wav", filepath.Join(s.files.JobDir(1), "audio"))
	must(t, e)
	if e = j.process(); e == nil || !strings.Contains(e.Error(), "503") {
		t.Fatalf("expected ASR interruption, got %v", e)
	}
	checkView := func(wantReady, wantReviewed int) {
		t.Helper()
		var partial domain.Timeline
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8787/api/jobs/1/timeline", nil))
		must(t, json.Unmarshal(w.Body.Bytes(), &partial))
		if partial.AudioSeconds != min(float64(wantReady*300), 310) || partial.WorkSeconds <= 0 {
			t.Fatal("missing timing", partial)
		}
		if partial.Ready != wantReady || partial.Reviewed != wantReviewed || len(partial.Markers) != wantReady {
			t.Fatal("incorrect partial view", w.Body.String())
		}
		for i, m := range partial.Markers {
			if m.Pending != (i >= wantReviewed) {
				t.Fatal("incorrect classification status", m)
			}
		}
	}
	checkView(1, 0)
	for i, want := range []int{200, 400} {
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, httptest.NewRequest("GET", fmt.Sprintf("http://localhost:8787/api/jobs/1/segments/%d", i), nil))
		if w.Code != want || i == 0 && !strings.Contains(w.Body.String(), "a short") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	s.cancel()
	must(t, s.db.Close())
	s = reopen()
	j, e = s.take(ctx)
	must(t, e)
	if e = j.process(); e == nil || !strings.Contains(e.Error(), "500") {
		t.Fatalf("expected AI interruption, got %v", e)
	}
	checkView(2, 1)
	s.cancel()
	must(t, s.db.Close())
	s = reopen()
	defer s.db.Close()
	j, e = s.take(ctx)
	must(t, e)
	defer s.cancel()
	must(t, j.process())
	checkView(2, 2)
	if asr.Load() != 6 || ai.Load() != 6 {
		t.Fatalf("unnecessary retries: ASR %d AI %d", asr.Load(), ai.Load())
	}
	var raw string
	must(t, s.db.QueryRow("SELECT json_group_array(json(data)) FROM (SELECT data FROM events JOIN jobs ON job=id WHERE state='done' ORDER BY ordinal)").Scan(&raw))
	var rows []domain.Marker
	must(t, json.Unmarshal([]byte(raw), &rows))
	if len(rows) != 2 || rows[1].At != 301.2 || !rows[1].Precise {
		t.Fatal(raw)
	}
	for _, m := range rows {
		if m.Type != "clip" || m.Summary != "Sample description" || m.Excerpt == nil || m.Excerpt.Start >= m.At {
			t.Fatal("missing persisted context decision", m)
		}
	}
	if _, e = os.Stat(s.files.JobDir(1)); !os.IsNotExist(e) {
		t.Fatal("temporary media retained")
	}
	req := httptest.NewRequest("POST", "http://localhost:8787/api/jobs/1/rejudge", nil)
	req.Header.Set("X-Vodex", "1")
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, req)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "2" {
		t.Fatal(w.Body.String())
	}
	s.cfg.AI = false
	next, e := s.take(ctx)
	must(t, e)
	defer s.cancel()
	must(t, next.process())
	if len(next.view.Markers) != 2 || !next.view.Markers[1].Precise || asr.Load() != 6 {
		t.Fatal("lost transcript or unexpected new ASR request")
	}
}

func TestRate(t *testing.T) {
	v := domain.Timeline{Duration: 310}
	v.Measure(0, 30)
	v.Measure(1, 1)
	if v.AudioSeconds/v.WorkSeconds != 10 {
		t.Fatal(v)
	}
}

func TestTranscriptLibrary(t *testing.T) {
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	ctx := context.Background()
	id, e := s.create(ctx, "", "sample", "subs", "1\n00:00:05,000 --> 00:00:06,000\nMake this a short", &domain.Selection{Only: true, AI: true, LLM: "ignored"}, 0)
	must(t, e)
	j, e := s.take(ctx)
	must(t, e)
	must(t, j.process())
	s.cancel()
	if len(j.view.Markers) != 0 || j.view.Lines != 1 {
		t.Fatal(j.view)
	}
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	defer s.db.Close()
	req := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8787/api/"+path, strings.NewReader(body))
		r.Header.Set("X-Vodex", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	if w := req("GET", "transcripts/1/captions.vtt", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "00:00:05.000") {
		t.Fatal(w.Body.String())
	}
	if w := req("POST", "transcripts/1/delete", "{}"); w.Code != 400 {
		t.Fatal("deleted linked transcript")
	}
	if w := req("POST", fmt.Sprintf("jobs/%d/delete", id), "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := req("GET", "transcripts/1/lines", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `[{"start":5,"text":"Make this a short"}]` {
		t.Fatal(w.Body.String())
	}
	if w := req("POST", "transcripts/1/judge", `{"models":{"ai":false}}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	j, e = s.take(ctx)
	must(t, e)
	must(t, j.process())
	s.cancel()
	if len(j.view.Markers) != 1 || j.view.Markers[0].At != 5 {
		t.Fatal(j.view)
	}
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcripts").Scan(&n))
	if n != 1 {
		t.Fatal(n)
	}
	if w := req("POST", "jobs/2/delete", "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := req("POST", "transcripts/1/delete", "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestTaskModels(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	h := s.handler()
	for _, raw := range []string{
		`{"url":"https://youtu.be/abcdefghijk","mode":"audio","models":{"llm":"qwen4","asr":"whisper","ai":true}}`,
		`{"url":"https://youtu.be/abcdefghijl","mode":"subs","models":{"llm":"inkling","asr":"unused","ai":true}}`,
	} {
		r := httptest.NewRequest("POST", "http://localhost:8787/api/jobs", strings.NewReader(raw))
		r.Header.Set("X-Vodex", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	s.cfg.LLM = "new-default"
	rows, e := s.Jobs(context.Background())
	must(t, e)
	data, e := json.Marshal(rows)
	must(t, e)
	var saved []struct{ Models domain.Selection }
	must(t, json.Unmarshal(data, &saved))
	if len(saved) != 2 || saved[0].Models != (domain.Selection{Engine: currentEngine, LLM: "inkling", AI: true, Before: 3, After: 2}) || saved[1].Models != (domain.Selection{DetectSounds: true, VAD: true, Engine: currentEngine, ASR: "whisper", LLM: "qwen4", AI: true, Before: 3, After: 2}) {
		t.Fatal(string(data))
	}
}

func TestAPI(t *testing.T) {
	var sample struct {
		Job      json.RawMessage
		Excluded string
	}
	testutil.LoadJSON(t, "requests.json", &sample)

	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	h := s.handler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:8787"+path, strings.NewReader(body))
		r.Header.Set("X-Vodex", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/", ""); !strings.Contains(w.Body.String(), "/assets/") {
		t.Fatal("missing frontend")
	}
	if w := call("POST", "/api/config", `{"base":"http://localhost:8000","key":"test-secret"}`); w.Code != http.StatusMethodNotAllowed || strings.Contains(w.Body.String(), "test-secret") {
		t.Fatal(w.Body.String())
	}
	raw := string(sample.Job)
	if w := call("POST", "/api/jobs", raw); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, action := range []string{"cancel", "retry"} {
		if w := call("POST", "/api/jobs/1/"+action, ""); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	j, e := s.take(context.Background())
	must(t, e)
	defer s.cancel()
	must(t, j.process())
	if w := call("GET", "/api/jobs/1", ""); !strings.Contains(w.Body.String(), `"type":"mark"`) || strings.Contains(w.Body.String(), sample.Excluded) {
		t.Fatal(w.Body.String())
	}
}

// Single-step the oldest ready job across lanes for deterministic workflow tests.
func (s *Service) take(ctx context.Context) (*job, error) { return s.claim(ctx, &s.lanes[0], -1) }

func (s *Service) cancel() { s.lanes[0].cancel() }

func open(dir string) (*Service, error) {
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, err
	}
	return Open(dir, cfg.Settings, omlx.New(cfg.Base, cfg.Key), youtube.Source{Tools: media.NewTools(dir, cfg.Settings)})
}

func (s *Service) handler() http.Handler { return api.New(s, s.cfg, nil) }

func (s *Service) useModelServer(base, key string) {
	s.cfg.Base = base
	s.backend = omlx.New(base, key)
	s.Editor = chat.New(s.db, s.files, s.backend, s.retryDelays)
}

func (s *Service) useTestConfig(t *testing.T, dir string) {
	t.Helper()
	cfg, err := config.Load(dir)
	must(t, err)
	s.cfg = cfg.Settings
	s.useModelServer(cfg.Base, cfg.Key)
}
