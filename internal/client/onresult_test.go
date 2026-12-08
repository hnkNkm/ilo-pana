package client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

func TestExecuteContext_OnResultHook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		reply(w, "short and stout")
	}))
	defer srv.Close()

	c, err := New(&config.Config{Method: "GET", URL: srv.URL, Timeout: 5 * time.Second, Headers: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr

	var got *Result
	calls := 0
	c.OnResult = func(r *Result) {
		calls++
		got = r
		// The hook runs before the response is printed (the request line is
		// already out, since it is shown even for failed requests).
		if stdout.Len() != 0 || strings.Contains(stderr.String(), "←") {
			t.Errorf("response already printed when OnResult ran: %q / %q", stdout.String(), stderr.String())
		}
	}
	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatalf("ExecuteContext() error = %v", err)
	}
	if calls != 1 || got == nil || got.StatusCode != http.StatusTeapot || string(got.Body) != "short and stout" {
		t.Errorf("OnResult calls = %d, result = %+v", calls, got)
	}
	if stdout.Len() == 0 {
		t.Error("the response was not printed after the hook")
	}
}

func TestExecuteContext_OnResultNotCalledOnFailure(t *testing.T) {
	c, err := New(&config.Config{Method: "GET", URL: "http://127.0.0.1:1/", Timeout: time.Second, Headers: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	c.Stdout, c.Stderr = &bytes.Buffer{}, &bytes.Buffer{}
	c.OnResult = func(*Result) { t.Error("OnResult must not run when the request failed") }
	if err := c.ExecuteContext(context.Background()); err == nil {
		t.Fatal("ExecuteContext() should fail for a closed port")
	}
}
