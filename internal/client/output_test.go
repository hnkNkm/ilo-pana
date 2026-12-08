package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

const jsonBody = `{"b":1,"a":[1,2]}`

func jsonServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Add("Set-Cookie", "sid=abcdef123456; Path=/")
		w.Header().Add("Set-Cookie", "other=1; Path=/")
		w.Header().Set("X-Api-Key", "server-secret-key")
		reply(w, jsonBody)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// execute runs the CLI path with captured stdout/stderr.
func execute(t *testing.T, cfg *config.Config) (stdout, stderr string, err error) {
	t.Helper()
	c := newDoClient(t, cfg)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	err = c.Execute()
	return out.String(), errb.String(), err
}

func TestExecute_StdoutCarriesOnlyTheBody(t *testing.T) {
	srv := jsonServer(t)
	stdout, stderr, err := execute(t, &config.Config{
		Method: "POST", URL: srv.URL + "/x", Data: `{"k":"v"}`,
		Headers: map[string]string{"Authorization": "Bearer very-secret-token", "Content-Type": "application/json"},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if stdout != jsonBody {
		t.Errorf("stdout = %q, want exactly the body %q (raw when not a terminal)", stdout, jsonBody)
	}
	for _, want := range []string{
		"→ POST " + srv.URL + "/x",
		"→ Authorization: Bearer***MASKED***",
		"→ Content-Length: 9",
		"→ Content-Type: application/json",
		`→   "k": "v"`,
		"← HTTP/1.1 200 OK (",
		"← Content-Type: application/json",
		"← X-Api-Key: server***MASKED***",
		"← Set-Cookie: sid=ab***MASKED***",
		"← Set-Cookie: other=***MASKED***", // second value, own line
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "very-secret-token") || strings.Contains(stderr, "server-secret-key") {
		t.Errorf("secrets leaked on stderr:\n%s", stderr)
	}
	if strings.Contains(stderr, jsonBody) {
		t.Errorf("the body must not be on stderr:\n%s", stderr)
	}
}

func TestExecute_HeadersAreSortedOneLinePerValue(t *testing.T) {
	srv := jsonServer(t)
	_, stderr, err := execute(t, &config.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, line := range strings.Split(stderr, "\n") {
		if rest, ok := strings.CutPrefix(line, "← "); ok && strings.Contains(rest, ": ") {
			names = append(names, strings.SplitN(rest, ":", 2)[0])
		}
	}
	want := "Content-Length,Content-Type,Date,Set-Cookie,Set-Cookie,X-Api-Key"
	if got := strings.Join(names, ","); got != want {
		t.Errorf("response header lines = %s, want %s", got, want)
	}
}

func TestExecute_VerboseUnmasks(t *testing.T) {
	srv := jsonServer(t)
	_, stderr, err := execute(t, &config.Config{URL: srv.URL, Verbose: true, Headers: map[string]string{"Authorization": "Bearer very-secret-token"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, "→ Authorization: Bearer very-secret-token") || !strings.Contains(stderr, "← X-Api-Key: server-secret-key") {
		t.Errorf("-v should show secrets:\n%s", stderr)
	}
	if !strings.Contains(stderr, "timing:") {
		t.Errorf("-v should show the timing breakdown:\n%s", stderr)
	}
}

func TestExecute_SilentSuppressesDiagnostics(t *testing.T) {
	srv := jsonServer(t)
	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL, Silent: true, Timing: true})
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing with -s", stderr)
	}
	if stdout != jsonBody {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestExecute_IncludeWritesStatusAndHeadersToStdout(t *testing.T) {
	srv := jsonServer(t)
	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL, Include: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout, "HTTP/1.1 200 OK\nContent-Length: ") {
		t.Errorf("stdout should start with the status line and headers:\n%s", stdout)
	}
	if !strings.HasSuffix(stdout, "\n\n"+jsonBody) {
		t.Errorf("stdout should end with a blank line and the body:\n%s", stdout)
	}
	if !strings.Contains(stdout, "X-Api-Key: server***MASKED***") {
		t.Errorf("-i headers must still be masked:\n%s", stdout)
	}
	if strings.Contains(stderr, "← HTTP/1.1") {
		t.Errorf("headers must not be printed twice:\n%s", stderr)
	}
	if !strings.Contains(stderr, "→ GET") {
		t.Errorf("the request still goes to stderr:\n%s", stderr)
	}
}

func TestExecute_OutputFileReceivesTheBody(t *testing.T) {
	srv := jsonServer(t)
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, []byte("old content that is longer than the new body, to prove truncation"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL, OutputFile: path})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing with -o", stdout)
	}
	if data, _ := os.ReadFile(path); string(data) != jsonBody {
		t.Errorf("file = %q, want the body (existing files are overwritten)", data)
	}
	if !strings.Contains(stderr, "saved 17 bytes to "+path) {
		t.Errorf("stderr should confirm the save:\n%s", stderr)
	}

	// New files are created world-readable like curl's (subject to umask).
	fresh := filepath.Join(t.TempDir(), "fresh.json")
	if _, _, err := execute(t, &config.Config{URL: srv.URL, OutputFile: fresh}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm()&0o400 == 0 {
		t.Errorf("fresh file stat = %v, %v", info, err)
	}

	// An unwritable target is an error.
	bad := filepath.Join(t.TempDir(), "missing-dir", "out.json")
	if _, _, err := execute(t, &config.Config{URL: srv.URL, OutputFile: bad}); err == nil || !strings.Contains(err.Error(), "failed to write output file") {
		t.Errorf("error = %v, want a write failure", err)
	}
}

func TestExecute_PrettyPrintsJSONOnlyOnATerminal(t *testing.T) {
	srv := jsonServer(t)
	old := isTerminal
	defer func() { isTerminal = old }()
	isTerminal = func(io.Writer) bool { return true }

	pretty := "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2\n  ]\n}\n"
	stdout, _, err := execute(t, &config.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != pretty {
		t.Errorf("terminal stdout = %q, want %q (key order kept, trailing newline)", stdout, pretty)
	}

	// --raw forces the body as received, even on a terminal.
	stdout, _, err = execute(t, &config.Config{URL: srv.URL, Raw: true})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != jsonBody+"\n" {
		t.Errorf("raw terminal stdout = %q", stdout)
	}

	// -o never pretty-prints.
	path := filepath.Join(t.TempDir(), "o.json")
	if _, _, err := execute(t, &config.Config{URL: srv.URL, OutputFile: path}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != jsonBody {
		t.Errorf("file = %q, want the raw body", data)
	}
}

func TestExecute_NonJSONIsNeverReformatted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		reply(w, `{"looks":"like json"}`)
	}))
	defer srv.Close()
	old := isTerminal
	defer func() { isTerminal = old }()
	isTerminal = func(io.Writer) bool { return true }

	stdout, _, err := execute(t, &config.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != `{"looks":"like json"}`+"\n" {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestExecute_BinaryBodyPassesThroughUntouched(t *testing.T) {
	payload := []byte{0x00, 0xff, 0x10, '\r', '\n', 0x80}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload) // binary payload
	}))
	defer srv.Close()
	stdout, _, err := execute(t, &config.Config{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != string(payload) {
		t.Errorf("stdout = %x, want %x", stdout, payload)
	}
}

func TestExecute_SessionWarningGoesToStderr(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Path: "/"})
		reply(w, "body")
	}))
	defer srv.Close()
	if os.Geteuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(dir, 0o500); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL, SessionName: "s", SessionDir: dir})
	if err != nil {
		t.Fatalf("a failed session save must not fail the request: %v", err)
	}
	if stdout != "body" || !strings.Contains(stderr, "Warning: failed to save session") {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
	// ...and -s hides the warning.
	_, stderr, _ = execute(t, &config.Config{URL: srv.URL, SessionName: "s", SessionDir: dir, Silent: true})
	if stderr != "" {
		t.Errorf("-s stderr = %q", stderr)
	}
}

func TestExecute_PrintsRedirectsAndEmptyBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL + "/old"})
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, want := range []string{"↪ 301 GET " + srv.URL + "/old", "← HTTP/1.1 204 No Content", "← (empty response body)"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
}

func TestExecute_RequestIsPrintedEvenWhenItFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	_, stderr, err := execute(t, &config.Config{URL: url})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(stderr, "→ GET "+url) || strings.Contains(stderr, "←") {
		t.Errorf("stderr = %q, want the request line only", stderr)
	}
}

func TestExitCodes(t *testing.T) {
	// 22: --fail on an HTTP error
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 404) }))
	defer failSrv.Close()
	_, _, err := execute(t, &config.Config{URL: failSrv.URL, FailStatus: true})
	if got := ExitCode(err); got != ExitHTTPStatus || !strings.Contains(err.Error(), "HTTP status 404") {
		t.Errorf("--fail: exit %d, error %v; want 22 mentioning the status", got, err)
	}
	// without --fail a 404 is fine
	if _, _, err := execute(t, &config.Config{URL: failSrv.URL}); err != nil || ExitCode(err) != 0 {
		t.Errorf("404 without --fail: %v", err)
	}

	// 3: connection refused
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	_, _, err = execute(t, &config.Config{URL: closedURL})
	if got := ExitCode(err); got != ExitConnection {
		t.Errorf("refused: exit %d, error %v; want 3", got, err)
	}

	// 3: TLS certificate not trusted
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer tlsSrv.Close()
	_, _, err = execute(t, &config.Config{URL: tlsSrv.URL})
	if got := ExitCode(err); got != ExitConnection {
		t.Errorf("untrusted certificate: exit %d, error %v; want 3", got, err)
	}

	// 4: timeout
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	_, _, err = execute(t, &config.Config{URL: slow.URL, Timeout: 50 * time.Millisecond})
	if got := ExitCode(err); got != ExitTimeout {
		t.Errorf("timeout: exit %d, error %v; want 4", got, err)
	}

	// 1: anything else (invalid URL)
	_, _, err = execute(t, &config.Config{URL: "not a url"})
	if got := ExitCode(err); got != ExitGeneral {
		t.Errorf("invalid URL: exit %d, error %v; want 1", got, err)
	}
}

func TestExitCodeClassification(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"dns", fmt.Errorf("request failed: %w", &net.DNSError{Err: "no such host", Name: "x.invalid", IsNotFound: true}), ExitConnection},
		{"dns timeout counts as timeout", &net.DNSError{Err: "i/o timeout", IsTimeout: true}, ExitTimeout},
		{"unexpected eof", fmt.Errorf("request failed: %w", io.ErrUnexpectedEOF), ExitConnection},
		{"tls alert", fmt.Errorf("x: %w", tls.AlertError(40)), ExitConnection},
		{"deadline", fmt.Errorf("x: %w", context.DeadlineExceeded), ExitTimeout},
		{"canceled", fmt.Errorf("x: %w", context.Canceled), ExitGeneral},
		{"explicit", &ExitError{Code: ExitAssertion, Err: errors.New("assertions failed")}, ExitAssertion},
		{"explicit wrapped", fmt.Errorf("ctx: %w", &ExitError{Code: 22, Err: errors.New("x")}), 22},
		{"plain", errors.New("boom"), ExitGeneral},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.want {
			t.Errorf("%s: ExitCode = %d, want %d", tt.name, got, tt.want)
		}
	}
}
