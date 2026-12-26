// Package server owns the HTTP listener and application lifecycle.
package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"

	"vodex/assets/locale"
	"vodex/internal/api"
	"vodex/internal/app"
	"vodex/internal/auth"
	"vodex/internal/config"
	"vodex/internal/media"
	"vodex/internal/provider/omlx"
	"vodex/internal/provider/youtube"
	"vodex/internal/service/setup"
)

// Serve owns the data lock, database and background workers until shutdown.
func Serve(ctx context.Context, dir, path string, cfg config.Config, port int) error {
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	ln, err := cfg.ListenHTTP(port)
	if err != nil {
		return err
	}
	defer ln.Close()

	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("data directory already in use")
	}
	return serveLocked(ctx, ln, root, path, cfg)
}

// The setup handler is replaced in place. Requests already holding the
// setup handler must re-check the session under the same lock.
type site struct {
	mu      sync.Mutex
	handler http.Handler
	app     *app.Service
	workers sync.WaitGroup
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	h := s.handler
	s.mu.Unlock()
	h.ServeHTTP(w, r)
}

func (s *site) start(ctx context.Context, root string, cfg config.Config, credentials *auth.Authenticator) error {
	models := omlx.New(cfg.Base, cfg.Key)
	a, err := app.Open(root, cfg.Settings, models, youtube.Source{Tools: media.NewTools(root, cfg.Settings)})
	if err != nil {
		return err
	}
	s.app = a
	s.handler = api.New(a, cfg.Settings, credentials)
	s.workers.Go(func() { a.RunWorkers(ctx) })
	return nil
}

func serveLocked(ctx context.Context, ln net.Listener, root, path string, cfg config.Config) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	credentials, err := auth.Load(root)
	if err != nil {
		return err
	}
	session, err := setup.New(root, path, cfg, credentials)
	if err != nil {
		return err
	}
	addr := ln.Addr().(*net.TCPAddr)
	log.Printf("vodex listening on %s using %s", addr, root)
	if !addr.IP.IsLoopback() {
		log.Print("Use an HTTPS reverse proxy or VPN for setup and access.")
	}
	var workbench site
	if session == nil {
		if err = workbench.start(ctx, root, cfg, credentials); err != nil {
			return err
		}
	} else {
		defer session.Close()
		log.Printf("Open /setup for first-time setup. The setup code is in %s", filepath.Join(root, "setup.token"))
		if term.IsTerminal(int(os.Stderr.Fd())) {
			host := addr.String()
			if addr.IP.IsUnspecified() {
				loop := "127.0.0.1"
				if addr.IP.To4() == nil {
					loop = "::1"
				}
				host = net.JoinHostPort(loop, strconv.Itoa(addr.Port))
			}
			fmt.Fprintln(os.Stderr, "One-time setup link", session.Link("http://"+host))
		}
		workbench.handler = api.Setup(cfg.Settings, credentials, session.Needs, func(in setup.Input) error {
			workbench.mu.Lock()
			defer workbench.mu.Unlock()
			if ctx.Err() != nil || workbench.app != nil {
				return errors.New(locale.Setup.Closed)
			}
			updated, admin, err := session.Apply(in)
			if err != nil {
				return err
			}
			if err = workbench.start(ctx, root, updated, admin); err != nil {
				log.Printf("failed to start workspace: %v", err)
				return errors.New(locale.Setup.StartFailed)
			}
			session.Close()
			log.Print("Setup complete. Workspace and job queue started.")
			return nil
		})
	}
	if addr.IP.IsUnspecified() {
		log.Printf("Open the workspace using the server IP address and port %d", addr.Port)
	} else {
		log.Printf("Workspace at http://%s", addr)
	}
	srv := http.Server{Handler: &workbench, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
	case err = <-done:
		cancel()
	}
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if e := srv.Shutdown(shutdown); e != nil {
		srv.Close()
		err = errors.Join(err, e)
	}
	workbench.mu.Lock()
	defer workbench.mu.Unlock()
	if workbench.app != nil {
		workbench.workers.Wait()
		err = errors.Join(err, workbench.app.Close())
	}
	return err
}
