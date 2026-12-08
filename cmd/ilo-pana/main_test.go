package main

import (
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runCLI(args ...string) (code int, stdout, stderr string) {
	return runCLIWithStdin("", args...)
}

func runCLIWithStdin(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errb strings.Builder
	code = run(args, strings.NewReader(stdin), &out, &errb)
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

func emptyEnvFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The reproduced bug: flags after the URL were silently dropped and a GET
// was sent.
func TestRun_FlagsAfterURLAreApplied(t *testing.T) {
	var method, ctype, host, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ctype, host = r.Method, r.Header.Get("Content-Type"), r.Host
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Write([]byte("response body"))
	}))
	defer srv.Close()

	code, stdout, stderr := runCLI("-env-file", emptyEnvFile(t), srv.URL+"/a", "-d", `{"k":1}`, "-H", "Host: example.org")
	if code != 0 {
		t.Fatalf("exit = %d, stderr: %s", code, stderr)
	}
	if method != "POST" || body != `{"k":1}` || ctype != "application/json" || host != "example.org" {
		t.Errorf("server saw method=%q body=%q content-type=%q host=%q", method, body, ctype, host)
	}
	// stdout is the body and nothing else; the exchange is on stderr.
	if stdout != "response body" {
		t.Errorf("stdout = %q, want only the body", stdout)
	}
	if !strings.Contains(stderr, "→ POST "+srv.URL+"/a") || !strings.Contains(stderr, "← HTTP/1.1 200 OK") {
		t.Errorf("stderr should describe the exchange:\n%s", stderr)
	}
}

func TestRun_SilentAndPipeFriendly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"a":1}`))
	}))
	defer srv.Close()

	code, stdout, stderr := runCLI("-s", "-env-file", emptyEnvFile(t), "-var", "X=1", "-H", "A: 1", "-H", "a: 2", srv.URL+"/{{UNDEFINED}}")
	if code != 0 || stdout != `{"a":1}` {
		t.Errorf("exit %d stdout %q", code, stdout)
	}
	if stderr != "" {
		t.Errorf("-s must silence every diagnostic (undefined variable, duplicate header, local address, request/response), got:\n%s", stderr)
	}
}

func TestRun_ExitCodes(t *testing.T) {
	envFile := emptyEnvFile(t)
	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nope", 404) }))
	defer notFound.Close()
	if code, _, _ := runCLI("-env-file", envFile, notFound.URL); code != 0 {
		t.Errorf("404 without --fail: exit %d, want 0", code)
	}
	if code, _, stderr := runCLI("-env-file", envFile, "--fail", notFound.URL); code != 22 || !strings.Contains(stderr, "HTTP status 404") {
		t.Errorf("--fail on 404: exit %d, stderr %q; want 22", code, stderr)
	}

	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	if code, _, _ := runCLI("-env-file", envFile, closedURL); code != 3 {
		t.Errorf("connection refused: exit %d, want 3", code)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	if code, _, _ := runCLI("-env-file", envFile, "-timeout", "50ms", slow.URL); code != 4 {
		t.Errorf("timeout: exit %d, want 4", code)
	}

	if code, _, _ := runCLI("-env-file", envFile, "ftp://x.test"); code != 1 {
		t.Errorf("unsupported scheme: exit %d, want 1", code)
	}
}

func TestRun_UsageDocumentsExitCodesAndOutput(t *testing.T) {
	_, stdout, _ := runCLI("--help")
	for _, want := range []string{"Exit codes:", "22  HTTP status >= 400 with --fail", "4   timeout", "3   connection, DNS or TLS failure", "5   an --assert check failed",
		"-s ", "-i ", "-o ", "-raw", "-timing", "only the response body"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("usage missing %q:\n%s", want, stdout)
		}
	}
}

func TestRun_BodyOptionsReachTheServer(t *testing.T) {
	type seen struct {
		method, ctype, accept, body, user, pass, fileName, fileBody, field string
	}
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = seen{method: r.Method, ctype: r.Header.Get("Content-Type"), accept: r.Header.Get("Accept")}
		got.user, got.pass, _ = r.BasicAuth()
		if strings.HasPrefix(got.ctype, "multipart/form-data") {
			if err := r.ParseMultipartForm(1 << 20); err == nil {
				got.field = r.FormValue("name")
				if f, h, err := r.FormFile("doc"); err == nil {
					b, _ := io.ReadAll(f)
					got.fileName, got.fileBody = h.Filename, string(b)
				}
			}
			return
		}
		b, _ := io.ReadAll(r.Body)
		got.body = string(b)
	}))
	defer srv.Close()
	env := emptyEnvFile(t)

	// stdin body, curl-style newline stripping does not apply to --data-binary
	if code, _, stderr := runCLIWithStdin("{\"from\":\"stdin\"}\n", "-s", "-env-file", env, "--data-binary", "@-", srv.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got.method != "POST" || got.body != "{\"from\":\"stdin\"}\n" || got.ctype != "application/json" {
		t.Errorf("stdin body: %+v", got)
	}

	// --json and -u
	if code, _, stderr := runCLI("-s", "-env-file", env, "-u", "alice:pw", "--json", `{"a":1}`, srv.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got.method != "POST" || got.ctype != "application/json" || got.accept != "application/json" || got.user != "alice" || got.pass != "pw" {
		t.Errorf("--json/-u: %+v", got)
	}

	// urlencoded
	if code, _, stderr := runCLI("-s", "-env-file", env, "--data-urlencode", "q=a b&c", srv.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got.ctype != "application/x-www-form-urlencoded" || got.body != "q=a+b%26c" {
		t.Errorf("--data-urlencode: %+v", got)
	}

	// multipart with a file
	doc := filepath.Join(t.TempDir(), "doc.txt")
	if err := os.WriteFile(doc, []byte("file body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI("-s", "-env-file", env, "-F", "name=ann", "-F", "doc=@"+doc+";filename=renamed.txt", srv.URL); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got.field != "ann" || got.fileName != "renamed.txt" || got.fileBody != "file body" {
		t.Errorf("multipart: %+v", got)
	}

	// conflicting body flags: usage error, exit 2
	if code, _, stderr := runCLI("-env-file", env, "-d", "a=1", "-F", "k=v", srv.URL); code != 2 || !strings.Contains(stderr, "conflicting body options") {
		t.Errorf("conflict: exit %d, stderr %q", code, stderr)
	}
}

func TestRun_TLSOptions(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secure")) }))
	defer srv.Close()
	env := emptyEnvFile(t)

	if code, _, _ := runCLI("-s", "-env-file", env, srv.URL); code != 3 {
		t.Errorf("untrusted certificate: exit %d, want 3", code)
	}
	if code, stdout, _ := runCLI("-s", "-env-file", env, "-k", srv.URL); code != 0 || stdout != "secure" {
		t.Errorf("-k: exit %d, stdout %q", code, stdout)
	}

	ca := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ca, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := runCLI("-s", "-env-file", env, "--cacert", ca, srv.URL); code != 0 || stdout != "secure" {
		t.Errorf("--cacert: exit %d, stdout %q", code, stdout)
	}
	if code, _, stderr := runCLI("-env-file", env, "--cacert", filepath.Join(t.TempDir(), "nope.pem"), srv.URL); code != 1 || !strings.Contains(stderr, "CA certificate") {
		t.Errorf("missing --cacert file: exit %d, stderr %q", code, stderr)
	}
}

func TestRun_RedirectOptions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		w.Write([]byte("end"))
	}))
	defer srv.Close()
	env := emptyEnvFile(t)

	if code, stdout, _ := runCLI("-s", "-env-file", env, srv.URL+"/start"); code != 0 || stdout != "end" {
		t.Errorf("default follows: exit %d, stdout %q", code, stdout)
	}
	code, stdout, stderr := runCLI("-env-file", env, "--no-follow", srv.URL+"/start")
	if code != 0 || !strings.Contains(stdout, `href="/end"`) || !strings.Contains(stderr, "← HTTP/1.1 302 Found") || !strings.Contains(stderr, "← Location: /end") {
		t.Errorf("--no-follow: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if code, _, _ := runCLI("-s", "-env-file", env, "--max-redirs", "0", srv.URL+"/start"); code != 0 {
		t.Errorf("--max-redirs 0: exit %d", code)
	}
}

func TestRun_AssertFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":{"id":42}}`))
	}))
	defer srv.Close()
	env := emptyEnvFile(t)

	code, stdout, stderr := runCLI("-s", "-env-file", env, "--assert", "status_equals:200", "--assert", "json_path_equals:data.id=42", srv.URL)
	if code != 0 || stdout != `{"data":{"id":42}}` || strings.Count(stderr, "[PASS]") != 2 {
		t.Errorf("passing: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}

	code, _, stderr = runCLI("-s", "-env-file", env, srv.URL, "--assert", "json_path_equals:data.id=43")
	if code != 5 || !strings.Contains(stderr, "[FAIL] json_path_equals:data.id=43") || !strings.Contains(stderr, "1 of 1 assertions failed") {
		t.Errorf("failing: exit %d, stderr:\n%s", code, stderr)
	}

	// Bad specs are usage errors.
	for _, spec := range []string{"bogus:1", "json_path_equals:data.id", "status_equals"} {
		if code, _, stderr := runCLI("-env-file", env, "--assert", spec, srv.URL); code != 2 || !strings.Contains(stderr, "invalid assertion") {
			t.Errorf("--assert %q: exit %d, stderr %q; want usage error", spec, code, stderr)
		}
	}
}

func TestRun_AssertList(t *testing.T) {
	code, stdout, _ := runCLI("--assert-list")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"status_equals:TARGET", "json_path_equals:TARGET=EXPECTED", "header_exists:TARGET", "response_time_below:TARGET", "body_matches:TARGET", "JSON paths:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("--assert-list missing %q:\n%s", want, stdout)
		}
	}
}
