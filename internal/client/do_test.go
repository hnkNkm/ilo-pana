package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

func newDoClient(t *testing.T, cfg *config.Config) *Client {
	t.Helper()
	if cfg.Headers == nil {
		cfg.Headers = map[string]string{}
	}
	if cfg.Method == "" {
		cfg.Method = "GET"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return c
}

func headerValue(fields []Header, name string) (string, bool) {
	for _, f := range fields {
		if strings.EqualFold(f.Name, name) {
			return f.Value, true
		}
	}
	return "", false
}

func TestDo_ReturnsTheWholeExchange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Add("Set-Cookie", "a=1; Path=/")
		w.Header().Add("Set-Cookie", "b=2; Path=/")
		w.Header().Set("X-Zeta", "z")
		w.Header().Set("X-Alpha", "a")
		w.WriteHeader(http.StatusTeapot)
		w.Write([]byte("short and stout"))
	}))
	defer srv.Close()

	c := newDoClient(t, &config.Config{Method: "POST", URL: srv.URL + "/brew?x=1", Data: "hello", Headers: map[string]string{"X-Mine": "1"}})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if res.StatusCode != 418 || res.Status != "418 I'm a teapot" || res.Proto != "HTTP/1.1" {
		t.Errorf("status = %d %q %q", res.StatusCode, res.Status, res.Proto)
	}
	if res.URL != srv.URL+"/brew?x=1" {
		t.Errorf("URL = %q", res.URL)
	}
	if string(res.Body) != "short and stout" || res.Truncated {
		t.Errorf("body = %q truncated=%v", res.Body, res.Truncated)
	}
	if res.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("ContentType = %q", res.ContentType)
	}
	if res.Elapsed <= 0 {
		t.Errorf("Elapsed = %v", res.Elapsed)
	}

	// Headers: sorted by name, repeated values preserved in order.
	var names []string
	for _, h := range res.Headers {
		names = append(names, h.Name)
	}
	if got := strings.Join(names, ","); !strings.HasPrefix(got, "Content-Length,Content-Type,Date,Set-Cookie,Set-Cookie,X-Alpha,X-Zeta") {
		t.Errorf("header order = %s", got)
	}
	if got := res.HeaderValues("set-cookie"); len(got) != 2 || got[0] != "a=1; Path=/" || got[1] != "b=2; Path=/" {
		t.Errorf("Set-Cookie values = %v", got)
	}
	if got := res.HeaderMap()["Set-Cookie"]; len(got) != 2 {
		t.Errorf("HeaderMap lost duplicates: %v", got)
	}
}

func TestDo_RequestIsReportedAsSentOnTheWire(t *testing.T) {
	var gotHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		}
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "sessions")

	login := newDoClient(t, &config.Config{URL: srv.URL + "/login", SessionName: "s", SessionDir: dir})
	if _, err := login.Do(context.Background()); err != nil {
		t.Fatal(err)
	}

	c := newDoClient(t, &config.Config{
		Method: "POST", URL: srv.URL + "/x", Data: `{"a":1}`, SessionName: "s", SessionDir: dir,
		Headers: map[string]string{"Content-Type": "application/json"},
	})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotHost != strings.TrimPrefix(srv.URL, "http://") {
		t.Fatalf("server saw Host %q", gotHost)
	}

	req := res.Request
	if req.Method != "POST" || req.URL != srv.URL+"/x" || string(req.Body) != `{"a":1}` || req.BodySize != 7 {
		t.Errorf("request = %+v", req)
	}
	for name, want := range map[string]string{
		"Host":           strings.TrimPrefix(srv.URL, "http://"),
		"Content-Length": "7",
		"Content-Type":   "application/json",
		"Cookie":         "sid=abc", // from the session jar, not from the config
	} {
		if got, ok := headerValue(req.Headers, name); !ok || got != want {
			t.Errorf("%s = %q (present %v), want %q; headers: %+v", name, got, ok, want, req.Headers)
		}
	}
	if got, ok := headerValue(req.Headers, "User-Agent"); !ok || !strings.HasPrefix(got, "Go-http-client") {
		t.Errorf("User-Agent = %q, %v; net/http's own header must be reported", got, ok)
	}
}

func TestDo_HostHeaderOverrideIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	c := newDoClient(t, &config.Config{URL: srv.URL, Headers: map[string]string{"Host": "example.org"}})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := headerValue(res.Request.Headers, "Host"); got != "example.org" {
		t.Errorf("Host = %q, want example.org; headers: %+v", got, res.Request.Headers)
	}
}

func TestDo_BodyLimitFlagsTruncation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()

	c := newDoClient(t, &config.Config{URL: srv.URL})
	c.MaxBodyBytes = 40
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Body) != 40 || !res.Truncated {
		t.Errorf("body len = %d truncated = %v, want 40 and true", len(res.Body), res.Truncated)
	}

	c.MaxBodyBytes = 100 // exactly the size: not truncated
	if res, _ = c.Do(context.Background()); len(res.Body) != 100 || res.Truncated {
		t.Errorf("body len = %d truncated = %v, want 100 and false", len(res.Body), res.Truncated)
	}

	c.MaxBodyBytes = 0 // unlimited
	if res, _ = c.Do(context.Background()); len(res.Body) != 100 || res.Truncated {
		t.Errorf("unlimited: body len = %d truncated = %v", len(res.Body), res.Truncated)
	}
}

func TestDo_RecordsRedirectChain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			http.Redirect(w, r, "/b", http.StatusMovedPermanently)
		case "/b":
			http.Redirect(w, r, "/c", http.StatusFound)
		default:
			w.Write([]byte("end"))
		}
	}))
	defer srv.Close()

	c := newDoClient(t, &config.Config{URL: srv.URL + "/a"})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Hop{
		{Method: "GET", URL: srv.URL + "/a", StatusCode: 301},
		{Method: "GET", URL: srv.URL + "/b", StatusCode: 302},
	}
	if len(res.Redirects) != 2 || res.Redirects[0] != want[0] || res.Redirects[1] != want[1] {
		t.Errorf("Redirects = %+v, want %+v", res.Redirects, want)
	}
	if res.URL != srv.URL+"/c" || string(res.Body) != "end" || res.StatusCode != 200 {
		t.Errorf("final = %s %d %q", res.URL, res.StatusCode, res.Body)
	}
	// Request describes the first request only.
	if res.Request.URL != srv.URL+"/a" {
		t.Errorf("Request.URL = %q", res.Request.URL)
	}
}

func TestDo_ErrorKeepsTheRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing listens any more

	c := newDoClient(t, &config.Config{Method: "POST", URL: url, Data: "x"})
	res, err := c.Do(context.Background())
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if res == nil || res.Request.Method != "POST" || res.Request.URL != url || string(res.Request.Body) != "x" {
		t.Errorf("result on error = %+v, want the request that was attempted", res)
	}
}

func TestDo_HTTPErrorStatusIsNotAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := newDoClient(t, &config.Config{URL: srv.URL, FailStatus: true})
	res, err := c.Do(context.Background())
	if err != nil || res.StatusCode != 500 {
		t.Errorf("Do() = %v, %v; want the 500 response without an error (--fail is the CLI's business)", res, err)
	}
}

func TestDo_ReportsSessionSaveFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Path: "/"})
	}))
	defer srv.Close()

	// A read-only sessions directory makes saving fail.
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(dir, 0500); err != nil {
		t.Fatal(err)
	}
	c := newDoClient(t, &config.Config{URL: srv.URL, SessionName: "s", SessionDir: dir})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatalf("a failed session save must not fail the request: %v", err)
	}
	if res.SessionSaveErr == nil || res.StatusCode != 200 {
		t.Errorf("SessionSaveErr = %v, status %d", res.SessionSaveErr, res.StatusCode)
	}
}
