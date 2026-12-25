package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yt-marker/internal/config"
)

func TestNetworkSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	load := func(raw string) (config.Config, error) {
		t.Helper()
		must(t, os.WriteFile(path, []byte(raw), 0600))
		return config.Read(path)
	}
	old, err := load(`{"endpoint":""}`)
	must(t, err)
	if old.Listen != "127.0.0.1" || len(old.AllowedHosts) != 0 {
		t.Fatal("legacy config changed exposure")
	}
	for _, bad := range []string{
		`{"listen":""}`, `{"listen":"192.168.0.20:8787"}`, `{"listen":"bad.example"}`,
		`{"allowedHosts":["*"]}`, `{"allowedHosts":["http://example.org"]}`, `{"allowedHosts":["example.org:8787"]}`,
	} {
		if _, err := load(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	cfg, err := load(`{"listen":"0.0.0.0","allowedHosts":["marker.home.arpa.","192.0.2.30"]}`)
	must(t, err)
	if cfg.Listen != "0.0.0.0" || cfg.AllowedHosts[0] != "marker.home.arpa" {
		t.Fatal(cfg.Listen, cfg.AllowedHosts)
	}
	s := Service{cfg: cfg.Settings}
	handler := s.handler()
	for _, tc := range []struct {
		destination, host string
		want              int
	}{
		{"192.168.0.20", "192.168.0.20:8787", 200},
		{"192.168.0.20", "192.168.0.21:8787", 403},
		{"192.168.0.20", "MARKER.home.arpa:8787", 200},
		{"192.168.0.20", "192.0.2.30:443", 200},
		{"192.168.0.20", "marker.home.arpa.example.org", 403},
		{"192.168.0.20", "other.example.org", 403},
		{"127.0.0.1", "localhost:8787", 200},
		{"127.0.0.1", "marker.home.arpa", 200},
		{"2001:db8::10", "[2001:db8::10]:8787", 200},
		{"2001:db8::10", "[2001:db8::10]", 200},
	} {
		ctx := context.WithValue(context.Background(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(tc.destination), Port: 8787})
		req := httptest.NewRequestWithContext(ctx, "GET", "/api/config", nil)
		req.Host = tc.host
		req.Header.Set("X-Forwarded-Host", "marker.home.arpa")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want || strings.Contains(rec.Body.String(), "marker.home.arpa") || strings.Contains(rec.Body.String(), "listen") {
			t.Errorf("%s to %s: %d %s", tc.host, tc.destination, rec.Code, rec.Body.String())
		}
	}
	req := httptest.NewRequest("POST", "http://marker.home.arpa/api/tools/check", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatal("missing write header accepted")
	}
}
