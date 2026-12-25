package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"yt-marker/internal/config"
	"yt-marker/internal/domain"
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
