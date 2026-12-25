// Package setup provisions missing credentials before workers or the API start.
package setup

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"os"
	"path/filepath"

	"yt-marker/assets/locale"
	"yt-marker/internal/auth"
	"yt-marker/internal/config"
)

type Needs struct {
	Provider bool `json:"provider"`
	Password bool `json:"password"`
}

type Input struct {
	Token    string `json:"token"`
	Endpoint string `json:"endpoint"`
	Secret   string `json:"secret"`
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
}

type Session struct {
	Needs            Needs
	token, dir, path string
	cfg              config.Config
	credentials      *auth.Authenticator
}

// The caller holds the data directory lock until Close. Rotate any token
// left by an interrupted process before serving the first setup request.
func New(dir, path string, cfg config.Config, credentials *auth.Authenticator) (*Session, error) {
	needs := Needs{Provider: !cfg.HasProvider(), Password: credentials == nil}
	if !needs.Provider && !needs.Password {
		return nil, nil
	}
	name := filepath.Join(dir, "setup.token")
	if abs, err := filepath.Abs(path); err != nil || abs == name {
		return nil, errors.New("the configuration file cannot use the setup.token path")
	}
	token := rand.Text()
	f, err := os.CreateTemp(dir, ".setup-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(token + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), name); err != nil {
		return nil, err
	}
	return &Session{Needs: needs, token: token, dir: dir, path: path, cfg: cfg, credentials: credentials}, nil
}

func (s *Session) Link(base string) string { return base + "/setup#token=" + s.token }

func (s *Session) Close() {
	if s.token != "" {
		s.token = ""
		os.Remove(filepath.Join(s.dir, "setup.token"))
	}
}

// Apply is serialized with the server's transition to the authenticated UI.
// Keep successful steps if a filesystem error requires retrying the next one.
func (s *Session) Apply(in Input) (config.Config, *auth.Authenticator, error) {
	if s.token == "" || subtle.ConstantTimeCompare([]byte(s.token), []byte(in.Token)) != 1 {
		return config.Config{}, nil, errors.New(locale.Setup.InvalidToken)
	}
	if s.credentials == nil {
		if in.Password != in.Confirm {
			return config.Config{}, nil, errors.New(locale.Setup.PasswordMismatch)
		}
		if err := auth.ValidatePassword([]byte(in.Password)); err != nil {
			return config.Config{}, nil, err
		}
	}
	if !s.cfg.HasProvider() {
		if err := s.cfg.SetProvider(s.path, in.Endpoint, in.Secret); err != nil {
			var fileErr *os.PathError
			if errors.As(err, &fileErr) {
				return config.Config{}, nil, errors.New(locale.Setup.SaveConfig)
			}
			return config.Config{}, nil, err
		}
	}
	if s.credentials == nil {
		if err := auth.CreatePassword(s.dir, []byte(in.Password)); err != nil {
			return config.Config{}, nil, errors.New(locale.Setup.SavePassword)
		}
		a, err := auth.Load(s.dir)
		if err != nil || a == nil {
			return config.Config{}, nil, errors.New(locale.Setup.LoadPassword)
		}
		s.credentials = a
	}
	return s.cfg, s.credentials, nil
}
