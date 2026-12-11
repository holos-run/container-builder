package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// Site holds the page rendered from the last good config, and reloads it
// when the config file changes.
type Site struct {
	path    string
	version string
	log     *slog.Logger

	page atomic.Pointer[[]byte]
	// last is the content of the config file last read, good or bad, so a
	// file that has not changed is neither parsed nor logged again.
	last []byte
	// readErr is the last error reading the file, logged once until it
	// changes.
	readErr string
}

// NewSite loads the config at path and renders its page. A config that cannot
// be read, parsed or rendered is an error.
func NewSite(path, version string, log *slog.Logger) (*Site, error) {
	s := &Site{path: path, version: version, log: log}
	c, data, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}
	if err := s.set(c, data); err != nil {
		return nil, err
	}
	log.Info("loaded config", "path", path, "cluster", c.Cluster, "links", len(c.Links))
	return s, nil
}

func (s *Site) set(c *Config, data []byte) error {
	b, err := Render(c, s.version)
	if err != nil {
		return err
	}
	s.page.Store(&b)
	s.last = data
	return nil
}

// Reload reads the config file again and, if it changed, renders its page.
// A file that cannot be read or parsed keeps the last good page, and is
// logged once until it changes. It reports whether the page changed.
//
// os.ReadFile follows symlinks, so a ConfigMap update, where the kubelet
// points the ..data symlink at a new directory, reads as a change of the
// file. Reload is called from one goroutine only.
func (s *Site) Reload() bool {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if err.Error() != s.readErr {
			s.readErr = err.Error()
			s.log.Error("reload failed, keeping the last good page", "path", s.path, "err", err)
		}
		return false
	}
	s.readErr = ""
	if bytes.Equal(data, s.last) {
		return false
	}
	s.last = data
	c, err := ParseConfig(data)
	if err != nil {
		s.log.Error("reload failed, keeping the last good page", "path", s.path, "err", err)
		return false
	}
	if err := s.set(c, data); err != nil {
		s.log.Error("render failed, keeping the last good page", "path", s.path, "err", err)
		return false
	}
	s.log.Info("reloaded config", "path", s.path, "cluster", c.Cluster, "links", len(c.Links))
	return true
}

// Watch calls Reload every interval until ctx is done.
func (s *Site) Watch(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Reload()
		}
	}
}

// Page returns the rendered page.
func (s *Site) Page() []byte {
	return *s.page.Load()
}

// Handler serves the page at / and a health check at /healthz, to GET and
// HEAD only, and 404 for any other path.
func (s *Site) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		p := s.Page()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(p)))
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(p)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("ok\n"))
	})
	return securityHeaders(mux)
}

// securityHeaders sets the headers of every response, the errors included.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
