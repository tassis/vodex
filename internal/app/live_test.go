package app

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/media"
	"yt-marker/internal/provider"
)

func TestLiveReconnect(t *testing.T) {
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.FormValue("model") != "whisper-test" {
			t.Error("wrong ASR request")
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		wav, _ := io.ReadAll(f)
		if string(wav[:4]) != "RIFF" || binary.LittleEndian.Uint32(wav[40:]) != 32000*4 {
			t.Error("invalid WAV header")
		}
		fmt.Fprintf(w, `{"segments":[{"start":0.5,"end":2,"text":"line%d"}]}`, calls.Add(1))
	}))
	defer api.Close()
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	s.cfg.DisableVAD = true // Silent fixture exercises ASR retries and timing.
	s.useModelServer(api.URL+"/v1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	request := func(path, body string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://localhost:8787/api/jobs"+path, strings.NewReader(body))
		r.Header.Set("X-YT-Marker", "1")
		s.handler().ServeHTTP(w, r)
		return w.Code
	}
	const body = `{"mode":"live","url":"https://youtu.be/abcdefghijk","models":{"asr":"whisper-test","ai":true,"llm":"qwen4","discover":true}}`
	if request("", body) != 200 || request("", body) != 400 {
		t.Fatal("live admission")
	}
	if _, err := s.take(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("archive took live task", err)
	}
	j, e := s.takeLive(ctx)
	must(t, e)
	if request("/1/resume-live", `{"url":"https://youtu.be/ABCDEFGHIJK"}`) != 400 {
		t.Fatal("switch without disconnect")
	}
	var n int
	start := time.Now().UnixMilli() - 17000
	read := func(c context.Context, vid string, ready func() error, send func(audioPiece) error) error {
		n++
		switch n {
		case 1, 2:
			if vid != "abcdefghijk" {
				return errors.New("wrong video")
			}
			if err := ready(); err != nil {
				return err
			}
			if err := send(audioPiece{make([]byte, 32000*4), true, start + int64((n-1)*7000)}); err != nil {
				return err
			}
			return provider.ErrDisconnected
		case 3:
			if request("/1/resume-live", `{"url":"https://www.youtube.com/live/ABCDEFGHIJK"}`) != 200 {
				return errors.New("URL replacement failed")
			}
			<-c.Done()
			return c.Err()
		case 4:
			if vid != "ABCDEFGHIJK" {
				return errors.New("new URL not selected")
			}
			if err := ready(); err != nil {
				return err
			}
			if request("/1/finish", "{}") != 200 {
				return errors.New("stop failed")
			}
			<-c.Done()
			return send(audioPiece{make([]byte, 32000*4), true, start + 13000})
		}
		return errors.New("unexpected new read")
	}
	must(t, j.processLive(read))
	if calls.Load() != 3 || n != 4 || j.view.LiveChunks != 3 || len(j.view.LiveGaps) != 2 || j.view.Duration != 17 {
		t.Fatal(calls.Load(), n, j.view)
	}
	var vid, state, data string
	must(t, s.db.QueryRow("select t.vid,j.state,t.fingerprint from jobs j join job_sources jt on jt.job=j.id join transcripts t on t.id=jt.asset").Scan(&vid, &state, &data))
	c, err := s.files.Read(data)
	must(t, err)
	if state != "done" || vid != "" || len(c) != 5 || c[4].Start != 13.5 || c[4].Text != "line3" || c[1].Text != fmt.Sprintf(locale.Live.Gap, 3.0) {
		t.Fatal(state, vid, c)
	}
	if _, e := s.Jobs(context.Background()); e != nil {
		t.Fatal(e)
	}
}

func TestLiveExpiredAfterRestart(t *testing.T) {
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	ctx := context.Background()
	_, e = s.create(ctx, "abcdefghijk", "Original stream", "live", "", &domain.Selection{ASR: "test"}, 0)
	must(t, e)
	j, e := s.takeLive(ctx)
	must(t, e)
	must(t, j.files.SaveLive(j.id, 0, []domain.Cue{{Start: 1, End: 3, Text: "Earlier speech"}}))
	j.view = domain.Timeline{LiveChunks: 1, LastAudio: time.Now().Add(-11 * time.Minute).UnixMilli(), Duration: 30, Ready: 1, Lines: 1}
	must(t, j.SaveProgress())
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	defer s.db.Close()
	j, e = s.takeLive(ctx)
	must(t, e)
	must(t, j.processLive(func(context.Context, string, func() error, func(audioPiece) error) error {
		return errors.New("attempted after deadline")
	}))
	var count int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcripts WHERE lines=1").Scan(&count))
	if count != 1 || liveDelay(0) != 0 || liveDelay(3*time.Second) != 3*time.Second || liveDelay(2*time.Minute) != 15*time.Second || liveGrace != 10*time.Minute {
		t.Fatal("wrong recovery behavior")
	}
}

func TestLiveHLS(t *testing.T) {
	dir := t.TempDir()
	ff := requireFFmpeg(t)
	fixtures := filepath.Join(dir, "stream")
	must(t, os.Mkdir(fixtures, 0700))
	// A silent HLS fixture exercises the external decoder and the short final batch.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	_, e := media.Run(ctx, 10*time.Second, ff, "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=16000:cl=mono", "-t", "34", "-c:a", "aac", "-f", "hls", "-hls_time", "5", "-hls_list_size", "0", filepath.Join(fixtures, "index.m3u8"))
	must(t, e)
	hls := httptest.NewServer(http.FileServer(http.Dir(fixtures)))
	defer hls.Close()
	var sizes []int
	ready := 0
	err := streamPCM(ctx, ff, hls.URL+"/index.m3u8", func() error { ready++; return nil }, func(p audioPiece) error {
		if p.first != (len(sizes) == 0) {
			t.Fatal("first chunk flag")
		}
		sizes = append(sizes, len(p.pcm))
		return nil
	})
	if err != provider.ErrDisconnected || ready != 1 || len(sizes) != 2 || sizes[0] != 30*32000 || sizes[1] < 3*32000 {
		t.Fatal(err, ready, sizes)
	}
}
