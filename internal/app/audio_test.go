package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"yt-marker/internal/domain"
	"yt-marker/internal/provider"
)

func TestRecordingLifetime(t *testing.T) {
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	if s.cfg.RetainAudio != 1 {
		t.Fatal("expected one recent recording")
	}
	post := func(path, body string) string {
		r := httptest.NewRequest("POST", "http://localhost:8787/api/"+path, strings.NewReader(body))
		r.Header.Set("X-YT-Marker", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	seed := func(pinned bool) string {
		id, err := s.create(context.Background(), "abcdefghijk", "sample", "audio", "", &domain.Selection{ASR: "one"}, 0)
		must(t, err)
		j := job{Service: s, id: id, ctx: context.Background(), keepAudio: pinned}
		must(t, j.setDuration(10.5))
		must(t, os.Mkdir(s.files.JobDir(id), 0700))
		path := filepath.Join(s.files.JobDir(id), "audio")
		must(t, os.WriteFile(path, []byte("fixture"), 0600))
		must(t, j.keepRecording(path))
		sid := strconv.FormatInt(id, 10)
		post("jobs/"+sid+"/cancel", "{}")
		post("jobs/"+sid+"/delete", "{}")
		return sid
	}
	seed(true)
	src := seed(false)
	var id int64
	must(t, json.Unmarshal([]byte(post("audio/"+src+"/transcribe", `{"asr":"two"}`)), &id))
	seed(false)
	check := func(n int) {
		a, err := s.AudioLibrary(context.Background())
		must(t, err)
		list := a["items"].([]domain.Recording)
		if len(list) != n || !list[n-1].Pinned {
			t.Fatal(list)
		}
	}
	check(2)
	if _, err := os.Stat(s.audioPath(2)); !os.IsNotExist(err) {
		t.Fatal("old library link not removed")
	}
	b, err := os.ReadFile(filepath.Join(s.files.JobDir(id), "audio"))
	must(t, err)
	if string(b) != "fixture" {
		t.Fatal("queued job lost audio")
	}
	j, err := s.take(context.Background())
	must(t, err)
	var m domain.Selection
	err = j.models(&m)
	must(t, err)
	var d float64
	d, err = j.queries.JobDuration(j.ctx, j.id)
	must(t, err)
	if m.ASR != "two" || !m.Only || d != 10.5 || j.mode != "retranscribe" {
		t.Fatal(m, d)
	}
	s.cancel()
	must(t, os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"retainAudio":0}`), 0600))
	check(2)
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	defer s.db.Close()
	check(1)
	seed(false)
	check(1)
	post("audio/1/delete", "{}")
	if _, err := os.Stat(s.audioPath(1)); !os.IsNotExist(err) {
		t.Fatal("not deleted")
	}
}

func TestRetryBudget(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	_, e = s.create(context.Background(), "abcdefghijk", "test", "audio", "", &domain.Selection{ASR: "test"}, 0)
	must(t, e)
	j, e := s.take(context.Background())
	must(t, e)
	defer s.cancel()
	s.retryDelays = []time.Duration{0, 0, 0}
	for _, phase := range []string{"transcribe", "judge"} {
		for _, failures := range []int{1, 3, 4} {
			n := 0
			err := j.infer(phase, "unit", func() error {
				n++
				if n <= failures {
					return provider.Retryable(errors.New("timeout"))
				}
				return nil
			})
			if (err != nil) != (failures == 4) || n != min(4, failures+1) {
				t.Fatal(phase, n, err)
			}
			var info retryState
			info, e = j.retryState(phase)
			must(t, e)
			if info.Count != min(3, failures) || info.Recovered != (err == nil) || info.Next != 0 {
				t.Fatal(info)
			}
		}
	}
	n := 0
	e = j.infer("judge", "new", func() error { n++; return errors.New("auth") })
	if n != 1 || e == nil {
		t.Fatal(n, e)
	}
	s.retryDelays = []time.Duration{time.Hour}
	ctx, cancel := context.WithTimeout(j.ctx, 100*time.Millisecond)
	defer cancel()
	j.ctx = ctx
	e = j.infer("judge", "cancel", func() error { return provider.Retryable(errors.New("timeout")) })
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}
