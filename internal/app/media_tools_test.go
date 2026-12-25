package app

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yt-marker/internal/media"
)

func requireFFmpeg(t *testing.T) string {
	t.Helper()
	path, err := media.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg integration test: ", err)
	}
	return path
}

func TestExternalTools(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	write := func(name, script string) {
		t.Helper()
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0755))
	}
	s := &Service{dir: t.TempDir()}
	check := func() []media.Status {
		t.Helper()
		req := httptest.NewRequest("POST", "http://localhost/api/tools/check", nil)
		req.Header.Set("X-YT-Marker", "1")
		resp := httptest.NewRecorder()
		s.handler().ServeHTTP(resp, req)
		if resp.Code != 200 || strings.Contains(resp.Body.String(), "unexpected-output") {
			t.Fatal(resp.Body.String())
		}
		var items []media.Status
		must(t, json.Unmarshal(resp.Body.Bytes(), &items))
		if len(items) != 3 {
			t.Fatal(items)
		}
		return items
	}
	for _, item := range check() {
		if item.Path != "" || !strings.Contains(item.Error, "PATH") {
			t.Fatal(item)
		}
	}
	write("nodejs", "echo v24.15.0")
	write("ffmpeg", `[ "$1" = "-version" ] || exit 1
echo 'ffmpeg version 6.1.1-3ubuntu5 Copyright'
echo unexpected-output`)
	write("yt-dlp", `[ "$*" = "--ignore-config --js-runtimes node --version" ] || exit 1
echo 2026.12.12`)
	items := check()
	var buf strings.Builder
	if !media.Print(&buf, items) || items[0].Version != "6.1.1-3ubuntu5" || items[1].Path != filepath.Join(dir, "nodejs") || items[2].Version != "2026.12.12" {
		t.Fatal(buf.String())
	}
	write("node", "echo v22.1.0")
	write("yt-dlp", `[ "$*" = "--ignore-config --version" ] || exit 1
echo 2023.01.01`)
	write("ffmpeg", "echo unexpected-output")
	items = check()
	if media.Print(&buf, items) || items[0].Error == "" || items[1].Version != "v22.1.0" || !strings.Contains(items[2].Error, "--js-runtimes") || items[2].Version != "2023.01.01" {
		t.Fatal(items)
	}
	write("node", "echo unexpected-output >&2; exit 1")
	if check()[1].Error == "" {
		t.Fatal("failed tool reported as ready")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "bin")); !os.IsNotExist(err) {
		t.Fatal("unexpected extraction")
	}
}

func TestToolsRequestGuard(t *testing.T) {
	s := &Service{}
	s.checkingTools.Store(true)
	for _, header := range []string{"", "1"} {
		req := httptest.NewRequest("POST", "http://localhost/api/tools/check", nil)
		req.Header.Set("X-YT-Marker", header)
		resp := httptest.NewRecorder()
		s.handler().ServeHTTP(resp, req)
		if header == "" && resp.Code != 403 || header == "1" && resp.Code != 400 {
			t.Fatal(resp.Code)
		}
	}
}
