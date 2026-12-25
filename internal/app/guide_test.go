package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestGuideDownload(t *testing.T) {
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	const bad = `</title></script><script>alert("bad")</script><img src=x>`
	markers := []domain.Marker{{Type: "chapter", Title: bad, Summary: "Café & text", Text: "Unrelated opening"}, {Type: "highlight", Title: "Other event"}}
	_, e = s.db.Exec("INSERT INTO jobs(id,title,vid,mode,state) VALUES(1,?,?,'live','done')", bad, "abcdefghijk")
	must(t, e)
	j := job{Service: s, ctx: context.Background(), id: 1, view: domain.Timeline{Markers: markers}}
	must(t, j.SaveProgress())
	request := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.handler().ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/api/jobs/1/guide.html"+query, nil))
		return rec
	}
	w := request("?section=chapter&download=1")
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "A1-chapter.html") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sha256-") || !strings.Contains(body, "Café &amp; text") || strings.Count(body, "<script>") != 1 {
		t.Fatal(w.Code, w.Header())
	}
	for _, str := range []string{bad, "<img src=x>", "Other event", "private transcript", "Unrelated opening", "https://youtu.be/"} {
		if strings.Contains(body, str) {
			t.Fatal(str)
		}
	}
	if w := request(""); w.Code != 200 || w.Header().Get("Content-Disposition") != "" || !strings.Contains(w.Body.String(), "Other event") {
		t.Fatal(w.Code, w.Header())
	}
	if w := request("?section=commands"); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
