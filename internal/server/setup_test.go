package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yt-marker/internal/auth"
	"yt-marker/internal/config"
	"yt-marker/internal/service/setup"
)

func TestFirstRun(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "custom.json")
	const initial = `{"listen":"127.0.0.2","retainAudio":4,"llm":"mine","extra":"preserved","base":"","key":""}`
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ReadForServer(path, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- serveLocked(ctx, ln, root, path, cfg) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	client := http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	request := func(path string, input *setup.Input, password string, header bool) (int, string, error) {
		method := "GET"
		var data []byte
		if input != nil {
			method = "POST"
			data, _ = json.Marshal(input)
		}
		req, _ := http.NewRequest(method, "http://"+ln.Addr().String()+path, bytes.NewReader(data))
		if header {
			req.Header.Set("X-YT-Marker", "1")
		}
		if password != "" {
			req.SetBasicAuth("admin", password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), err
	}
	check := func(path string, input *setup.Input, pass string, header bool, want int) string {
		t.Helper()
		status, body, err := request(path, input, pass, header)
		if err != nil || status != want {
			t.Fatalf("%s status %d, want %d: %v", path, status, want, err)
		}
		return body
	}
	check("/", nil, "", false, 200)
	info := check("/api/setup", nil, "", false, 200)
	if !strings.Contains(info, `"provider":true`) || !strings.Contains(info, `"password":true`) {
		t.Fatal(info)
	}
	for _, p := range []string{"/api/config", "/api/jobs", "/api/tasks", "/api/models", "/api/openapi.json", "/setup.token"} {
		check(p, nil, "", false, 404)
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	tokenPath := filepath.Join(root, "setup.token")
	token := strings.TrimSpace(read(tokenPath))
	if len(token) < 20 || strings.Contains(info, token) {
		t.Fatal("token exposed or missing")
	}
	valid := setup.Input{Token: token, Endpoint: "https://model.test", Secret: "model-secret", Password: "web-password", Confirm: "web-password"}
	check("/api/setup", &valid, "", false, 403)
	for _, edit := range []func(*setup.Input){
		func(i *setup.Input) { i.Token = "wrong" },
		func(i *setup.Input) { i.Secret = "   " },
		func(i *setup.Input) { i.Endpoint = "file:///bad" },
		func(i *setup.Input) { i.Confirm = "other" },
		func(i *setup.Input) { i.Password = ""; i.Confirm = "" },
	} {
		invalid := valid
		edit(&invalid)
		msg := check("/api/setup", &invalid, "", true, 400)
		if strings.Contains(msg, token) || strings.Contains(msg, valid.Secret) || strings.Contains(msg, valid.Password) {
			t.Fatal("secret in response")
		}
	}
	if read(path) != initial {
		t.Fatal("failed setup modified config")
	}
	for _, name := range []string{"marker.sqlite", "web-password.bcrypt"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("premature initialization", name)
		}
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { status, _, _ := request("/api/setup", &valid, "", true); results <- status }()
	}
	a, b := <-results, <-results
	if (a == 200) == (b == 200) {
		t.Fatal("exactly one request must succeed", a, b)
	}
	if _, err := os.Stat(tokenPath); !os.IsNotExist(err) {
		t.Fatal("token left behind")
	}
	for _, p := range []string{"/", "/api/jobs", "/api/setup"} {
		check(p, nil, "", false, 401)
	}
	check("/api/setup", &valid, valid.Password, true, 405)
	check("/api/jobs", nil, valid.Password, false, 200)
	public := check("/api/config", nil, valid.Password, false, 200)
	if strings.Contains(public, valid.Secret) || strings.Contains(public, valid.Endpoint) {
		t.Fatal("provider settings exposed")
	}
	saved, err := config.Read(path)
	if err != nil || saved.Base != "https://model.test/v1" || saved.Key != valid.Secret || saved.Listen != "127.0.0.2" || saved.RetainAudio != 4 || !strings.Contains(read(path), "preserved") {
		t.Fatal("configuration not preserved", err)
	}
	for _, name := range []string{path, filepath.Join(root, "web-password.bcrypt")} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != 0600 || strings.Contains(read(name), valid.Password) {
			t.Fatal("credential storage")
		}
	}
}

func TestPartialSetup(t *testing.T) {
	for _, hasPassword := range []bool{true, false} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		cfg := config.Default()
		if hasPassword {
			if err := auth.SavePassword(dir, []byte("existing")); err != nil {
				t.Fatal(err)
			}
		} else {
			cfg.Base, cfg.Key = "https://model.test/v1", "original"
		}
		raw, _ := json.Marshal(cfg)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		a, err := auth.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		s, err := setup.New(dir, path, cfg, a)
		if err != nil {
			t.Fatal(err)
		}
		if s.Needs.Password == hasPassword || s.Needs.Provider != hasPassword {
			t.Fatal(s.Needs)
		}
		token, _ := os.ReadFile(filepath.Join(dir, "setup.token"))
		updated, admin, err := s.Apply(setup.Input{Token: strings.TrimSpace(string(token)), Endpoint: "https://new.test", Secret: "new", Password: "changed", Confirm: "changed"})
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
		if hasPassword {
			if a != admin || updated.Key != "new" {
				t.Fatal("password replaced")
			}
		} else if updated.Key != "original" || updated.Base != cfg.Base {
			t.Fatal("model settings changed")
		}
		if next, err := setup.New(dir, path, updated, admin); err != nil || next != nil {
			t.Fatal("setup reopened")
		}
	}
}
