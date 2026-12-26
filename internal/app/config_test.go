package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"vodex/internal/config"
)

func TestServerOwnedConfig(t *testing.T) {
	var calls atomic.Int32
	mac := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.RequestURI() != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("unexpected discovery request")
		}
		w.Write([]byte(`{"data":[{"id":"llm-test","model_type":"llm","other":"private-data"}]}`))
	}))
	defer mac.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := `{"base":"` + mac.URL + `/","key":"test-secret","llm":"llm-test","asr":"speech-test","ai":true,"terms":"private-data","retainAudio":2}`
	must(t, os.WriteFile(path, []byte(original), 0600))
	s, e := open(dir)
	must(t, e)
	defer s.db.Close()
	h := s.handler()
	call := func(method, route string, code int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost/api/"+route, strings.NewReader(`{"base":"http://localhost:9","key":"replacement","retainAudio":0}`))
		r.Header.Set("X-Vodex", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		raw := w.Body.String()
		if w.Code != code {
			t.Fatalf("%s %s expected %d got %d", method, route, code, w.Code)
		}
		for _, private := range []string{mac.URL, "127.0.0.1", "test-secret", "replacement", "private-data", `"base"`, `"key"`, `"has_key"`} {
			if strings.Contains(raw, private) {
				t.Fatalf("private setting in %s response", route)
			}
		}
		return raw
	}
	for _, route := range []string{"config", "models"} {
		call("POST", route, 405)
	}
	if calls.Load() != 0 {
		t.Fatal("rejected request contacted upstream")
	}
	after, e := os.ReadFile(path)
	must(t, e)
	if string(after) != original {
		t.Fatal("web request changed config file")
	}
	var visible map[string]any
	must(t, json.Unmarshal([]byte(call("GET", "config", 200)), &visible))
	if len(visible) != 5 || visible["audioEvents"] != true || visible["configured"] != true || visible["asr"] != "speech-test" || visible["llm"] != "llm-test" || visible["retainAudio"] != float64(2) {
		t.Fatal("unexpected public config")
	}
	// An edit only takes effect on the next server start.
	must(t, os.WriteFile(path, []byte(`{"base":"","llm":"changed"}`), 0600))
	if !strings.Contains(call("GET", "models?base=http://localhost:9", 200), "llm-test") || calls.Load() != 1 {
		t.Fatal("expected configured discovery")
	}
	mac.Close()
	call("GET", "models", 400)
	next, e := config.Load(dir)
	must(t, e)
	if next.Base != "" || next.Key != "" || next.LLM != "changed" {
		t.Fatal("settings did not reload")
	}
}
