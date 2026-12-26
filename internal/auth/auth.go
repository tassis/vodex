package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/bcrypt"

	"vodex/assets/locale"
)

const passwordFile = "web-password.bcrypt"
const MaxPasswordBytes = 72

func ValidatePassword(password []byte) error {
	if len(bytes.TrimSpace(password)) == 0 || len(password) > MaxPasswordBytes || bytes.ContainsAny(password, "\r\n\x00") {
		return errors.New(locale.Setup.InvalidPassword)
	}
	return nil
}

func SavePassword(dir string, password []byte) error {
	return savePassword(dir, password, true)
}

// CreatePassword never replaces a password provisioned by the CLI.
func CreatePassword(dir string, password []byte) error {
	return savePassword(dir, password, false)
}

func savePassword(dir string, password []byte, replace bool) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".web-password-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(hash)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	path := filepath.Join(dir, passwordFile)
	if !replace {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}

type Authenticator struct {
	taskKeyPath string
	sessions    sessions
	hash        []byte
	mu          sync.Mutex
	verified    atomic.Pointer[[sha256.Size]byte]
}

// Load returns nil for a missing password so the server can enter setup.
func Load(dir string) (*Authenticator, error) {
	hash, err := os.ReadFile(filepath.Join(dir, passwordFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err = bcrypt.Cost(hash); err != nil {
		return nil, errors.New("invalid password file, run vodex set-password to reset it")
	}
	return &Authenticator{hash: hash, taskKeyPath: filepath.Join(dir, taskKeyFile)}, nil
}

func (a *Authenticator) Authorized(r *http.Request) bool {
	if a == nil {
		return true
	}
	if a.sessions.valid(r) {
		return true
	}
	user, password, ok := r.BasicAuth()
	return ok && user == "admin" && a.verify(r.Context(), password)
}

func (a *Authenticator) verify(ctx context.Context, password string) bool {
	if len(password) == 0 || len(password) > MaxPasswordBytes {
		return false
	}
	// The dashboard polls multiple endpoints. Remember only a successful
	// credential digest in memory for the lifetime of this password snapshot.
	digest := sha256.Sum256([]byte(password))
	matches := func() bool {
		known := a.verified.Load()
		return known != nil && subtle.ConstantTimeCompare(known[:], digest[:]) == 1
	}
	if matches() {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if matches() {
		return true
	}
	if ctx.Err() != nil || bcrypt.CompareHashAndPassword(a.hash, []byte(password)) != nil {
		return false
	}
	a.verified.Store(&digest)
	return true
}
