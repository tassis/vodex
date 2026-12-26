package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func invoke(input string, args ...string) (string, error) {
	cmd := newRoot(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(strings.NewReader(input))
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // An accidental serve invocation must not block the test suite.
	err := cmd.ExecuteContext(ctx)
	return out.String(), err
}

func TestCommandArgs(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", "serve"},
		{"--help", "--help"},
		{"-help", "--help"},
		{"serve --listen 127.0.0.1", "serve --listen 127.0.0.1"},
		{"-listen 127.0.0.1 -port=1234", "serve --listen 127.0.0.1 --port=1234"},
		{"--port 1234", "serve --port 1234"},
		{"-config other.json -init-config", "init-config --config other.json"},
		{"-data -set-password -init-config", "init-config --data -set-password"},
		{"-set-password -data foo", "set-password --data foo"},
		{"--data foo check-tools", "--data foo check-tools"},
		{"--check-tools", "check-tools"},
	} {
		if got := commandArgs(strings.Fields(tc.input)); !slices.Equal(got, strings.Fields(tc.want)) {
			t.Errorf("%q: %q", tc.input, got)
		}
	}
}

func TestVersion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unused")
	t.Setenv("VODEX_DATA", dir)
	for _, arg := range []string{"version", "-v", "--version"} {
		out, err := invoke("", arg)
		if err != nil || strings.TrimSpace(out) != "vodex version "+version {
			t.Fatalf("%s: %q, %v", arg, out, err)
		}
	}
	if _, err := invoke("", "version", "extra"); err == nil {
		t.Fatal("version accepted an unexpected argument")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("version unexpectedly initialized the data directory")
	}
}

func TestConfigAndPasswordCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VODEX_DATA", filepath.Join(dir, "env"))
	if _, err := invoke("", "init-config"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "env", "config.json")
	if err := os.WriteFile(path, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("", "-init-config"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "untouched" {
		t.Fatal("configuration changed")
	}
	custom := filepath.Join(dir, "custom.json")
	if _, err := invoke("", "init-config", "--config", custom); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(custom); err != nil {
		t.Fatal(err)
	}
	out, err := invoke("cli-password\n", "set-password", "--data", dir)
	if err != nil || strings.Contains(out, "cli-password") {
		t.Fatal("password command failed or leaked input")
	}
	if _, err := os.Stat(filepath.Join(dir, "web-password.bcrypt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "marker.sqlite")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("CLI unexpectedly started the server")
	}
}

func TestCLIErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unused")
	t.Setenv("VODEX_DATA", dir)
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{
		{"set-password", "secret-value"},
		{"-init-config", "-set-password"},
		{"serve", "--config", filepath.Join(dir, "missing.json")},
		{"serve", "--port", "invalid"},
		{"unknown-command"},
	} {
		out, err := invoke("", args...)
		if err == nil || strings.Contains(out+err.Error(), "secret-value") {
			t.Fatalf("unexpected CLI result for %s", args[0])
		}
	}
	for _, cmd := range []string{"check-tools", "-check-tools"} {
		out, err := invoke("", cmd)
		if err == nil || !strings.Contains(out, "FFmpeg") || !strings.Contains(out, "Node.js") || !strings.Contains(out, "yt-dlp") {
			t.Errorf("incomplete tool report: %s", out)
		}
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("read-only invocation created data")
	}
}

func TestServeOverride(t *testing.T) {
	dir := t.TempDir()
	if _, err := invoke("", "serve", "--data", dir, "--listen", "127.0.0.2", "--port", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "marker.sqlite")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unconfigured server opened database")
	}
	if _, err := invoke("", "-data", dir, "-listen", "0.0.0.0", "-port", "0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"endpoint":"http://localhost:8000","secret":"test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("password", "set-password", "--data", dir); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("", "serve", "--data", dir, "--listen", "127.0.0.2", "--port", "0"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "marker.sqlite")); err != nil {
		t.Fatal(err)
	}
}

func TestDataDirectoryCompatibility(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "legacy")
	current := filepath.Join(root, "current")
	explicit := filepath.Join(root, "explicit")
	t.Setenv("YT_DATA", legacy)
	t.Setenv("VODEX_DATA", "")
	for _, dir := range []string{legacy, current, explicit} {
		args := []string{"init-config"}
		switch dir {
		case current:
			t.Setenv("VODEX_DATA", current)
		case explicit:
			args = append(args, "--data", explicit)
		}
		if _, err := invoke("", args...); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAPIKeyCommand(t *testing.T) {
	dir := t.TempDir()
	key, err := invoke("", "api-key", "generate", "--data", dir)
	if err != nil || !strings.HasPrefix(key, "vodex_") || len(strings.Fields(key)) != 1 {
		t.Fatal("expected just the key on stdout")
	}
	path := filepath.Join(dir, "task-key.sha256")
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 || info.Size() != 32 {
		t.Fatal("expected a private digest")
	}
	if _, err = invoke("", "api-key", "revoke", "--data", dir); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("key not revoked")
	}
}
