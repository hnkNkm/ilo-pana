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

func TestDo_TimingBreakdownPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(30 * time.Millisecond) // time to first byte
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := newDoClient(t, &config.Config{URL: srv.URL})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tm := res.Timing
	if tm.Total != res.Elapsed {
		t.Errorf("Total = %v, want Elapsed %v", tm.Total, res.Elapsed)
	}
	if tm.FirstByte < 30*time.Millisecond || tm.FirstByte > tm.Total {
		t.Errorf("FirstByte = %v, want >= 30ms and <= Total %v", tm.FirstByte, tm.Total)
	}
	if tm.Connect <= 0 {
		t.Errorf("Connect = %v, want > 0 for a fresh connection", tm.Connect)
	}
	if tm.TLS != 0 {
		t.Errorf("TLS = %v, want 0 for plain HTTP", tm.TLS)
	}
	if tm.DNS != 0 {
		t.Errorf("DNS = %v, want 0 for an IP-literal host", tm.DNS)
	}
	if tm.Download != tm.Total-tm.FirstByte {
		t.Errorf("Download = %v, want Total-FirstByte = %v", tm.Download, tm.Total-tm.FirstByte)
	}
	if tm.Connect+tm.TLS+tm.DNS > tm.FirstByte {
		t.Errorf("connection phases %v exceed time to first byte %v", tm.Connect+tm.TLS+tm.DNS, tm.FirstByte)
	}
}

func TestDo_TimingIsZeroForReusedConnections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()

	c := newDoClient(t, &config.Config{URL: srv.URL})
	first, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.Timing.Connect <= 0 {
		t.Errorf("first Connect = %v, want > 0", first.Timing.Connect)
	}
	if second.Timing.Connect != 0 || second.Timing.TLS != 0 || second.Timing.DNS != 0 {
		t.Errorf("reused connection timing = %+v, want zero connection phases", second.Timing)
	}
	if second.Timing.FirstByte <= 0 || second.Timing.Total <= 0 {
		t.Errorf("reused connection timing = %+v, want first byte and total", second.Timing)
	}
}

func TestDo_TimingIncludesTLSHandshake(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()

	c := newDoClient(t, &config.Config{URL: srv.URL})
	c.httpClient.Transport = srv.Client().Transport // trust the test certificate
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Timing.TLS <= 0 || res.Timing.Connect <= 0 {
		t.Errorf("timing = %+v, want TLS and Connect > 0", res.Timing)
	}
}

func TestFormatTiming(t *testing.T) {
	got := formatTiming(Timing{Connect: 400 * time.Microsecond, FirstByte: 12 * time.Millisecond, Download: 3 * time.Millisecond, Total: 15 * time.Millisecond})
	want := "timing: connect 0.4ms | first byte 12ms | download 3.0ms | total 15ms"
	if got != want {
		t.Errorf("formatTiming = %q, want %q", got, want)
	}
	// Phases that did not happen are left out.
	if strings.Contains(got, "dns") || strings.Contains(got, "tls") {
		t.Errorf("absent phases shown: %q", got)
	}
}

func TestPrintResult_ShowsTimingOnlyWhenAsked(t *testing.T) {
	res := &Result{
		Request: RequestInfo{Method: "GET", URL: "http://x"}, Proto: "HTTP/1.1", Status: "200 OK", Body: []byte("hi"),
		Timing: Timing{FirstByte: time.Millisecond, Total: 2 * time.Millisecond},
	}
	var plain, withTiming, verbose bytes.Buffer
	printResult(&plain, res, printOptions{}, true)
	printResult(&withTiming, res, printOptions{Timing: true}, true)
	printResult(&verbose, res, printOptions{Verbose: true}, true)

	if strings.Contains(plain.String(), "timing:") {
		t.Errorf("timing shown without --timing:\n%s", plain.String())
	}
	if !strings.Contains(withTiming.String(), "timing: first byte") || !strings.Contains(verbose.String(), "timing: first byte") {
		t.Errorf("timing missing with --timing / -v:\n%s\n%s", withTiming.String(), verbose.String())
	}
}
