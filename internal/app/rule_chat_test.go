package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"yt-marker/internal/service/profile"

	"yt-marker/internal/domain"
)

func testRule(name string) domain.ExtractionRule {
	return domain.ExtractionRule{Name: name, Enabled: true, Before: 3, After: 2, Color: "blue", Prompt: "找出觀眾接手主持的交接片段，勿推測身分。"}
}

const handover = `1
00:00:01,000 --> 00:00:03,000
我先去吃飯，請觀眾小明接手主持。

2
00:00:04,000 --> 00:00:07,000
大家好，我是小明，現在我代班主持。這段幫我剪成 Short。

3
00:00:08,000 --> 00:00:10,000
謝謝小明代班，我回來了。`

func TestChatWorkflow(t *testing.T) {
	dir := t.TempDir()
	s, e := open(dir)
	must(t, e)
	defer func() { s.db.Close() }()
	model := "demo"
	// The optional integration test uses synthetic text and a temporary database.
	if conf := os.Getenv("YT_MARKER_OMLX_TEST_DIR"); conf != "" {
		s.useTestConfig(t, conf)
		model = "qwen4"
	} else {
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct{ Messages []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) != 2 {
				t.Error("invalid message")
				return
			}
			raw := `{"events":[{"tags":["觀眾代班","剪輯請求"],"focus":2,"from":1,"to":3,"title":"代班","summary":"小明接手主持","reason":"有交接"}]}`
			if strings.Contains(body.Messages[0].Content, "changes") {
				raw = `{"answer":"可以修改標題","cite":[2],"changes":[{"op":"update","index":1,"title":"小明接手主持"}]}`
			}
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": raw}}}})
		}))
		defer fake.Close()
		s.useModelServer(fake.URL, "")
	}
	p := profile.Standard()
	p.Highlights, p.Chapters = false, false
	p.Rules = []domain.ExtractionRule{testRule("觀眾代班"), testRule("剪輯請求")}
	p.Rules[1].Prompt = "不論身分，找出要求剪成 short 的發言。"
	_, e = s.create(context.Background(), "", "test", "subs", handover, &domain.Selection{Profile: &p, LLM: model, AI: true}, 0)
	must(t, e)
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
		r.Header.Set("X-YT-Marker", "1")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return strings.TrimSpace(w.Body.String())
	}
	original := request("2", "")
	t.Log("synthetic extraction", original)
	if !strings.Contains(original, "觀眾代班") || !strings.Contains(original, "剪輯請求") {
		t.Fatal("missing tags")
	}
	request("2/chat", `{"question":"請把指定事件標題改成「小明接手主持」，並引用代班者自我介紹的原句。","target":1,"model":"`+model+`"}`)
	history := request("2/chat", "")
	t.Log("synthetic draft", history)
	if !strings.Contains(history, "大家好") || !strings.Contains(history, "changes") {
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
	must(t, s.db.Close())
	s, e = open(dir)
	must(t, e)
	if !strings.Contains(request("2/chat", ""), `"child":3`) || original != request("2", "") || !strings.Contains(request("3", ""), `"title":"小明接手主持"`) || !strings.Contains(request("3/segments/0", ""), "大家好") {
		t.Fatal("version or history lost")
	}
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM transcripts").Scan(&n))
	if n != 1 {
		t.Fatal("transcript duplicated")
	}
}
