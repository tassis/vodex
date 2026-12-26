package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
)

const taskKeyFile = "task-key.sha256"

// GenerateTaskKey replaces the one shared task credential atomically.
func GenerateTaskKey(dir string) (string, error) {
	var random [32]byte
	rand.Read(random[:])
	token := "vodex_" + base64.RawURLEncoding.EncodeToString(random[:])
	digest := sha256.Sum256([]byte(token))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".task-key-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(digest[:])
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, taskKeyFile)); err != nil {
		return "", err
	}
	return token, nil
}

func RevokeTaskKey(dir string) error {
	err := os.Remove(filepath.Join(dir, taskKeyFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Read on each Bearer request so rotation and revocation take effect immediately.
func (a *Authenticator) ValidTaskKey(token string) bool {
	if a == nil || token == "" {
		return false
	}
	expected, err := os.ReadFile(a.taskKeyPath)
	if err != nil {
		return false
	}
	digest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(expected, digest[:]) == 1
}
