package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"yt-marker/assets/locale"
)

func (c Config) HasProvider() bool {
	return c.Base != "" && strings.TrimSpace(c.Key) != ""
}

// SetProvider fills an incomplete configuration once. Preserve unrelated and
// legacy settings, and never persist the listener override from the CLI.
func (c *Config) SetProvider(path, endpoint, secret string) error {
	if c.HasProvider() {
		return errors.New(locale.Setup.AlreadyConfigured)
	}
	next := *c
	next.Base = endpoint
	next.Key = secret
	if err := next.validateProvider(); err != nil {
		return err
	}
	if !next.HasProvider() {
		return errors.New(locale.Setup.ProviderRequired)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return errors.New(locale.Setup.InvalidConfig)
	}
	disk, err := parse(raw, c.Listen)
	if err != nil {
		return err
	}
	if disk.Base != c.Base || disk.Key != c.Key {
		return errors.New(locale.Setup.ConfigChanged)
	}
	delete(fields, "base")
	delete(fields, "key")
	fields["endpoint"], _ = json.Marshal(next.Base)
	fields["secret"], _ = json.Marshal(next.Key)
	b, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".setup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(b, '\n'))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	*c = next
	return nil
}
