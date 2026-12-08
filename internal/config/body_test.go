package config

import (
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ilo-pana/internal/session"
)

// parseBody parses args (with an empty --env-file) and optional stdin.
func parseBody(t *testing.T, stdin string, args ...string) (*Config, string, error) {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(envFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cfg, err := ParseWithStdin(append([]string{"-env-file", envFile, "https://x.test"}, args...), &stderr, strings.NewReader(stdin))
	return cfg, stderr.String(), err
}

func mustParseBody(t *testing.T, stdin string, args ...string) *Config {
	t.Helper()
	cfg, stderr, err := parseBody(t, stdin, args...)
	if err != nil {
		t.Fatalf("parse %v: %v\n%s", args, err, stderr)
	}
	return cfg
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBody_DataFromFileStripsNewlines(t *testing.T) {
	path := writeTemp(t, "body.txt", "line1\r\nline2\nline3\n")
	cfg := mustParseBody(t, "", "-d", "@"+path)
	if cfg.Data != "line1line2line3" || cfg.Method != "POST" {
		t.Errorf("Data = %q, Method = %q; curl strips CR/LF from -d @file", cfg.Data, cfg.Method)
	}
}

func TestBody_DataFromStdin(t *testing.T) {
	cfg := mustParseBody(t, "{\"a\":1}\n", "-d", "@-")
	if cfg.Data != `{"a":1}` || cfg.Headers["Content-Type"] != "application/json" {
		t.Errorf("Data = %q, headers = %v", cfg.Data, cfg.Headers)
	}
}

func TestBody_DataBinaryIsVerbatim(t *testing.T) {
	path := writeTemp(t, "bin", "a\r\nb\n")
	cfg := mustParseBody(t, "x\ny\n", "--data-binary", "@"+path)
	if cfg.Data != "a\r\nb\n" {
		t.Errorf("Data = %q, want the file verbatim", cfg.Data)
	}
	cfg = mustParseBody(t, "x\ny\n", "--data-binary", "@-")
	if cfg.Data != "x\ny\n" {
		t.Errorf("stdin Data = %q, want verbatim", cfg.Data)
	}
	cfg = mustParseBody(t, "", "--data-binary", "plain\nvalue")
	if cfg.Data != "plain\nvalue" {
		t.Errorf("literal Data = %q", cfg.Data)
	}
}

func TestBody_DataRawHasNoAtHandling(t *testing.T) {
	cfg := mustParseBody(t, "", "--data-raw", "@not-a-file")
	if cfg.Data != "@not-a-file" || cfg.Method != "POST" {
		t.Errorf("Data = %q, Method = %q", cfg.Data, cfg.Method)
	}
}

func TestBody_MultipleDataJoinedWithAmpersandInOrder(t *testing.T) {
	path := writeTemp(t, "f", "from=file\n")
	cfg := mustParseBody(t, "", "-d", "a=1", "--data-raw", "b=@2", "-d", "@"+path, "--data-binary", "d=4")
	if cfg.Data != "a=1&b=@2&from=file&d=4" {
		t.Errorf("Data = %q", cfg.Data)
	}
	if cfg.Headers["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", cfg.Headers["Content-Type"])
	}
}

func TestBody_VariablesAreExpandedInTextBodies(t *testing.T) {
	path := writeTemp(t, "tpl.json", `{"user":"{{USER}}"}`)
	cfg := mustParseBody(t, "", "-var", "USER=ann", "-d", "@"+path)
	if cfg.Data != `{"user":"ann"}` {
		t.Errorf("Data = %q", cfg.Data)
	}
	cfg = mustParseBody(t, "", "-var", "USER=ann", "-F", "who={{USER}}")
	if cfg.FormFields[0].Value != "ann" {
		t.Errorf("form value = %q", cfg.FormFields[0].Value)
	}
}

func TestBody_JSONFlag(t *testing.T) {
	cfg := mustParseBody(t, "", "--json", `{"a":1}`)
	if cfg.Method != "POST" || cfg.Data != `{"a":1}` || cfg.Headers["Content-Type"] != "application/json" || cfg.Headers["Accept"] != "application/json" {
		t.Errorf("cfg = %+v", cfg)
	}

	path := writeTemp(t, "p.json", "{\n  \"a\": 1\n}\n")
	cfg = mustParseBody(t, "", "--json", "@"+path)
	if cfg.Data != "{\n  \"a\": 1\n}\n" {
		t.Errorf("--json @file Data = %q, want verbatim", cfg.Data)
	}
	cfg = mustParseBody(t, `{"s":1}`, "--json", "@-")
	if cfg.Data != `{"s":1}` {
		t.Errorf("--json @- Data = %q", cfg.Data)
	}

	// Explicit headers and method win.
	cfg = mustParseBody(t, "", "-X", "PUT", "-H", "accept: text/plain", "--json", "{}")
	if cfg.Method != "PUT" || cfg.Headers["accept"] != "text/plain" || hasHeaderCount(cfg.Headers, "Accept") != 1 {
		t.Errorf("explicit overrides lost: %+v", cfg)
	}
}

func hasHeaderCount(h map[string]string, name string) int {
	n := 0
	for k := range h {
		if strings.EqualFold(k, name) {
			n++
		}
	}
	return n
}

func TestBody_FormFields(t *testing.T) {
	png := writeTemp(t, "me.png", "\x89PNG-data")
	txt := writeTemp(t, "notes.txt", "hello")
	cfg := mustParseBody(t, "",
		"-F", "name=test",
		"-F", "avatar=@"+png+";type=image/x-custom;filename=face.png",
		"-F", "notes=@"+txt,
		"-F", "eq=a=b",
	)
	if cfg.BodyFormat != BodyFormatMultipart || cfg.Method != "POST" || cfg.Data != "" {
		t.Fatalf("format/method/data = %q %q %q", cfg.BodyFormat, cfg.Method, cfg.Data)
	}
	if len(cfg.FormFields) != 4 {
		t.Fatalf("fields = %+v", cfg.FormFields)
	}
	if f := cfg.FormFields[0]; f.Key != "name" || f.Value != "test" || f.IsFile {
		t.Errorf("text field = %+v", f)
	}
	if f := cfg.FormFields[1]; !f.IsFile || f.FileName != "face.png" || f.ContentType != "image/x-custom" || string(f.FileContent) != "\x89PNG-data" {
		t.Errorf("file field = %+v", f)
	}
	if f := cfg.FormFields[2]; f.FileName != "notes.txt" || f.ContentType != "text/plain; charset=utf-8" || string(f.FileContent) != "hello" {
		t.Errorf("default file name / guessed type = %+v", f)
	}
	if f := cfg.FormFields[3]; f.Key != "eq" || f.Value != "a=b" {
		t.Errorf("value with '=' = %+v", f)
	}
}

func TestBody_URLEncodeFields(t *testing.T) {
	path := writeTemp(t, "v", "a b&c")
	cfg := mustParseBody(t, "", "--data-urlencode", "q=a b&c", "--data-urlencode", "file@"+path)
	if cfg.BodyFormat != BodyFormatURLEncoded || cfg.Method != "POST" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.FormFields[0].Key != "q" || cfg.FormFields[0].Value != "a b&c" || cfg.FormFields[1].Key != "file" || cfg.FormFields[1].Value != "a b&c" {
		t.Errorf("fields = %+v", cfg.FormFields)
	}
}

func TestBody_ConflictsAreUsageErrors(t *testing.T) {
	path := writeTemp(t, "f", "x")
	cases := [][]string{
		{"-d", "a=1", "--json", "{}"},
		{"-d", "a=1", "-F", "k=v"},
		{"-d", "a=1", "--data-urlencode", "k=v"},
		{"--json", "{}", "-F", "k=v"},
		{"-F", "k=v", "--data-urlencode", "k=v"},
		{"--json", "{}", "--json", "{}"},
		{"-d", "@-", "--data-binary", "@-"},
		{"-F", "novalue"},
		{"-F", "k=@" + path + ";bogus=1"},
		{"-F", "k=@"},
		{"--data-urlencode", "bare"},
		{"-u", "a:b", "--oauth2-bearer", "t"},
	}
	for _, args := range cases {
		cfg, stderr, err := parseBody(t, "stdin", args...)
		if !errors.Is(err, ErrUsage) {
			t.Errorf("%v: cfg = %+v, err = %v; want ErrUsage", args, cfg, err)
			continue
		}
		if !strings.Contains(stderr, "Error:") || !strings.Contains(stderr, "Usage:") {
			t.Errorf("%v: stderr should explain and show usage:\n%s", args, stderr)
		}
	}
}

func TestBody_MissingFilesAreRuntimeErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	for _, args := range [][]string{{"-d", "@" + missing}, {"-F", "k=@" + missing}, {"--json", "@" + missing}, {"--data-urlencode", "k@" + missing}} {
		_, _, err := parseBody(t, "", args...)
		if err == nil || errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "nope") {
			t.Errorf("%v: err = %v, want a (non-usage) error naming the file", args, err)
		}
	}
}

func TestBody_BinaryDataSkipsVariableExpansion(t *testing.T) {
	path := writeTemp(t, "b", "\xff\xfe{{X}}")
	cfg := mustParseBody(t, "", "-var", "X=1", "--data-binary", "@"+path)
	if cfg.Data != "\xff\xfe{{X}}" {
		t.Errorf("binary Data = %q, must stay untouched", cfg.Data)
	}
}

func TestAuth_Basic(t *testing.T) {
	cfg := mustParseBody(t, "", "-u", "alice:s3:cret")
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:s3:cret"))
	if cfg.Headers["Authorization"] != want {
		t.Errorf("Authorization = %q, want %q", cfg.Headers["Authorization"], want)
	}
	cfg = mustParseBody(t, "", "-u", "bob")
	if cfg.Headers["Authorization"] != "Basic "+base64.StdEncoding.EncodeToString([]byte("bob:")) {
		t.Errorf("empty password Authorization = %q", cfg.Headers["Authorization"])
	}
	cfg = mustParseBody(t, "", "-var", "U=carl", "-var", "P=pw", "-u", "{{U}}:{{P}}")
	if cfg.Headers["Authorization"] != "Basic "+base64.StdEncoding.EncodeToString([]byte("carl:pw")) {
		t.Errorf("variables in -u not expanded: %q", cfg.Headers["Authorization"])
	}
}

func TestAuth_Bearer(t *testing.T) {
	cfg := mustParseBody(t, "", "--oauth2-bearer", "tok123")
	if cfg.Headers["Authorization"] != "Bearer tok123" {
		t.Errorf("Authorization = %q", cfg.Headers["Authorization"])
	}
	// An explicit header wins.
	cfg = mustParseBody(t, "", "-H", "authorization: Custom x", "--oauth2-bearer", "tok123", "-X", "GET")
	if cfg.Headers["authorization"] != "Custom x" || hasHeaderCount(cfg.Headers, "Authorization") != 1 {
		t.Errorf("headers = %v", cfg.Headers)
	}
}

func TestBody_NoBodyFlagsKeepGET(t *testing.T) {
	cfg := mustParseBody(t, "")
	if cfg.Method != "GET" || cfg.Data != "" || cfg.BodyFormat != "" || len(cfg.FormFields) != 0 {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestCapture_FlagParsing(t *testing.T) {
	cfg := mustParseBody(t, "", "--capture", "TOKEN=json:access_token", "--capture", "ETAG=header:ETag", "--capture", `ID=regex:id=(\d+)`, "--capture", "CODE=status", "--session-dir", "/tmp/x")
	if len(cfg.Captures) != 4 || cfg.Captures[0].Variable != "TOKEN" || cfg.Captures[2].Expression != `id=(\d+)` || cfg.SessionDir != "/tmp/x" {
		t.Errorf("Captures = %+v, SessionDir = %q", cfg.Captures, cfg.SessionDir)
	}
	for _, bad := range []string{"TOKEN", "TOKEN=nope:x", "1X=json:a", "H=header:", "=json:a"} {
		_, stderr, err := parseBody(t, "", "--capture", bad)
		if !errors.Is(err, ErrUsage) || !strings.Contains(stderr, "invalid capture") {
			t.Errorf("--capture %q: err = %v, stderr %q; want a usage error", bad, err, stderr)
		}
	}
}

func TestVariables_PrecedenceCLIThenSessionThenEnvFileThenSystem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := session.SetVariables(dir, "chain", map[string]string{"A": "session", "B": "session", "C": "session"}); err != nil {
		t.Fatal(err)
	}
	envFile := writeTemp(t, "vars.env", "B=envfile\nC=envfile\nD=envfile\nE=envfile\n")
	t.Setenv("E", "system")
	t.Setenv("F", "system")

	var stderr strings.Builder
	cfg, err := ParseWith([]string{
		"-env-file", envFile, "--session", "chain", "--session-dir", dir,
		"-var", "A=cli",
		"https://x.test/{{A}}/{{B}}/{{C}}/{{D}}/{{E}}/{{F}}",
	}, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	// A: -var; B, C: session over env file; D: env file; E: env file over system; F: system only.
	if want := "https://x.test/cli/session/session/envfile/envfile/system"; cfg.URL != want {
		t.Errorf("URL = %q, want %q", cfg.URL, want)
	}
}

func TestVariables_SessionVariablesAreSkippedForAResetOrUnknownSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	if err := session.SetVariables(dir, "chain", map[string]string{"TOKEN": "old"}); err != nil {
		t.Fatal(err)
	}
	envFile := writeTemp(t, "empty.env", "")
	parse := func(args ...string) string {
		cfg, err := ParseWith(append([]string{"-env-file", envFile, "--session-dir", dir, "https://x.test/{{TOKEN}}"}, args...), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return cfg.URL
	}
	if got := parse("--session", "chain"); got != "https://x.test/old" {
		t.Errorf("existing session: %q", got)
	}
	if got := parse("--session", "chain", "--session-new"); got != "https://x.test/{{TOKEN}}" {
		t.Errorf("--session-new must not use the old variables: %q", got)
	}
	if got := parse("--session", "other"); got != "https://x.test/{{TOKEN}}" {
		t.Errorf("missing session: %q", got)
	}
	if got := parse(); got != "https://x.test/{{TOKEN}}" {
		t.Errorf("no session: %q", got)
	}
}
