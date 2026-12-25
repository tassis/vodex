package omlx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"yt-marker/internal/provider"

	"testing"

	"yt-marker/internal/domain"
)

func TestWhisperWindowEnd(t *testing.T) {
	rows, err := timedSpeech([]domain.Cue{
		{Start: 28.58, End: 29.98, Text: "Speech"},
		{Start: 47, End: 47, Text: "Cut", Words: []domain.Word{{Word: "Cut", Start: 47}}},
		{Start: 303.96, End: 303.96, Text: " "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1].Words != nil || rows[1].Start != 47 {
		t.Fatal(rows)
	}
	if _, err = timedSpeech([]domain.Cue{{Start: 20, End: 12, Text: "Reversed"}}); err == nil {
		t.Fatal("accepted reversed timestamp")
	}
}

func TestConflictClassification(t *testing.T) {
	mac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		fmt.Fprint(w, `{"error":{"message":"unsupported variant"}}`)
	}))
	defer mac.Close()
	_, e := New(mac.URL, "").Chat(context.Background(), "test", "", []byte("{}"), 1)
	if e == nil || provider.IsRetryable(e) {
		t.Fatal("unexpected retry of permanent conflict")
	}
}

func TestSharedClientUsesRequestedModel(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing provider credential")
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			var body struct{ Model string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, body.Model)
		case "/v1/audio/transcriptions":
			model := r.FormValue("model")
			whisper := strings.Contains(model, "whisper")
			if (r.FormValue("word_timestamps") == "true") != whisper || (r.FormValue("language") == "zh") != whisper {
				t.Errorf("unexpected ASR options for %q", model)
			}
			fmt.Fprintf(w, `{"segments":[{"start":0,"end":1,"text":%q}]}`, model)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	client := New(api.URL+"/v1", "test-key")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			model := fmt.Sprintf("judge-%d", i)
			got, err := client.Chat(t.Context(), model, "", nil, 32)
			if err != nil || got != model {
				t.Errorf("chat %s: got %q, %v", model, got, err)
			}
		})
		wg.Go(func() {
			model := fmt.Sprintf("asr-%d", i)
			if i%2 == 0 {
				model = "whisper-" + model
			}
			got, err := client.Transcribe(t.Context(), model, []byte("sample"))
			if err != nil || len(got) != 1 || got[0].Text != model {
				t.Errorf("asr %s: got %v, %v", model, got, err)
			}
		})
	}
	wg.Wait()
}
