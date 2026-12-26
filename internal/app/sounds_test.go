package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/service/profile"
	"vodex/internal/service/sound"
)

func TestSoundRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := open(dir)
	must(t, err)
	ctx := t.Context()
	_, err = s.create(ctx, "abcdefghijk", "recording", "audio", "", &domain.Selection{ASR: "demo", Only: true}, 0)
	must(t, err)
	j, err := s.take(ctx)
	must(t, err)
	j.only = true
	j.track = &domain.AudioTrack{Model: sound.Model, Events: []domain.AudioEvent{{Kind: "laughter", Start: 2, End: 4, Score: 0.9}}}
	must(t, j.publish([]domain.Cue{{Start: 0, End: 1, Text: "Hello"}, {Start: 5, End: 6, Text: "World"}}, "demo"))
	s.cancel()
	must(t, s.Close())
	s, err = open(dir)
	must(t, err)
	defer s.Close()
	h := s.handler()
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/api/transcripts/1/"+path, nil))
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if !strings.Contains(get("audio-events"), "laughter") {
		t.Fatal("missing audio track")
	}
	for _, path := range []string{"captions.vtt", "lines"} {
		text := get(path)
		if strings.Contains(text, locale.Media.Laughter) || !strings.Contains(text, "Hello") {
			t.Fatal(path, text)
		}
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, locale.Media.Laughter) {
			t.Error("missing acoustic context")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"highlights":[{"from":1,"focus":2,"to":3,"title":"Reaction","summary":"Surprise","reason":"Funny"}]}`}}}})
	}))
	defer model.Close()
	s.useModelServer(model.URL, "")
	p := profile.Standard()
	p.Commands, p.Chapters = false, false
	_, err = s.RejudgeAsset(ctx, 1, &domain.Selection{Profile: &p, LLM: "demo", AI: true})
	must(t, err)
	j, err = s.take(ctx)
	must(t, err)
	defer s.cancel()
	must(t, j.process())
	if len(j.view.Markers) != 1 || j.view.Markers[0].At != 2 {
		t.Fatal(j.view.Markers)
	}
	files, err := filepath.Glob(filepath.Join(dir, "audio-events", "*.json.gz"))
	must(t, err)
	if len(files) != 1 {
		t.Fatal(files)
	}
	for _, id := range []int64{2, 1} {
		_, err = s.ChangeJob(ctx, id, "delete", "")
		must(t, err)
	}
	_, err = s.DeleteTranscript(ctx, 1)
	must(t, err)
	if _, err = os.Stat(files[0]); !os.IsNotExist(err) {
		t.Fatal("orphan track")
	}
}

func TestLiveSoundCheckpoints(t *testing.T) {
	s, err := open(t.TempDir())
	must(t, err)
	defer s.Close()
	j := &job{Service: s, detectSounds: true}
	for k := range 2 {
		at := float64(k * 20)
		must(t, s.files.SaveLiveSounds(3, k, []domain.AudioEvent{{Start: at, End: at + 1, Kind: "laughter"}}))
	}
	for _, count := range []int{1, 2, 1} {
		must(t, j.loadLiveSounds(3, count))
		if len(j.track.Events) != count {
			t.Fatal("uncommitted events or duplicates", j.track)
		}
	}
}

// Optional integration fixture: raw mono signed PCM16LE, 16 kHz, containing
// laughter. The mock ASR returns no text to isolate acoustic detection.
func TestLiveLaughterSample(t *testing.T) {
	path := os.Getenv("VODEX_LAUGHTER_SAMPLE")
	if path == "" {
		t.Skip("set VODEX_LAUGHTER_SAMPLE to a local laughter PCM fixture")
	}
	pcm, err := os.ReadFile(path)
	must(t, err)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"segments":[]}`)) }))
	defer mock.Close()
	s, err := open(t.TempDir())
	must(t, err)
	defer s.Close()
	s.useModelServer(mock.URL, "")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	id, err := s.create(ctx, "abcdefghijk", "test", "live", "", &domain.Selection{ASR: "demo"}, 0)
	must(t, err)
	j, err := s.takeLive(ctx)
	must(t, err)
	duration := int64(len(pcm) / 32)
	err = j.processLive(func(_ context.Context, _ string, ready func() error, send func(audioPiece) error) error {
		if err := ready(); err != nil {
			return err
		}
		for _, at := range []int64{1000, 1000 + duration + 3000} {
			if err := send(audioPiece{pcm, true, at}); err != nil {
				return err
			}
		}
		_, err := s.ChangeJob(ctx, id, "finish", "")
		return err
	})
	must(t, err)
	track, err := s.AudioEvents(ctx, 1)
	must(t, err)
	if track == nil || len(track.Events) < 2 || track.Events[0].Kind != "laughter" {
		t.Fatal(track)
	}
	half := len(track.Events) / 2
	want := track.Events[0].Start + float64(duration)/1000 + 3
	if track.Events[half].Start != want {
		t.Fatal("wrong offset after reconnect", track)
	}
}
