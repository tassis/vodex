package config

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"vodex/assets/locale"
)

// Only the provider constructor needs the secret. Application and API
// services receive the non-secret settings.
type Config struct {
	Settings
	Key string `json:"secret"`
}

type Settings struct {
	FFmpegPath         string   `json:"ffmpegPath"`
	NodePath           string   `json:"nodePath"`
	Listen             string   `json:"listen"`
	AllowedHosts       []string `json:"allowedHosts"`
	DisableAudioEvents bool     `json:"disableAudioEvents"`
	DisableVAD         bool     `json:"disableVAD"`
	RetainAudio        int      `json:"retainAudio"`
	Base               string   `json:"endpoint"`
	ASR                string   `json:"asr"`
	LLM                string   `json:"llm"`
	Terms              string   `json:"terms,omitempty"`
	AI                 bool     `json:"ai,omitempty"`
}

// Only explicitly selected fields are visible to the workbench.
func (c Settings) Public() map[string]any {
	return map[string]any{
		"configured":  c.Base != "",
		"audioEvents": !c.DisableAudioEvents,
		"asr":         c.ASR, "llm": c.LLM, "retainAudio": c.RetainAudio,
	}
}

func Default() Config {
	return Config{Settings: Settings{
		Listen: "127.0.0.1", AllowedHosts: []string{}, RetainAudio: 1,
		ASR: "whisper-large-v3-turbo-asr-fp16", LLM: "qwen4",
	}}
}

// Only serialize fresh defaults. Never copy the operator's configuration into
// a template or overwrite a file that another process has already created.
func Init(path string) (bool, error) {
	b, err := json.MarshalIndent(Default(), "", "  ")
	if err != nil {
		return false, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, writeErr := f.Write(append(b, '\n'))
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return false, err
	}
	return true, nil
}

func Load(dir string) (Config, error) {
	c, err := Read(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	return c, err
}

func Read(path string) (Config, error) {
	return ReadForServer(path, "")
}

// ReadForServer applies the CLI override before validating the effective listener.
func ReadForServer(path, listen string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return parse(b, listen)
}

func parse(b []byte, listen string) (Config, error) {
	// Keep existing installations working without rewriting their secrets.
	var file struct {
		Config
		BaseLegacy *string `json:"base"`
		KeyLegacy  *string `json:"key"`
	}
	file.Config = Default()
	if err := json.Unmarshal(b, &file); err != nil {
		return Config{}, errors.New("invalid configuration, check the JSON syntax and field types")
	}
	c := file.Config
	if listen != "" {
		c.Listen = listen
	}
	if err := c.validateNetwork(); err != nil {
		return Config{}, err
	}
	if file.BaseLegacy != nil {
		if c.Base != "" && c.Base != *file.BaseLegacy {
			return Config{}, errors.New("endpoint and legacy base differ, keep only one")
		}
		c.Base = *file.BaseLegacy
	}
	if file.KeyLegacy != nil {
		if c.Key != "" && c.Key != *file.KeyLegacy {
			return Config{}, errors.New("secret and legacy key differ, keep only one")
		}
		c.Key = *file.KeyLegacy
	}
	if err := c.validateProvider(); err != nil {
		return Config{}, err
	}
	for _, path := range []string{c.FFmpegPath, c.NodePath} {
		if path != "" && !filepath.IsAbs(path) {
			return Config{}, errors.New("ffmpegPath and nodePath must be absolute executable paths or empty")
		}
	}
	if c.RetainAudio < 0 {
		return Config{}, errors.New("retainAudio must be non-negative")
	}
	if c.AI && (c.LLM == "" || c.Base == "") {
		return Config{}, errors.New("ai requires endpoint and llm")
	}
	return c, nil
}

func (c *Config) validateProvider() error {
	c.Base = strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if c.Base != "" {
		u, err := url.Parse(c.Base)
		if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(c.Base, "?#") || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New(locale.Setup.InvalidEndpoint)
		}
		if !strings.HasSuffix(c.Base, "/v1") {
			c.Base += "/v1"
		}
	}
	if strings.ContainsAny(c.Key, "\r\n") {
		return errors.New(locale.Setup.InvalidSecret)
	}
	return nil
}
