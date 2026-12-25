package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"yt-marker/internal/config"
	"yt-marker/internal/domain"
	"yt-marker/internal/provider/omlx"
	"yt-marker/internal/service/transcription"
)

func TestVADSample(t *testing.T) {
	path := os.Getenv("YT_MARKER_VAD_SAMPLE")
	if path == "" {
		t.Skip("set YT_MARKER_VAD_SAMPLE to a local recording")
	}
	ff := os.Getenv("YT_MARKER_FFMPEG")
	pcm, err := exec.Command(ff, "-nostdin", "-v", "error", "-i", path, "-t", "304", "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1").Output()
	must(t, err)
	spans, err := transcription.SpeechRanges(context.Background(), pcm)
	must(t, err)
	for _, s := range spans {
		t.Logf("%.3f – %.3f", float64(s.Start)/transcription.BytesPerSecond, float64(s.End)/transcription.BytesPerSecond)
	}

	if os.Getenv("YT_MARKER_VAD_JOB_TEST") == "1" {
		testVADJob(t, pcm, spans)
	}
	if dir := os.Getenv("YT_MARKER_OMLX_TEST_DIR"); dir != "" {
		cfg, err := config.Load(dir)
		must(t, err)
		if model := os.Getenv("YT_MARKER_VAD_MODEL"); model != "" {
			cfg.ASR = model
		}
		if os.Getenv("YT_MARKER_VAD_BASELINE") == "1" {
			spans = []transcription.Span{{Start: 0, End: min(30*transcription.BytesPerSecond, len(pcm))}}
			t.Log("Control: first 30s without VAD")
		}
		rows, err := transcription.TranscribeSpans(pcm, spans, func(_ int, wav []byte) ([]domain.Cue, error) {
			return omlx.New(cfg.Base, cfg.Key).Transcribe(context.Background(), cfg.ASR, wav)
		})
		must(t, err)
		t.Logf("ASR returned %d cues", len(rows))
		for i, q := range rows {
			if i < 18 {
				t.Logf("%.2f %.2f %s", q.Start, q.End, q.Text)
			}
		}
	}
}

// Exercise the full queued archive path using a local sample and a mock
// recognizer. Verify the submitted byte count and absolute stored timestamps.
func testVADJob(t *testing.T, pcm []byte, spans []transcription.Span) {
	if len(spans) == 0 || spans[0].Start < transcription.BytesPerSecond {
		t.Fatal("choose a sample with an initial non-speech gap and speech")
	}
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil || i >= len(spans) || len(data) != 44+spans[i].End-spans[i].Start {
			t.Error("unexpected audio length", len(data))
		}
		io.WriteString(w, `{"segments":[{"start":0.1,"end":0.5,"text":"test","words":[{"word":"test","start":0.2}]}]}`)
	}))
	defer api.Close()
	s, err := open(t.TempDir())
	must(t, err)
	defer s.db.Close()
	s.useModelServer(api.URL, "")
	ctx := context.Background()
	id, err := s.create(ctx, "abcdefghijk", "vad-test", "audio", "", &domain.Selection{Only: true, Workflow: true, ASR: "whisper-test"}, 0)
	must(t, err)
	j, err := s.take(ctx)
	must(t, err)
	defer s.cancel()
	must(t, os.MkdirAll(s.files.JobDir(id), 0700))
	must(t, os.WriteFile(filepath.Join(s.files.JobDir(id), "audio"), transcription.WAV(pcm), 0600))
	must(t, j.setDuration(min(300., float64(len(pcm))/transcription.BytesPerSecond)))
	must(t, j.process())
	var fingerprint string
	must(t, s.db.QueryRow("SELECT fingerprint FROM transcripts").Scan(&fingerprint))
	rows, err := s.files.Read(fingerprint)
	must(t, err)
	offset := float64(spans[0].Start) / transcription.BytesPerSecond
	if int(calls.Load()) != len(spans) || len(rows) == 0 || rows[0].Start != offset+.1 || len(rows[0].Words) != 1 || rows[0].Words[0].Start != offset+.2 {
		t.Fatal(calls.Load(), rows)
	}
	t.Logf("stored first cue at %.3f, first word at %.3f", rows[0].Start, rows[0].Words[0].Start)
}
