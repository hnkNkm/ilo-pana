package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ilo-pana/internal/session"
)

// chainServer logs in on /login (JSON body + ETag header) and echoes what
// later requests send on /me.
type chainServer struct {
	*httptest.Server
	mu   sync.Mutex
	auth string
	path string
}

func newChainServer(t *testing.T) *chainServer {
	t.Helper()
	cs := &chainServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.mu.Lock()
		cs.auth, cs.path = r.Header.Get("Authorization"), r.URL.Path
		cs.mu.Unlock()
		switch r.URL.Path {
		case "/login":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", `"v1"`)
			reply(w, `{"access_token":"tok-secret-123456","id":12345678901234567890,"user":{"name":"ann"}}`)
		case "/denied":
			w.Header().Set("X-Reason", "expired")
			w.WriteHeader(http.StatusUnauthorized)
			reply(w, `{"error":"nope","retry_token":"again-12345"}`)
		default:
			reply(w, "hello")
		}
	}))
	t.Cleanup(cs.Close)
	return cs
}

func (cs *chainServer) seen() (auth, path string) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.auth, cs.path
}

func TestCapture_LoginThenUseTheToken(t *testing.T) {
	srv := newChainServer(t)
	env := emptyEnvFile(t)
	dir := filepath.Join(t.TempDir(), "sessions")
	common := []string{"-env-file", env, "--session", "ci", "--session-dir", dir}

	// 1. log in and capture
	args := append(append([]string{}, common...),
		"--capture", "TOKEN=json:access_token", "--capture", "ETAG=header:ETag", "--capture", "ID=json:id",
		"--capture", "NAME=json:user.name", "--capture", "CODE=status", "--capture", `WHO=regex:"name":"(\w+)"`,
		srv.URL+"/login")
	code, stdout, stderr := runCLI(args...)
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout, `"access_token"`) {
		t.Errorf("stdout should still carry the body: %q", stdout)
	}
	for _, want := range []string{
		"captured TOKEN=tok-****",          // secret-looking name: masked
		`captured ETAG="v1"`,               // header value as is
		"captured ID=12345678901234567890", // exact number
		"captured NAME=ann",
		"captured CODE=200",
		"captured WHO=ann",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "tok-secret-123456") {
		t.Errorf("the token leaked on stderr:\n%s", stderr)
	}

	// Stored in the session file.
	vars, err := session.LoadVariables(dir, "ci")
	if err != nil || vars["TOKEN"] != "tok-secret-123456" || vars["ETAG"] != `"v1"` || vars["ID"] != "12345678901234567890" {
		t.Fatalf("stored variables = %v, %v", vars, err)
	}

	// 2. a later request uses {{TOKEN}}
	args = append(append([]string{}, common...), "-s", "-H", "Authorization: Bearer {{TOKEN}}", srv.URL+"/me/{{ID}}")
	if code, _, stderr := runCLI(args...); code != 0 {
		t.Fatalf("second request: exit %d\n%s", code, stderr)
	}
	if auth, path := srv.seen(); auth != "Bearer tok-secret-123456" || path != "/me/12345678901234567890" {
		t.Errorf("server saw auth %q path %q", auth, path)
	}

	// 3. -var beats the session variable
	args = append(append([]string{}, common...), "-s", "-var", "TOKEN=cli", "-H", "Authorization: Bearer {{TOKEN}}", srv.URL+"/me")
	if code, _, _ := runCLI(args...); code != 0 {
		t.Fatal("third request failed")
	}
	if auth, _ := srv.seen(); auth != "Bearer cli" {
		t.Errorf("-var should win over the session: %q", auth)
	}

	// 4. --session-new forgets the variables
	args = append(append([]string{}, common...), "-s", "--session-new", "-H", "Authorization: Bearer {{TOKEN}}", srv.URL+"/me")
	if code, _, _ := runCLI(args...); code != 0 {
		t.Fatal("fourth request failed")
	}
	if auth, _ := srv.seen(); auth != "Bearer {{TOKEN}}" {
		t.Errorf("a reset session must not provide variables: %q", auth)
	}
}

func TestCapture_WithoutSessionJustPrints(t *testing.T) {
	srv := newChainServer(t)
	code, _, stderr := runCLI("-env-file", emptyEnvFile(t), "--capture", "TOKEN=json:access_token", srv.URL+"/login")
	if code != 0 || !strings.Contains(stderr, "captured TOKEN=tok-****") || !strings.Contains(stderr, "not stored: use --session to keep TOKEN") {
		t.Errorf("exit %d, stderr:\n%s", code, stderr)
	}
}

func TestCapture_VerboseShowsSecretsAndSilentHidesLines(t *testing.T) {
	srv := newChainServer(t)
	env := emptyEnvFile(t)
	_, _, stderr := runCLI("-env-file", env, "-v", "--capture", "TOKEN=json:access_token", srv.URL+"/login")
	if !strings.Contains(stderr, "captured TOKEN=tok-secret-123456") {
		t.Errorf("-v should unmask:\n%s", stderr)
	}

	dir := filepath.Join(t.TempDir(), "sessions")
	code, _, stderr := runCLI("-s", "-env-file", env, "--session", "ci", "--session-dir", dir, "--capture", "TOKEN=json:access_token", srv.URL+"/login")
	if code != 0 || stderr != "" {
		t.Errorf("-s: exit %d, stderr %q; want no diagnostics", code, stderr)
	}
	if vars, _ := session.LoadVariables(dir, "ci"); vars["TOKEN"] != "tok-secret-123456" {
		t.Errorf("-s must still store the values: %v", vars)
	}
}

func TestCapture_FailedCaptureBreaksTheChain(t *testing.T) {
	srv := newChainServer(t)
	dir := filepath.Join(t.TempDir(), "sessions")
	code, stdout, stderr := runCLI("-env-file", emptyEnvFile(t), "--session", "ci", "--session-dir", dir,
		"--capture", "TOKEN=json:access_token", "--capture", "MISSING=json:nope", "--capture", "H=header:X-Nope", srv.URL+"/login")
	if code != 1 {
		t.Errorf("exit %d, want 1 when a capture finds nothing", code)
	}
	if !strings.Contains(stdout, "access_token") {
		t.Errorf("the response is still printed: %q", stdout)
	}
	for _, want := range []string{"captured TOKEN=", "capture MISSING failed: JSON path \"nope\" not found", `capture H failed: header "X-Nope" not present`, "Error: 2 of 3 captures failed"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	// The values that were found are stored anyway.
	if vars, _ := session.LoadVariables(dir, "ci"); vars["TOKEN"] == "" {
		t.Errorf("successful captures should be stored: %v", vars)
	}
}

func TestCapture_WorksOnErrorResponsesAndKeepsTheirExitCode(t *testing.T) {
	srv := newChainServer(t)
	dir := filepath.Join(t.TempDir(), "sessions")
	code, _, stderr := runCLI("-env-file", emptyEnvFile(t), "--fail", "--session", "ci", "--session-dir", dir,
		"--capture", "RETRY_TOKEN=json:retry_token", "--capture", "WHY=header:X-Reason", srv.URL+"/denied")
	if code != 22 {
		t.Errorf("exit %d, want 22: the --fail verdict is kept", code)
	}
	if !strings.Contains(stderr, "captured WHY=expired") {
		t.Errorf("captures run for HTTP errors too:\n%s", stderr)
	}
	if vars, _ := session.LoadVariables(dir, "ci"); vars["RETRY_TOKEN"] != "again-12345" || vars["WHY"] != "expired" {
		t.Errorf("stored variables = %v", vars)
	}
}

func TestCapture_NothingHappensOnConnectionFailure(t *testing.T) {
	srv := newChainServer(t)
	url := srv.URL
	srv.Close()
	dir := filepath.Join(t.TempDir(), "sessions")
	code, _, stderr := runCLI("-env-file", emptyEnvFile(t), "--session", "ci", "--session-dir", dir, "--capture", "A=status", url)
	if code != 3 || strings.Contains(stderr, "captured") {
		t.Errorf("exit %d, stderr %q; want 3 without capture lines", code, stderr)
	}
	if vars, _ := session.LoadVariables(dir, "ci"); len(vars) != 0 {
		t.Errorf("no variables expected: %v", vars)
	}
}

func TestCapture_UsageErrors(t *testing.T) {
	for _, spec := range []string{"TOKEN", "TOKEN=bogus:x", "1BAD=status"} {
		code, _, stderr := runCLI("-env-file", emptyEnvFile(t), "--capture", spec, "http://x.test")
		if code != 2 || !strings.Contains(stderr, "invalid capture") {
			t.Errorf("--capture %q: exit %d, stderr %q", spec, code, stderr)
		}
	}
}
