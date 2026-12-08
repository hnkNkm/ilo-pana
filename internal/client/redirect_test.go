package client

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

var secretHeaders = map[string]string{
	"Authorization":  "Bearer a-token",
	"Cookie":         "manual=1",
	"X-Api-Key":      "key-123",
	"X-Custom-Token": "tok-456",
	"X-Session-Id":   "sess-789",
	"X-Trace-Id":     "trace-1", // not a secret
}

func newRedirectCfg(target string) *config.Config {
	headers := make(map[string]string, len(secretHeaders))
	for k, v := range secretHeaders {
		headers[k] = v
	}
	return &config.Config{Method: "GET", URL: target, Headers: headers, Timeout: 5 * time.Second}
}

// recordHeaders returns a server that stores the headers of its last request.
func recordHeaders(t *testing.T) (*httptest.Server, func() http.Header) {
	t.Helper()
	var last http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r.Header.Clone()
	}))
	t.Cleanup(srv.Close)
	return srv, func() http.Header { return last }
}

func TestRedirect_StripsSecretsOnHostChange(t *testing.T) {
	target, got := recordHeaders(t)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/landed", http.StatusFound)
	}))
	defer origin.Close()

	// origin and target are both 127.0.0.1 but on different ports.
	c, err := New(newRedirectCfg(origin.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteForGUI(); err != nil {
		t.Fatalf("ExecuteForGUI() error = %v", err)
	}
	h := got()
	if h == nil {
		t.Fatal("redirect target was never reached")
	}
	for name := range secretHeaders {
		if name == "X-Trace-Id" {
			continue
		}
		if h.Get(name) != "" {
			t.Errorf("%s was forwarded to another host: %q", name, h.Get(name))
		}
	}
	if h.Get("X-Trace-Id") != "trace-1" {
		t.Errorf("non-secret header lost: %v", h)
	}
}

func TestRedirect_StripsSecretsWhenHostnameChanges(t *testing.T) {
	target, got := recordHeaders(t)
	tu, _ := url.Parse(target.URL)
	// Same port, different hostname: 127.0.0.1 -> localhost.
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://localhost:"+tu.Port()+"/landed", http.StatusFound)
	}))
	defer origin.Close()

	c, err := New(newRedirectCfg(origin.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteForGUI(); err != nil {
		t.Fatalf("ExecuteForGUI() error = %v", err)
	}
	if h := got(); h == nil || h.Get("X-Api-Key") != "" || h.Get("X-Custom-Token") != "" {
		t.Errorf("secrets forwarded across hostnames: %v", h)
	}
}

func TestRedirect_KeepsHeadersOnSameHost(t *testing.T) {
	var landed http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/landed", http.StatusFound)
			return
		}
		landed = r.Header.Clone()
	}))
	defer srv.Close()

	c, err := New(newRedirectCfg(srv.URL + "/start"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteForGUI(); err != nil {
		t.Fatalf("ExecuteForGUI() error = %v", err)
	}
	for name, want := range secretHeaders {
		if landed.Get(name) != want {
			t.Errorf("%s = %q after same-host redirect, want %q", name, landed.Get(name), want)
		}
	}
}

func TestRedirect_ChainIsJudgedAgainstInitialHost(t *testing.T) {
	target, got := recordHeaders(t)
	// middle (other port) redirects on to target; origin sends the request to middle.
	middle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/end", http.StatusFound)
	}))
	defer middle.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, middle.URL+"/mid", http.StatusFound)
	}))
	defer origin.Close()

	c, err := New(newRedirectCfg(origin.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecuteForGUI(); err != nil {
		t.Fatalf("ExecuteForGUI() error = %v", err)
	}
	if h := got(); h == nil || h.Get("X-Api-Key") != "" {
		t.Errorf("secret reached the end of a cross-host chain: %v", h)
	}
}

func TestRedirect_StopsAfterTenHops(t *testing.T) {
	hops := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hops++
		http.Redirect(w, r, "/again", http.StatusFound)
	}))
	defer srv.Close()

	c, err := New(newRedirectCfg(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ExecuteForGUI()
	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Fatalf("ExecuteForGUI() error = %v, want redirect limit error", err)
	}
	if hops != 11 {
		t.Errorf("server saw %d requests, want 11 (the original plus 10 followed redirects)", hops)
	}
}

func TestSameHost(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{"http://a.test/x", "http://a.test/y", true},
		{"http://a.test:8080/x", "http://a.test:8080/y", true},
		{"http://a.test:8080/x", "http://a.test:9090/y", false},
		{"http://a.test/x", "http://b.test/y", false},
		{"http://a.test/x", "http://sub.a.test/y", false},
		{"http://a.test/x", "https://a.test/y", true},  // force-HTTPS upgrade
		{"https://a.test/x", "http://a.test/y", false}, // downgrade
		{"http://a.test:8080/x", "https://a.test:8443/y", false},
		{"https://a.test/x", "https://a.test:443/y", true},
		{"http://127.0.0.1:1/x", "http://localhost:1/y", false},
	}
	for _, tt := range tests {
		from, _ := url.Parse(tt.from)
		to, _ := url.Parse(tt.to)
		if got := sameHost(from, to); got != tt.want {
			t.Errorf("sameHost(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}
