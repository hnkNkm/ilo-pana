package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(args ...string) (code int, stdout, stderr string) {
	var out, errb strings.Builder
	code = run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRun_HelpPrintsFullUsageAndExitsZero(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"-X", "POST", "-h"}} {
		code, stdout, stderr := runCLI(args...)
		if code != 0 {
			t.Errorf("run(%v) exit = %d, want 0 (stderr: %s)", args, code, stderr)
		}
		for _, want := range []string{"Usage:", "-timeout", "-session-new", "-env-file", "--fail"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("run(%v) stdout missing %q:\n%s", args, want, stdout)
			}
		}
		if strings.Contains(stdout, "Run 'ilo-pana --help'") {
			t.Errorf("run(%v) printed the self-referencing stub", args)
		}
	}
}

func TestRun_Version(t *testing.T) {
	code, stdout, _ := runCLI("--version")
	if code != 0 || !strings.Contains(stdout, "ilo-pana dev (commit none, built unknown)") {
		t.Errorf("run(--version) = %d, %q", code, stdout)
	}
}

func TestRun_UsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{
		{"-bogus", "https://x.test"},
		{"https://x.test", "extra"},
		{"-timeout", "-1s", "https://x.test"},
	} {
		code, _, stderr := runCLI(args...)
		if code != 2 || !strings.Contains(stderr, "Usage:") {
			t.Errorf("run(%v) = %d, stderr %q; want exit 2 with usage", args, code, stderr)
		}
	}
}

func TestRun_RuntimeErrorsExitOne(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.env")
	if code, _, stderr := runCLI("-env-file", missing, "https://x.test"); code != 1 || !strings.Contains(stderr, "nope.env") {
		t.Errorf("missing --env-file: exit %d, stderr %q", code, stderr)
	}
	if code, _, _ := runCLI(); code != 1 {
		t.Errorf("missing URL: exit %d, want 1", code)
	}
}

// The reproduced bug: flags after the URL were silently dropped and a GET
// was sent.
func TestRun_FlagsAfterURLAreApplied(t *testing.T) {
	var method, ctype, host, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ctype, host = r.Method, r.Header.Get("Content-Type"), r.Host
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}))
	defer srv.Close()

	envFile := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(envFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	// Keep the request/response dump out of the test log.
	oldOut := os.Stdout
	devnull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	os.Stdout = devnull
	code, _, stderr := runCLI("-env-file", envFile, srv.URL+"/a", "-d", `{"k":1}`, "-H", "Host: example.org")
	os.Stdout = oldOut
	devnull.Close()

	if code != 0 {
		t.Fatalf("exit = %d, stderr: %s", code, stderr)
	}
	if method != "POST" || body != `{"k":1}` || ctype != "application/json" || host != "example.org" {
		t.Errorf("server saw method=%q body=%q content-type=%q host=%q", method, body, ctype, host)
	}
}
