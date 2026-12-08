package client

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
	"ilo-pana/internal/session"
)

// sessionServer sets a cookie on /login (via a redirect hop to /landing),
// echoes the received Cookie header on every other path.
func sessionServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc123", Path: "/"})
			http.Redirect(w, r, "/landing", http.StatusFound)
		default:
			w.Write([]byte("cookie=" + r.Header.Get("Cookie")))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// runWithSession performs one request through a fresh client (like one CLI
// invocation) and returns the response body.
func runWithSession(t *testing.T, dir, name, url string, reset bool) string {
	t.Helper()
	c, err := New(&config.Config{
		Method:      "GET",
		URL:         url,
		Headers:     map[string]string{},
		Timeout:     5 * time.Second,
		SessionName: name,
		SessionDir:  dir,
		SessionNew:  reset,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	data, err := c.ExecuteForGUI()
	if err != nil {
		t.Fatalf("ExecuteForGUI() error = %v", err)
	}
	if data.Warning != "" {
		t.Fatalf("unexpected warning: %s", data.Warning)
	}
	return data.Body
}

func TestSession_CookiesPersistAcrossClients(t *testing.T) {
	srv := sessionServer(t)
	dir := filepath.Join(t.TempDir(), "sessions") // missing: auto-created

	// Run 1: cookie set on a redirect hop is stored.
	runWithSession(t, dir, "dev", srv.URL+"/login", false)
	// Run 2 sends it; the response sets nothing.
	if got := runWithSession(t, dir, "dev", srv.URL+"/whoami", false); got != "cookie=sid=abc123" {
		t.Fatalf("run 2 body = %q, want the stored cookie to be sent", got)
	}
	// Run 3: still there after a request that set no cookies.
	if got := runWithSession(t, dir, "dev", srv.URL+"/whoami", false); got != "cookie=sid=abc123" {
		t.Fatalf("run 3 body = %q, cookie was lost", got)
	}
}

func TestSession_NewResetsExistingSession(t *testing.T) {
	srv := sessionServer(t)
	dir := filepath.Join(t.TempDir(), "sessions")

	runWithSession(t, dir, "dev", srv.URL+"/login", false)
	if got := runWithSession(t, dir, "dev", srv.URL+"/whoami", true); got != "cookie=" {
		t.Fatalf("reset run sent %q, want no cookies", got)
	}
	// The reset session was saved, replacing the old cookie.
	if got := runWithSession(t, dir, "dev", srv.URL+"/whoami", false); got != "cookie=" {
		t.Fatalf("after reset the old cookie came back: %q", got)
	}
}

func TestSession_CorruptFileFailsNewAndIsKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "dev.json")
	if err := os.WriteFile(path, []byte("not json"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := New(&config.Config{Method: "GET", URL: "http://x", Timeout: time.Second, SessionName: "dev", SessionDir: dir})
	if err == nil || !strings.Contains(err.Error(), "--session-new") {
		t.Fatalf("New() error = %v, want corrupt-session error suggesting --session-new", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "not json" {
		t.Errorf("corrupt session file was modified: %q", data)
	}
}

func TestSession_SaveHeadersPersistsConfigHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(r.Header.Get("X-Env")))
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "sessions")

	c, err := New(&config.Config{
		Method: "GET", URL: srv.URL, Timeout: 5 * time.Second,
		Headers:     map[string]string{"X-Env": "staging"},
		SessionName: "h", SessionDir: dir, SessionHeaders: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteForGUI(); err != nil {
		t.Fatal(err)
	}
	if got := runWithSession(t, dir, "h", srv.URL, false); got != "staging" {
		t.Errorf("stored header not applied on next run: %q", got)
	}
	if s, err := session.NewFileStorage(dir).Load("h"); err != nil || s.Headers["X-Env"] != "staging" {
		t.Errorf("stored session = %+v, %v", s, err)
	}
}
