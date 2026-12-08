package client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ilo-pana/internal/config"
	"ilo-pana/internal/response"
)

func guiClient(t *testing.T, url string) *Client {
	t.Helper()
	c, err := New(&config.Config{Method: "GET", URL: url, Headers: map[string]string{}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestExecuteForGUI_FinalURLAfterRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		reply(w, "done")
	}))
	defer srv.Close()
	data, err := guiClient(t, srv.URL+"/start").ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	if data.URL != srv.URL+"/end" || data.Body != "done" {
		t.Errorf("URL = %q body = %q, want the final URL", data.URL, data.Body)
	}
}

func TestExecuteForGUI_BinaryBody(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00IHDR")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer srv.Close()
	data, err := guiClient(t, srv.URL).ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	if !data.IsBinary || data.Body != "" || data.BodyBase64 == "" || data.SizeBytes != int64(len(png)) {
		t.Errorf("binary response = %+v", data)
	}
}

func TestExecuteForGUI_LargeBodyIsKeptAndFlagged(t *testing.T) {
	big := bytes.Repeat([]byte("a"), response.MaxResponseSize+10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(big)
	}))
	defer srv.Close()
	data, err := guiClient(t, srv.URL).ExecuteForGUI()
	if err != nil {
		t.Fatal(err)
	}
	if !data.Truncated || data.SizeBytes != response.MaxResponseSize || len(data.Body) != response.MaxResponseSize {
		t.Errorf("truncated = %v size = %d len(body) = %d", data.Truncated, data.SizeBytes, len(data.Body))
	}
}

func TestAssertionDataSeesBinaryBytesAndDuplicateHeaders(t *testing.T) {
	r := &Result{
		StatusCode: 200,
		Headers:    []Header{{Name: "Set-Cookie", Value: "a=1"}, {Name: "Set-Cookie", Value: "b=2"}},
		Body:       []byte{0xff, 'o', 'k'},
	}
	data := assertionData(r)
	if data.Body != string(r.Body) || len(data.Headers) != 2 || data.Headers[1].Value != "b=2" {
		t.Errorf("assertion data = %+v", data)
	}
}

func TestExecuteForGUIContext_UnmaskedHeadersEvenWithSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Api-Key", "secret-key-value")
		reply(w, "ok")
	}))
	defer srv.Close()
	data, err := guiClient(t, srv.URL).ExecuteForGUIContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range data.Headers {
		if h.Name == "X-Api-Key" && h.Value == "secret-key-value" {
			found = true
		}
	}
	if !found {
		t.Errorf("headers = %+v, want the unmasked X-Api-Key", data.Headers)
	}
}
