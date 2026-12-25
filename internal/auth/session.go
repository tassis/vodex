package auth

import (
	"crypto/rand"
	"net/http"
	"strings"
	"sync"
	"time"
)

// A restart or password reload drops all browser sessions. The API also
// accepts Basic credentials for clients that don't use cookies.
type sessions struct {
	mu     sync.Mutex
	expiry map[string]time.Time
}

const sessionName = "yt_marker_session"
const sessionLifetime = 12 * time.Hour

func (s *sessions) valid(r *http.Request) bool {
	c, err := r.Cookie(sessionName)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Now().Before(s.expiry[c.Value])
}

func (a *Authenticator) Login(w http.ResponseWriter, r *http.Request, password string) bool {
	if !a.verify(r.Context(), password) {
		return false
	}
	a.sessions.set(w, r, rand.Text())
	return true
}

func (a *Authenticator) Logout(w http.ResponseWriter, r *http.Request) {
	a.sessions.set(w, r, "")
}

func (s *sessions) set(w http.ResponseWriter, r *http.Request, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, err := r.Cookie(sessionName); err == nil {
		delete(s.expiry, old.Value)
	}
	cookie := &http.Cookie{Name: sessionName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || strings.HasPrefix(r.Header.Get("Origin"), "https://")}
	if token == "" {
		cookie.MaxAge = -1
	} else {
		now := time.Now()
		if s.expiry == nil {
			s.expiry = make(map[string]time.Time)
		}
		for id, until := range s.expiry {
			if !now.Before(until) {
				delete(s.expiry, id)
			}
		}
		s.expiry[token] = now.Add(sessionLifetime)
		cookie.MaxAge = int(sessionLifetime.Seconds())
	}
	http.SetCookie(w, cookie)
}
