package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/service/analysis"
	"yt-marker/internal/service/profile"
)

func TestLiveIncrementalResumeAndTail(t *testing.T) {
	p, err := profile.Factory()
	must(t, err)
	clip := p.Rules[0].Name
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("bad request")
			return
		}
		var msg struct {
			First, Last int
			Lines       [][]any
		}
		if json.Unmarshal([]byte(req.Messages[1].Content), &msg) != nil {
			t.Error("invalid window")
			return
		}
		n := int(calls.Add(1))
		if n <= 3 && (msg.First != 1 || msg.Last != 2 || len(msg.Lines) != 3) {
			t.Errorf("after must supply context only: %+v", msg)
		}
		prompt := req.Messages[0].Content
		var raw string
		switch {
		case strings.Contains(prompt, `"chapters"`):
			if n == 1 {
				raw = `{"chapters":[{"from":1,"title":"Intro","summary":"Story"}]}`
			} else {
				raw = "[]"
			}
		case strings.Contains(prompt, `"events"`):
			if n <= 3 {
				raw = `{"events":[{"tags":["` + clip + `"],"summary":"Clip","from":2,"focus":3,"to":3}]}`
			} else if n <= 6 {
				if msg.Lines[1][1] != "Clip this please" {
					t.Error(msg)
				}
				raw = `{"events":[{"tags":["` + clip + `"],"summary":"Clip","from":1,"focus":2,"to":2}]}`
			} else {
				raw = "[]"
			}
		case strings.Contains(prompt, `"highlights"`):
			raw = "[]"
		default:
			t.Error("unexpected analysis")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
	}))
	defer model.Close()
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	defer func() { s.db.Close() }()
	ctx := context.Background()
	opts := domain.Selection{LiveMinutes: 10, ASR: "demo", AI: true, LLM: "demo", Profile: &p}
	_, e = s.create(ctx, "abcdefghijk", "test", "live", "", &opts, 0)
	must(t, e)
	src, e := s.takeLive(ctx)
	must(t, e)
	c := []domain.Cue{{Start: 1, End: 3, Text: "Intro"}, {Start: 590, End: 599, Text: "Surprise"}, {Start: 605, End: 610, Text: "Clip this please"}}
	src.view = domain.Timeline{LiveChunks: 1, Duration: 719, Lines: 3, Source: locale.Live.Source}
	must(t, src.files.SaveLive(src.id, 0, c))
	save := func(duration float64) {
		src.view.Duration = duration
		src.view.LiveThrough = analysis.LiveBoundary(src.view, 10, 2, c)
		must(t, src.SaveProgress())
	}
	claim := func(kind int) (*job, error) { return s.claim(ctx, &s.lanes[kind], kind) }
	idle := func() {
		if _, e := claim(liveAnalysisLane); !errors.Is(e, sql.ErrNoRows) {
			t.Fatalf("premature or repeated claim: %v", e)
		}
	}
	run := func() *job {
		s.useModelServer(model.URL, "")
		j, e := claim(liveAnalysisLane)
		must(t, e)
		defer s.lanes[liveAnalysisLane].cancel()
		if j.vid != "" || j.id != 2 {
			t.Fatal("wrong live reference")
		}
		must(t, j.process())
		return j
	}
	save(719)
	idle()
	save(720)
	if _, e := claim(analysisLane); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("wrong lane", e)
	}
	j := run()
	if calls.Load() != 3 || j.view.LiveThrough != 600 || len(j.view.Markers) != 1 || j.view.Sections["commands"].State != "waiting" {
		t.Fatal(calls.Load(), j.view)
	}
	idle()
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	src, e = s.takeLive(ctx)
	must(t, e)
	src.view, e = src.Timeline(ctx, src.id)
	must(t, e)
	idle()
	more := []domain.Cue{{Start: 1195, End: 1199, Text: "Follow-up"}, {Start: 1201, End: 1205, Text: "Ending"}}
	must(t, src.files.SaveLive(src.id, 1, more))
	c = append(c, more...)
	src.view.LiveChunks = 2
	save(1320)
	j = run()
	if calls.Load() != 6 || j.view.LiveThrough != 1200 || len(j.view.Markers) != 2 || j.view.Markers[1].At != 605 {
		t.Fatal(calls.Load(), j.view)
	}
	idle()
	// Publication while the judge is still running must not lose the tail.
	_, e = s.db.Exec("update jobs set state='running' where id=2")
	must(t, e)
	must(t, src.publish(c, locale.Live.Source))
	j.ctx = ctx
	must(t, j.waitForLive())
	j = run()
	if calls.Load() != 9 || len(j.view.Markers) != 2 || j.view.Markers[0].Excerpt.End != 1320 {
		t.Fatal(calls.Load(), j.view)
	}
	for _, sec := range j.view.Sections {
		if sec.Ready != 3 || sec.State != "done" {
			t.Fatal(sec)
		}
	}
	var state string
	must(t, s.db.QueryRow("select state from jobs where id=2").Scan(&state))
	if state != "done" {
		t.Fatal(state)
	}
	idle()
}

func TestParallelClaimsAndCancel(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, e = s.db.Exec(`INSERT INTO jobs(id,mode,vid,models) VALUES(1,'audio','','null'),(2,'rejudge','','null'),(3,'rejudge','','{"liveMinutes":10}')`)
	must(t, e)
	jobs := make([]*job, laneCount)
	for i := range s.lanes {
		jobs[i], e = s.claim(ctx, &s.lanes[i], i)
		must(t, e)
		if jobs[i].id != int64(i+1) {
			t.Fatal(i, jobs[i].id)
		}
	}
	_, e = s.ChangeJob(ctx, 2, "cancel", "")
	must(t, e)
	if jobs[0].ctx.Err() != nil || jobs[1].ctx.Err() == nil || jobs[2].ctx.Err() != nil {
		t.Fatal("cancel reached wrong lane")
	}
	for _, busy := range []bool{true, false} {
		s.liveASR.Store(busy)
		if !busy {
			s.judgeSlot <- struct{}{}
		}
		short, stop := context.WithTimeout(ctx, 25*time.Millisecond)
		jobs[2].ctx = short
		e := jobs[2].scheduledRequest("judge", func() error { return fmt.Errorf("entered busy inference") })
		stop()
		if !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
		if !busy {
			<-s.judgeSlot
		}
	}
}

// A stalled archive judgment must not prevent transcription of the next
// source. The second judgment may start only after its transcript is linked.
func TestParallelWorkflow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return
			}
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"[]"}}]}`)
	}))
	defer model.Close()
	s, err := open(t.TempDir())
	must(t, err)
	defer s.db.Close()
	s.useModelServer(model.URL, "")
	var workers sync.WaitGroup
	for i := range s.lanes {
		workers.Go(func() { s.worker(ctx, i) })
	}
	defer func() { cancel(); workers.Wait() }()
	add := func(title string) int64 {
		p := profile.Standard()
		p.Commands, p.Chapters = false, false
		id, err := s.create(ctx, "", title, "subs", sampleWorkflowSRT, &domain.Selection{AI: true, LLM: "demo", Profile: &p}, 0)
		must(t, err)
		return id
	}
	wait := func(id int64, state string) {
		for {
			var got string
			must(t, s.db.QueryRow("select state from jobs where id=?", id).Scan(&got))
			if got == state {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("job %d stayed %s, expected %s", id, got, state)
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	first := add("First transcript")
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("first analysis never started")
	}
	next := add("Second transcript")
	wait(next, "done")
	wait(first+1, "running")
	wait(next+1, "queued")
	close(release)
	wait(first+1, "done")
	wait(next+1, "done")
}

func TestVisibleResultsDuringLiveWait(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	_, e = s.db.Exec(`INSERT INTO jobs(id,vid,title,mode,state) VALUES(1,'','live','rejudge','waiting')`)
	must(t, e)
	j := job{id: 1, ctx: context.Background(), Service: s}
	v := domain.Timeline{Sections: map[string]*domain.SectionState{"chapter": {State: "waiting", Ready: 1, Total: 1}}, Markers: []domain.Marker{{Type: "chapter"}, {Type: "chapter"}, {Type: "highlight"}, {Type: "rule"}}}
	read := func(path string, dst any) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/jobs"+path, nil))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		must(t, json.Unmarshal(w.Body.Bytes(), dst))
	}
	check := func(n int) {
		t.Helper()
		var jobs []struct {
			Count        int
			MarkerCounts map[string]int
		}
		read("", &jobs)
		var result []domain.Marker
		read("/1", &result)
		if jobs[0].Count != n || len(result) != n {
			t.Fatalf("jobs=%+v returned=%d want=%d", jobs, len(result), n)
		}
		if n == 4 {
			counts := jobs[0].MarkerCounts
			if counts["chapter"] != 2 || counts["highlight"] != 1 || counts["commands"] != 1 {
				t.Fatal(counts)
			}
		}
	}
	check(0)
	j.view = v
	must(t, j.SaveProgress())
	check(4)
	_, e = s.db.Exec("UPDATE jobs SET state='running' WHERE id=1")
	must(t, e)
	check(4)
	// A final result may differ from the preview.
	must(t, j.complete("done", []domain.Marker{{Type: "highlight"}}))
	check(1)
	// Legacy keyword previews are not verified results.
	v.Sections = nil
	v.Markers = []domain.Marker{{Type: "review", Pending: true}}
	j.view = v
	must(t, j.SaveProgress())
	_, e = s.db.Exec(`UPDATE jobs SET state='running' WHERE id=1`)
	must(t, e)
	check(0)
}
