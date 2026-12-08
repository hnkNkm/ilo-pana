package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

func TestExecuteForGUI_RequestAsSent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, "ok") }))
	defer srv.Close()

	c, err := New(&config.Config{
		Method:  "POST",
		URL:     srv.URL + "/submit",
		Data:    `{"name":"pikachu"}`,
		Headers: map[string]string{"Authorization": "Bearer secret-token", "Content-Type": "application/json"},
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	req := data.Request
	if req.Method != "POST" || req.URL != srv.URL+"/submit" || req.BodySize != 18 || req.Body != `{"name":"pikachu"}` || req.BodyIsBinary {
		t.Errorf("request = %+v", req)
	}
	got := map[string]string{}
	for _, h := range req.Headers {
		got[h.Name] = h.Value
	}
	// Headers as written: unmasked, including the ones net/http adds.
	if got["Authorization"] != "Bearer secret-token" || got["Content-Type"] != "application/json" || got["User-Agent"] == "" || got["Content-Length"] != "18" {
		t.Errorf("sent headers = %+v", got)
	}
	if data.Timing.TotalMs <= 0 || data.Timing.FirstByteMs <= 0 || data.Timing.TotalMs < data.Timing.FirstByteMs {
		t.Errorf("timing = %+v", data.Timing)
	}
	if len(data.Redirects) != 0 {
		t.Errorf("redirects = %+v, want none", data.Redirects)
	}
}

func TestExecuteForGUI_RedirectsAndCookies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			http.Redirect(w, r, "/b", http.StatusMovedPermanently)
		case "/b":
			http.Redirect(w, r, "/c", http.StatusFound)
		default:
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: 60})
			reply(w, "end")
		}
	}))
	defer srv.Close()

	data, err := guiClient(t, srv.URL+"/a").ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Redirects) != 2 || data.Redirects[0].StatusCode != 301 || !strings.HasSuffix(data.Redirects[0].URL, "/a") ||
		data.Redirects[1].StatusCode != 302 || !strings.HasSuffix(data.Redirects[1].URL, "/b") {
		t.Errorf("redirects = %+v", data.Redirects)
	}
	if !strings.HasSuffix(data.URL, "/c") {
		t.Errorf("final URL = %q", data.URL)
	}
	if len(data.Cookies) != 1 {
		t.Fatalf("cookies = %+v", data.Cookies)
	}
	if c := data.Cookies[0]; c.Name != "sid" || c.Value != "abc" || c.Path != "/" || !c.HTTPOnly || !c.Secure || c.SameSite != "Lax" || c.MaxAge != 60 {
		t.Errorf("cookie = %+v", c)
	}
}

func TestExecuteForGUI_BinaryRequestBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, "ok") }))
	defer srv.Close()
	c, err := New(&config.Config{
		Method: "POST", URL: srv.URL, Headers: map[string]string{}, Timeout: 5 * time.Second,
		BodyFormat: config.BodyFormatMultipart,
		FormFields: []config.FormField{{Key: "f", IsFile: true, FileName: "a.bin", FileContent: []byte{0xff, 0x00, 0x01}, ContentType: "application/octet-stream"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	if !data.Request.BodyIsBinary || data.Request.Body != "" || data.Request.BodySize <= 0 {
		t.Errorf("request = %+v, want a binary body with its size", data.Request)
	}
}
