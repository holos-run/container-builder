package main

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const goodConfig = `cluster: marina
domain: marina.bank.internal
links:
  - title: Argo CD
    url: https://argocd.marina.bank.internal/
    group: Platform
`

func testLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestSite(t *testing.T, content string) (*Site, string, *bytes.Buffer) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "start.yaml")
	writeFile(t, path, content)
	var logs bytes.Buffer
	s, err := NewSite(path, "test", testLogger(&logs))
	if err != nil {
		t.Fatal(err)
	}
	return s, path, &logs
}

func TestNewSiteRefusesABadFile(t *testing.T) {
	dir := t.TempDir()
	var logs bytes.Buffer
	if _, err := NewSite(filepath.Join(dir, "missing.yaml"), "test", testLogger(&logs)); err == nil {
		t.Error("NewSite of a missing file: no error")
	}
	path := filepath.Join(dir, "start.yaml")
	writeFile(t, path, "cluster: marina\nlinks:\n  - title: a\n    url: http://a.example/\n")
	_, err := NewSite(path, "test", testLogger(&logs))
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("NewSite of a bad file: %v, want an error naming %s", err, path)
	}
}

func TestReload(t *testing.T) {
	s, path, logs := newTestSite(t, goodConfig)
	if !bytes.Contains(s.Page(), []byte("Argo CD")) {
		t.Fatal("first page has no Argo CD")
	}

	if s.Reload() {
		t.Error("Reload of an unchanged file reports a change")
	}

	writeFile(t, path, strings.Replace(goodConfig, "Argo CD", "Argo Workflows", 1))
	if !s.Reload() {
		t.Error("Reload of a changed file reports no change")
	}
	if !bytes.Contains(s.Page(), []byte("Argo Workflows")) {
		t.Error("page did not change")
	}

	// A bad file keeps the last good page and is logged once.
	writeFile(t, path, goodConfig+"bogus: true\n")
	if s.Reload() || s.Reload() {
		t.Error("Reload of a bad file reports a change")
	}
	if !bytes.Contains(s.Page(), []byte("Argo Workflows")) {
		t.Error("bad file changed the page")
	}
	if n := strings.Count(logs.String(), `unknown field \"bogus\"`); n != 1 {
		t.Errorf("bad file logged %d times, want once:\n%s", n, logs)
	}

	// A missing file keeps the page, and is logged once.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if s.Reload() || s.Reload() {
		t.Error("Reload of a missing file reports a change")
	}
	if n := strings.Count(logs.String(), "no such file"); n != 1 {
		t.Errorf("missing file logged %d times, want once:\n%s", n, logs)
	}

	// The good file again.
	writeFile(t, path, goodConfig)
	if !s.Reload() {
		t.Error("Reload of a good file after a bad one reports no change")
	}
	if !bytes.Contains(s.Page(), []byte("Argo CD")) {
		t.Error("page is not the good file's")
	}
}

// TestReloadConfigMapSwap updates the file the way the kubelet updates a
// ConfigMap volume: start.yaml links to ..data/start.yaml, ..data links to a
// timestamped directory, and an update writes a new directory and renames a
// new ..data link over the old one.
func TestReloadConfigMapSwap(t *testing.T) {
	dir := t.TempDir()
	mkdata := func(name, content string) {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name, "start.yaml"), content)
	}
	mkdata("..2026_12_10_01", goodConfig)
	if err := os.Symlink("..2026_12_10_01", filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "start.yaml")
	if err := os.Symlink("..data/start.yaml", path); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	s, err := NewSite(path, "test", testLogger(&logs))
	if err != nil {
		t.Fatal(err)
	}

	mkdata("..2026_12_10_02", strings.Replace(goodConfig, "cluster: marina", "cluster: shipyard", 1))
	if err := os.Symlink("..2026_12_10_02", filepath.Join(dir, "..data_tmp")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "..data_tmp"), filepath.Join(dir, "..data")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "..2026_12_10_01")); err != nil {
		t.Fatal(err)
	}
	if !s.Reload() {
		t.Fatalf("Reload after the swap reports no change:\n%s", &logs)
	}
	if !bytes.Contains(s.Page(), []byte("<h1>shipyard</h1>")) {
		t.Error("page is not the new file's")
	}
}

func do(t *testing.T, h http.Handler, method, target string) *http.Response {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Result()
}

func TestHandler(t *testing.T) {
	s, _, _ := newTestSite(t, goodConfig)
	h := s.Handler()

	tests := []struct {
		method, target string
		status         int
		contentType    string
		body           string // a substring of the body
	}{
		{"GET", "/", 200, "text/html; charset=utf-8", "<h1>marina</h1>"},
		{"HEAD", "/", 200, "text/html; charset=utf-8", ""},
		{"GET", "/healthz", 200, "text/plain; charset=utf-8", "ok"},
		{"HEAD", "/healthz", 200, "text/plain; charset=utf-8", ""},
		{"GET", "/index.html", 404, "", ""},
		{"GET", "/healthz/", 404, "", ""},
		{"GET", "/favicon.ico", 404, "", ""},
		{"GET", "/etc/start/start.yaml", 404, "", ""},
		{"POST", "/", 405, "", ""},
		{"PUT", "/healthz", 405, "", ""},
		{"DELETE", "/", 405, "", ""},
		{"OPTIONS", "/", 405, "", ""},
		{"POST", "/missing", 404, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target, func(t *testing.T) {
			res := do(t, h, tt.method, tt.target)
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d", res.StatusCode, tt.status)
			}
			if tt.contentType != "" && res.Header.Get("Content-Type") != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", res.Header.Get("Content-Type"), tt.contentType)
			}
			if !strings.Contains(string(body), tt.body) {
				t.Errorf("body does not hold %q:\n%s", tt.body, body)
			}
			if tt.status == 200 && tt.target == "/" {
				if want := strconv.Itoa(len(s.Page())); res.Header.Get("Content-Length") != want {
					t.Errorf("Content-Length = %q, want %s", res.Header.Get("Content-Length"), want)
				}
			}
			if tt.status == 405 && res.Header.Get("Allow") != "GET, HEAD" {
				t.Errorf("Allow = %q, want GET, HEAD", res.Header.Get("Allow"))
			}
			// Every response carries the security headers, errors too.
			for k, want := range map[string]string{
				"Content-Security-Policy": contentSecurityPolicy,
				"X-Content-Type-Options":  "nosniff",
				"Referrer-Policy":         "no-referrer",
				"X-Frame-Options":         "DENY",
			} {
				if got := res.Header.Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
		})
	}
}

// After a bad reload the page is still served, and /healthz answers 200.
func TestHandlerAfterBadReload(t *testing.T) {
	s, path, _ := newTestSite(t, goodConfig)
	writeFile(t, path, "not: [valid")
	s.Reload()
	h := s.Handler()
	if res := do(t, h, "GET", "/healthz"); res.StatusCode != 200 {
		t.Errorf("/healthz = %d, want 200", res.StatusCode)
	}
	res := do(t, h, "GET", "/")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Contains(body, []byte("Argo CD")) {
		t.Errorf("/ = %d, want 200 with the last good page:\n%s", res.StatusCode, body)
	}
}

func TestRunFlags(t *testing.T) {
	if err := run([]string{"-version"}); err != nil {
		t.Errorf("-version: %v", err)
	}
	if err := run([]string{"extra"}); err == nil {
		t.Error("an argument: no error")
	}
	if err := run([]string{"-reload-interval", "0s"}); err == nil {
		t.Error("-reload-interval 0s: no error")
	}
	if err := run([]string{"-config", filepath.Join(t.TempDir(), "missing.yaml")}); err == nil {
		t.Error("a missing config: no error")
	}
}
