package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"vodex/internal/auth"
	"vodex/internal/config"
)

func TestTaskKeyScopeAndRotation(t *testing.T) {
	dir := t.TempDir()
	if err := auth.SavePassword(dir, []byte("sample")); err != nil {
		t.Fatal(err)
	}
	credentials, err := auth.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(emptyTaskService{}, config.Default().Settings, credentials)
	request := func(method, path, token string, marked bool, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "https://localhost"+path, strings.NewReader(`{"url":"https://youtu.be/abcdefghijk"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		if marked {
			r.Header.Set("X-Vodex", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || token != "" && strings.Contains(w.Body.String(), token) {
			t.Fatalf("%s %s: got %d want %d, or credential exposed", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	generate := func() string {
		key, err := auth.GenerateTaskKey(dir)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	const task = "/api/tasks/1"
	request("GET", task, "invalid", false, 401)
	key := generate()
	request("GET", task, "", false, 401)
	request("GET", task, key+"x", false, 401)
	request("GET", task, key, false, 200)
	request("POST", "/api/tasks", key, false, 403)
	request("POST", "/api/tasks", key, true, 202)
	request("GET", task+"/guide.html", key, false, 404) // Empty fixture has no events.
	spec := request("GET", "/api/openapi.json", key, false, 200)
	if !strings.Contains(spec, `"scheme":"bearer"`) {
		t.Fatal("missing bearer scheme")
	}
	for _, path := range []string{"/", "/api/config", "/api/models", "/api/jobs", "/api/transcripts", "/api/jobs/2/guide.html"} {
		request("GET", path, key, false, 403)
	}
	for _, path := range []string{"/api/jobs", "/api/tools/yt-dlp/update", "/api/tools/check", "/api/profiles", "/api/logout", "/api/login"} {
		request("POST", path, key, true, 403)
	}
	replacement := generate()
	request("GET", task, key, false, 401)
	request("GET", task, replacement, false, 200)
	if err := auth.RevokeTaskKey(dir); err != nil {
		t.Fatal(err)
	}
	request("GET", task, replacement, false, 401)
}
