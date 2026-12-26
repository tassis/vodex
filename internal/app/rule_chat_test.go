package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"vodex/internal/domain"
	"vodex/internal/service/profile"
	"vodex/internal/testutil"
)

//go:embed testdata/handover.srt
var handover string

func testRule(name, instruction string) domain.ExtractionRule {
	return domain.ExtractionRule{Name: name, Enabled: true, Before: 3, After: 2, Color: "blue", Prompt: instruction}
}

func TestChatWorkflow(t *testing.T) {
	var sample struct {
		HostRule, ClipRule, HostPrompt, ClipPrompt, Question, Quote, Title string
	}
	testutil.LoadJSON(t, "handover.json", &sample)

	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	defer func() { s.db.Close() }()
	model := "demo"
	const shared = "Keep the viewer name SkyBlue intact."
	// The optional integration test uses synthetic text and a temporary database.
	if conf := os.Getenv("VODEX_OMLX_TEST_DIR"); conf != "" {
		s.useTestConfig(t, conf)
		model = "qwen4"
	} else {
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Messages []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
				t.Error("invalid message")
				return
			}
			if strings.Count(body.Messages[0].Content, shared) != 1 || strings.Contains(body.Messages[1].Content, shared) {
				t.Error("expected shared prompt only in system instructions")
			}
			raw := `{"events":[{"tags":["` + sample.HostRule + `","` + sample.ClipRule + `"],"focus":2,"from":1,"to":3,"title":"Handoff","summary":"New host","reason":"Introduction"}]}`
			if strings.Contains(body.Messages[1].Content, `"type"`) && !strings.Contains(body.Messages[1].Content, `"question"`) {
				raw = `{"title":"Handoff","summary":"A new host takes over","cite":[2]}`
			}
			if strings.Contains(body.Messages[0].Content, "changes") {
				raw = `{"answer":"Proposed edit","cite":[2],"changes":[{"op":"update","index":1,"title":"` + sample.Title + `"}]}`
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
		}))
		defer fake.Close()
		s.useModelServer(fake.URL, "")
	}
	p := profile.Standard()
	if model == "demo" {
		p.SharedPrompt = shared
	}
	p.Highlights, p.Chapters = false, false
	p.Rules = []domain.ExtractionRule{testRule(sample.HostRule, sample.HostPrompt), testRule(sample.ClipRule, sample.ClipPrompt)}
	_, e = s.create(context.Background(), "", "test", "subs", handover, &domain.Selection{Profile: &p, LLM: model, AI: true}, 0)
	must(t, e)
	p.SharedPrompt = "Edited after submission"
	for range 2 {
		j, e := s.take(context.Background())
		must(t, e)
		e = j.process()
		s.cancel()
		must(t, e)
	}
	request := func(path, body string) string {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "http://localhost/api/jobs/"+path, strings.NewReader(body))
		r.Header.Set("X-Vodex", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	original := request("2", "")
	t.Log("synthetic extraction", original)
	if !strings.Contains(original, sample.HostRule) || !strings.Contains(original, sample.ClipRule) {
		t.Fatal("missing tags")
	}
	body, err := json.Marshal(map[string]any{"question": sample.Question, "target": 1, "model": model})
	must(t, err)
	request("2/chat", string(body))
	history := request("2/chat", "")
	t.Log("synthetic draft", history)
	if !strings.Contains(history, sample.Quote) || !strings.Contains(history, "changes") {
		t.Fatal("missing citation or edit")
	}
	if original != request("2", "") {
		t.Fatal("draft changed source")
	}
	for range 2 {
		if request("2/chat/1", `{"action":"apply"}`) != "3" {
			t.Fatal("draft applied twice")
		}
	}
	if model == "demo" {
		request("3/chat", `{"target":1,"model":"demo","polish":true}`)
	}
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	if !strings.Contains(request("2/chat", ""), `"child":3`) || original != request("2", "") || !strings.Contains(request("3", ""), `"title":"`+sample.Title+`"`) || !strings.Contains(request("3/segments/0", ""), sample.Quote) {
		t.Fatal("version or history lost")
	}
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcripts").Scan(&n))
	if n != 1 {
		t.Fatal("transcript duplicated")
	}
}
