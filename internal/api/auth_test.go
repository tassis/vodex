package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vodex/internal/auth"
	"vodex/internal/config"
)

// Only the API middleware and config endpoint are exercised.
type unusedService struct{ Service }

func TestBasicAuthProtectsWorkbench(t *testing.T) {
	dir := t.TempDir()
	if err := auth.SavePassword(dir, []byte("sample")); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Listen = "0.0.0.0"
	cfg.AllowedHosts = []string{"marker.home.arpa"}
	credentials, err := auth.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler := New(unusedService{}, cfg.Settings, credentials)
	request := func(method, path, user, password string, header bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://marker.home.arpa"+path, nil)
		if user != "" {
			r.SetBasicAuth(user, password)
		}
		if header {
			r.Header.Set("X-Vodex", "1")
		}
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, r)
		return resp
	}
	for _, path := range []string{"/", "/api/config", "/api/jobs", "/api/openapi.json", "/api/tasks/1", "/api/tasks/1/guide.html", "/api/jobs/1/guide.html", "/api/transcripts/1/captions.vtt"} {
		resp := request("GET", path, "", "", false)
		if resp.Code != 401 || !strings.HasPrefix(resp.Header().Get("WWW-Authenticate"), "Basic ") || resp.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unprotected %s, status %d", path, resp.Code)
		}
	}
	for _, test := range []struct {
		method, path, user, password string
		header                       bool
		want                         int
	}{
		{"POST", "/api/jobs", "", "", true, 401},
		{"POST", "/api/tools/yt-dlp/update", "", "", true, 401},
		{"POST", "/api/tools/yt-dlp/update", "admin", "sample", false, 403},
		{"POST", "/api/tasks", "", "", true, 401},
		{"POST", "/api/tasks", "admin", "sample", false, 403},
		{"GET", "/api/openapi.json", "admin", "sample", false, 200},
		{"GET", "/api/config", "other", "sample", false, 401},
		{"GET", "/api/config", "admin", "wrong", false, 401},
		{"GET", "/", "admin", "sample", false, 200},
		{"GET", "/api/config", "admin", "wrong", false, 401},
		{"GET", "/api/config", "admin", "sample", false, 200},
		{"POST", "/api/jobs", "admin", "sample", false, 403},
		{"POST", "/api/jobs", "admin", "sample", true, 400},
		{"HEAD", "/", "", "", false, 401},
	} {
		if got := request(test.method, test.path, test.user, test.password, test.header).Code; got != test.want {
			t.Errorf("%s %s: got %d want %d", test.method, test.path, got, test.want)
		}
	}
}

func TestBrowserLogin(t *testing.T) {
	dir := t.TempDir()
	if err := auth.SavePassword(dir, []byte("tést-login")); err != nil {
		t.Fatal(err)
	}
	creds, err := auth.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(unusedService{}, config.Default().Settings, creds)
	call := func(path, body string, cookie *http.Cookie, marked bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "https://localhost"+path, strings.NewReader(body))
		if marked {
			r.Header.Set("X-Vodex", "1")
			r.Header.Set("Accept", "application/json")
		} else {
			r.Header.Set("Accept", "text/html")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w
	}
	for _, route := range []string{"/", "/setup"} {
		if call(route, "", nil, false, 302).Header().Get("Location") != "/login" {
			t.Fatal("missing login redirect")
		}
	}
	call("/login", "", nil, false, 200)
	const valid = `{"password":"tést-login"}`
	call("/api/login", valid, nil, false, 401)
	if len(call("/api/login", `{"password":"invalid"}`, nil, true, 401).Result().Cookies()) != 0 {
		t.Fatal("wrong password created session")
	}
	w := call("/api/login", valid, nil, true, 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].MaxAge <= 0 {
		t.Fatal("bad session cookie")
	}
	cookie := cookies[0]
	call("/api/config", "", cookie, true, 200)
	call("/api/logout", "{}", cookie, false, 403)
	call("/api/config", "", cookie, true, 200)
	call("/api/logout", "{}", cookie, true, 200)
	if call("/api/config", "", cookie, true, 401).Header().Get("WWW-Authenticate") != "" {
		t.Fatal("expired browser session triggered native dialog")
	}
	call("/", "", cookie, false, 302)
}
