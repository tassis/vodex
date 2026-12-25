package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"yt-marker/internal/domain"
)

func TestDiscoveryResumesWithoutKeywords(t *testing.T) {
	const sample = `1
00:00:04,000 --> 00:00:06,000
第一場要開始了

2
00:04:58,000 --> 00:04:59,000
還剩一秒

3
00:05:01,000 --> 00:05:02,000
居然逆轉了！

4
00:05:05,000 --> 00:05:08,000
下一場我們換遊戲吧`
	var calls atomic.Int32
	omlx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) != 2 {
			t.Error("unexpected call")
			w.WriteHeader(400)
			return
		}
		var msg struct {
			First, Last int
			Previous    string
			Lines       [][]any
		}
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &msg); err != nil {
			t.Error(err)
		}
		var raw string
		switch n := calls.Add(1); n {
		case 1:
			if msg.Previous != "" || msg.First != 1 || msg.Last != 2 || len(msg.Lines) != 4 {
				t.Error(msg)
			}
			raw = `{"highlights":[{"from":2,"focus":3,"to":3,"title":"逆轉","summary":"最後一秒逆轉"}],"chapters":[{"from":1,"title":"第一場","summary":"開局"}]}`
		case 2:
			w.WriteHeader(400)
			return
		case 3:
			raw = `{"highlights":[{"from":1,"focus":2,"to":999,"title":"x","summary":"y"}],"chapters":[]}`
		case 4:
			if !strings.Contains(msg.Previous, "第一場") || msg.First != 2 || msg.Last != 3 || !strings.Contains(req.Messages[0].Content, "上次輸出有誤") {
				t.Error(msg)
			}
			raw = `{"highlights":[{"from":1,"focus":2,"to":2,"title":"逆轉","summary":"最後一秒逆轉"}],"chapters":[{"from":3,"title":"換遊戲","summary":"第二場"}]}`
		default:
			t.Error("unexpected extra scan")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": raw}}}})
	}))
	defer omlx.Close()
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	s.useModelServer(omlx.URL+"/v1", "")
	ctx := context.Background()
	_, e = s.create(ctx, "", "測試", "subs", sample, &domain.Selection{AI: true, LLM: "qwen4", Discover: true}, 0)
	must(t, e)
	j, e := s.take(ctx)
	must(t, e)
	defer s.cancel()
	if err := j.process(); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("expected interrupted scan %v", err)
	}
	if j.view.Scanned != 1 || len(j.view.Markers) != 1 || j.view.Candidates != 0 {
		t.Fatal(j.view)
	}
	j.view = domain.Timeline{}
	must(t, j.process())
	v := j.view
	if v.Scanned != 2 || v.ScanTotal != 2 || len(v.Markers) != 3 || calls.Load() != 4 {
		t.Fatal(v)
	}
	a, h, b := v.Markers[0], v.Markers[1], v.Markers[2]
	if a.Type != "chapter" || b.Type != "chapter" || *a.Excerpt != (domain.Excerpt{Start: 0, End: 305}) || *b.Excerpt != (domain.Excerpt{Start: 305, End: 308}) {
		t.Fatal(a, b)
	}
	if h.Type != "highlight" || h.Text != "居然逆轉了！" || h.At != 301 || *h.Excerpt != (domain.Excerpt{Start: 298, End: 302}) {
		t.Fatal(h)
	}
	var saved string
	must(t, s.db.QueryRow("SELECT json_group_array(json(data)) FROM (SELECT data FROM events JOIN jobs ON job=id WHERE state='done' ORDER BY ordinal)").Scan(&saved))
	if !strings.Contains(saved, "逆轉") || !strings.Contains(saved, "換遊戲") {
		t.Fatal(saved)
	}
}
