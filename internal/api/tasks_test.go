package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"vodex/internal/config"
	"vodex/internal/domain"
)

type emptyTaskService struct{ Service }

func (emptyTaskService) Task(context.Context, int64) (domain.Task, error) {
	return domain.Task{TaskID: 1, AnalysisID: 2, Phase: "analysis", State: "done", Progress: 100}, nil
}
func (emptyTaskService) Guide(context.Context, int64) (domain.Guide, error) {
	return domain.Guide{ID: 2}, nil
}

func TestNoEvents(t *testing.T) {
	h := New(emptyTaskService{}, config.Default().Settings, nil)
	for _, tc := range []struct {
		path string
		code int
	}{
		{"/api/tasks/1", 200}, {"/api/tasks/1/guide.html", 404}, {"/api/tasks/0", 422},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost"+tc.path, nil))
		if w.Code != tc.code || strings.Contains(w.Body.String(), "htmlUrl") {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
	}
}

func (emptyTaskService) SubmitTask(context.Context, string, string) (domain.Task, error) {
	return domain.Task{TaskID: 1, State: "queued"}, nil
}

func TestTaskWriteHeaders(t *testing.T) {
	h := New(emptyTaskService{}, config.Default().Settings, nil)
	for _, tc := range []struct {
		current, legacy string
		want            int
	}{
		{"1", "", 202}, {"", "1", 202}, {"", "", 403}, {"", "0", 403}, {"0", "1", 403},
	} {
		req := httptest.NewRequest("POST", "http://localhost/api/tasks", strings.NewReader(`{"url":"https://youtu.be/abcdefghijk"}`))
		req.Header.Set("Content-Type", "application/json")
		if tc.current != "" {
			req.Header.Set("X-Vodex", tc.current)
		}
		if tc.legacy != "" {
			req.Header.Set("X-YT-Marker", tc.legacy)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("current %q legacy %q: got %d, want %d", tc.current, tc.legacy, w.Code, tc.want)
		}
	}
}
