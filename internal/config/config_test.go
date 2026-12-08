package config

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHeaderList(t *testing.T) {
	tests := []struct {
		name        string
		initial     []string
		setValue    string
		wantError   bool
		wantLen     int
		wantString  string
		errorString string
	}{
		{
			name:       "add_single_header",
			initial:    []string{},
			setValue:   "Content-Type: application/json",
			wantError:  false,
			wantLen:    1,
			wantString: "Content-Type: application/json",
		},
		{
			name:       "add_to_existing",
			initial:    []string{"Authorization: Bearer token"},
			setValue:   "Accept: application/json",
			wantError:  false,
			wantLen:    2,
			wantString: "Authorization: Bearer token, Accept: application/json",
		},
		{
			name:        "empty_header_error",
			initial:     []string{},
			setValue:    "",
			wantError:   true,
			wantLen:     0,
			wantString:  "",
			errorString: "header value cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := headerList(tt.initial)
			err := h.Set(tt.setValue)

			if tt.wantError {
				if err == nil {
					t.Errorf("Set() error = nil, want error containing %q", tt.errorString)
				} else if !strings.Contains(err.Error(), tt.errorString) {
					t.Errorf("Set() error = %v, want error containing %q", err, tt.errorString)
				}
			} else {
				if err != nil {
					t.Errorf("Set() error = %v, want nil", err)
				}
			}

			if len(h) != tt.wantLen {
				t.Errorf("len(headerList) = %d, want %d", len(h), tt.wantLen)
			}

			if got := h.String(); got != tt.wantString {
				t.Errorf("String() = %q, want %q", got, tt.wantString)
			}
		})
	}
}

func TestParseHeaders(t *testing.T) {
	tests := []struct {
		name        string
		headers     []string
		want        map[string]string
		wantError   bool
		errorString string
	}{
		{
			name:    "single_header",
			headers: []string{"Content-Type: application/json"},
			want: map[string]string{
				"Content-Type": "application/json",
			},
			wantError: false,
		},
		{
			name: "multiple_headers",
			headers: []string{
				"Content-Type: application/json",
				"Authorization: Bearer token123",
				"X-Custom-Header: custom-value",
			},
			want: map[string]string{
				"Content-Type":    "application/json",
				"Authorization":   "Bearer token123",
				"X-Custom-Header": "custom-value",
			},
			wantError: false,
		},
		{
			name: "header_with_colon_in_value",
			headers: []string{
				"Time: 12:30:45",
				"URL: https://example.com",
			},
			want: map[string]string{
				"Time": "12:30:45",
				"URL":  "https://example.com",
			},
			wantError: false,
		},
		{
			name:        "invalid_header_no_colon",
			headers:     []string{"InvalidHeader"},
			want:        nil,
			wantError:   true,
			errorString: "invalid header format",
		},
		{
			name:        "empty_header_key",
			headers:     []string{": value"},
			want:        nil,
			wantError:   true,
			errorString: "empty header key",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseHeaders(tt.headers, io.Discard)

			if tt.wantError {
				if err == nil {
					t.Errorf("parseHeaders() error = nil, want error containing %q", tt.errorString)
				} else if !strings.Contains(err.Error(), tt.errorString) {
					t.Errorf("parseHeaders() error = %v, want error containing %q", err, tt.errorString)
				}
				return
			}

			if err != nil {
				t.Errorf("parseHeaders() error = %v, want nil", err)
				return
			}

			if len(got) != len(tt.want) {
				t.Errorf("parseHeaders() returned %d headers, want %d", len(got), len(tt.want))
				return
			}

			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("parseHeaders()[%q] = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

func TestParseWith(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantError bool
	}{
		{
			name:      "valid_simple_request",
			args:      []string{"https://api.example.com"},
			wantError: false,
		},
		{
			name:      "missing_url",
			args:      []string{},
			wantError: true,
		},
		{
			name:      "with_method_and_headers",
			args:      []string{"-X", "POST", "-H", "Content-Type: application/json", "https://api.example.com"},
			wantError: false,
		},
		{
			name:      "unknown_flag",
			args:      []string{"-bogus", "https://api.example.com"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseWith(tt.args, io.Discard)

			if tt.wantError {
				if err == nil {
					t.Errorf("ParseWith() error = nil, want error")
				}
			} else {
				if err != nil {
					t.Errorf("ParseWith() error = %v, want nil", err)
				}
			}
		})
	}
}

func TestParseWithReentrant(t *testing.T) {
	cfg, err := ParseWith([]string{"-X", "POST", "-H", "A: 1", "https://example.com/first"}, io.Discard)
	if err != nil {
		t.Fatalf("first ParseWith() error = %v", err)
	}
	if cfg.Method != "POST" || len(cfg.Headers) != 1 {
		t.Errorf("first parse = %+v, want POST with 1 header", cfg)
	}

	cfg2, err := ParseWith([]string{"https://example.com/second"}, io.Discard)
	if err != nil {
		t.Fatalf("second ParseWith() error = %v", err)
	}
	if cfg2.Method != "GET" {
		t.Errorf("second parse method = %q, want GET (state from first call leaked)", cfg2.Method)
	}
	if len(cfg2.Headers) != 0 {
		t.Errorf("second parse headers = %v, want empty (state from first call leaked)", cfg2.Headers)
	}
}

func TestParseWith_WarnsAboutUndefinedVariablesEverywhere(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(envFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cfg, err := ParseWith([]string{
		"-env-file", envFile,
		"-var", "KNOWN=ok",
		"-H", "X-Auth: {{HDR_UNDEFINED}}",
		"-d", `{"a":"{{BODY_UNDEFINED}}","b":"{{KNOWN}}","c":"{{URL_UNDEFINED}}"}`,
		"http://example.com/{{URL_UNDEFINED}}",
	}, &stderr)
	if err != nil {
		t.Fatalf("ParseWith() error = %v", err)
	}
	if !strings.Contains(cfg.Data, `"b":"ok"`) {
		t.Errorf("Data = %q, KNOWN should be expanded", cfg.Data)
	}
	for _, name := range []string{"HDR_UNDEFINED", "BODY_UNDEFINED", "URL_UNDEFINED"} {
		if got := strings.Count(stderr.String(), "undefined variable: "+name+"\n"); got != 1 {
			t.Errorf("warning for %s printed %d times, want 1; stderr:\n%s", name, got, stderr.String())
		}
	}
	if strings.Contains(stderr.String(), "KNOWN") {
		t.Errorf("defined variable reported as undefined:\n%s", stderr.String())
	}
}

// parseOK runs ParseWith with an empty --env-file so tests never read a
// ./.env and returns the config and stderr output.
func parseOK(t *testing.T, args ...string) (*Config, string) {
	t.Helper()
	envFile := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(envFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cfg, err := ParseWith(append([]string{"-env-file", envFile}, args...), &stderr)
	if err != nil {
		t.Fatalf("ParseWith(%v) error = %v\n%s", args, err, stderr.String())
	}
	return cfg, stderr.String()
}

func TestParseWith_FlagsMayFollowTheURL(t *testing.T) {
	cfg, _ := parseOK(t, "https://x.test/a", "-X", "PUT", "-H", "A: 1", "-d", `{"k":1}`, "-timeout", "5s", "-v")
	if cfg.URL != "https://x.test/a" || cfg.Method != "PUT" || cfg.Headers["A"] != "1" ||
		cfg.Data != `{"k":1}` || cfg.Timeout != 5*time.Second || !cfg.Verbose {
		t.Errorf("flags after the URL were not applied: %+v", cfg)
	}

	// Flags on both sides of the URL.
	cfg, _ = parseOK(t, "-H", "A: 1", "https://x.test/a", "-H", "B: 2")
	if cfg.Headers["A"] != "1" || cfg.Headers["B"] != "2" {
		t.Errorf("headers = %v, want both", cfg.Headers)
	}
}

func TestParseWith_DoubleDashEndsFlags(t *testing.T) {
	cfg, _ := parseOK(t, "-X", "POST", "--", "https://x.test/a")
	if cfg.URL != "https://x.test/a" || cfg.Method != "POST" {
		t.Errorf("cfg = %+v", cfg)
	}

	// "--" as the value of a flag is not a terminator.
	cfg, _ = parseOK(t, "-d", "--", "https://x.test/a", "-X", "PUT")
	if cfg.Data != "--" || cfg.Method != "PUT" || cfg.URL != "https://x.test/a" {
		t.Errorf("-d -- handled wrongly: %+v", cfg)
	}

	// Positionals after "--" are not parsed as flags (and are extra here).
	var stderr strings.Builder
	_, err := ParseWith([]string{"https://x.test/a", "--", "-X"}, &stderr)
	if !errors.Is(err, ErrUsage) {
		t.Errorf("error = %v, want ErrUsage for an extra positional after --", err)
	}
}

func TestParseWith_ExtraPositionalsAreAUsageError(t *testing.T) {
	var stderr strings.Builder
	_, err := ParseWith([]string{"https://x.test/a", "POST", "{}"}, &stderr)
	if !errors.Is(err, ErrUsage) {
		t.Fatalf("error = %v, want ErrUsage", err)
	}
	if out := stderr.String(); !strings.Contains(out, "unexpected extra arguments") || !strings.Contains(out, "POST {}") || !strings.Contains(out, "Usage:") {
		t.Errorf("stderr should explain the problem and show usage:\n%s", out)
	}
}

func TestParseWith_DataImpliesPostAndContentType(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantMethod string
		wantType   string
	}{
		{"no body", []string{"https://x.test"}, "GET", ""},
		{"json body", []string{"-d", `{"a":1}`, "https://x.test"}, "POST", "application/json"},
		{"json array", []string{"-d", `[1,2]`, "https://x.test"}, "POST", "application/json"},
		{"json scalar", []string{"-d", `"hi"`, "https://x.test"}, "POST", "application/json"},
		{"form body", []string{"-d", "a=1&b=2", "https://x.test"}, "POST", "application/x-www-form-urlencoded"},
		{"braces but invalid json", []string{"-d", "{not json}", "https://x.test"}, "POST", "application/x-www-form-urlencoded"},
		{"explicit method kept", []string{"-X", "put", "-d", "{}", "https://x.test"}, "PUT", "application/json"},
		{"explicit GET kept", []string{"-X", "GET", "-d", "a=1", "https://x.test"}, "GET", "application/x-www-form-urlencoded"},
		{"explicit content type kept", []string{"-H", "content-type: text/plain", "-d", "{}", "https://x.test"}, "POST", "text/plain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, _ := parseOK(t, tt.args...)
			if cfg.Method != tt.wantMethod {
				t.Errorf("Method = %q, want %q", cfg.Method, tt.wantMethod)
			}
			got := ""
			for k, v := range cfg.Headers {
				if strings.EqualFold(k, "Content-Type") {
					if got != "" {
						t.Errorf("Content-Type present twice: %v", cfg.Headers)
					}
					got = v
				}
			}
			if got != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantType)
			}
		})
	}
}

func TestParseWith_ExplicitMissingEnvFileIsAnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.env")
	_, err := ParseWith([]string{"-env-file", missing, "https://x.test"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "missing.env") {
		t.Fatalf("error = %v, want a failure naming the missing env file", err)
	}
}

func TestParseWith_ImplicitDotEnvStaysOptional(t *testing.T) {
	t.Chdir(t.TempDir())
	var stderr strings.Builder
	if _, err := ParseWith([]string{"https://x.test"}, &stderr); err != nil {
		t.Fatalf("ParseWith() without ./.env error = %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("unexpected diagnostics: %s", stderr.String())
	}
}

func TestParseWith_HelpAndVersion(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"-help"}, {"-X", "POST", "-h"}, {"https://x.test", "-h"}} {
		var stderr strings.Builder
		_, err := ParseWith(args, &stderr)
		if !errors.Is(err, ErrHelp) {
			t.Errorf("ParseWith(%v) error = %v, want ErrHelp", args, err)
		}
		if stderr.Len() != 0 {
			t.Errorf("ParseWith(%v) printed %q; help output is the caller's job", args, stderr.String())
		}
	}

	cfg, err := ParseWith([]string{"--version"}, io.Discard)
	if err != nil || !cfg.ShowVersion {
		t.Errorf("ParseWith(--version) = %+v, %v; want ShowVersion without needing a URL", cfg, err)
	}
}

func TestUsage_ListsEveryFlagAndMethod(t *testing.T) {
	var out strings.Builder
	Usage(&out)
	for _, want := range []string{"-X", "-d", "-H", "-var", "-timeout", "-v", "-env-file", "-session", "-session-new", "-session-save-headers", "-fail", "-version",
		"TRACE", "CONNECT", "session <list|show|clear>", "application/json"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("usage missing %q:\n%s", want, out.String())
		}
	}
}

func TestParseWith_RejectsNegativeTimeout(t *testing.T) {
	var stderr strings.Builder
	_, err := ParseWith([]string{"-timeout", "-5s", "https://x.test"}, &stderr)
	if !errors.Is(err, ErrUsage) || !strings.Contains(stderr.String(), "must not be negative") {
		t.Errorf("error = %v, stderr = %q; want ErrUsage about a negative timeout", err, stderr.String())
	}
	if _, err := ParseWith([]string{"-timeout", "0", "https://x.test"}, io.Discard); err != nil {
		t.Errorf("-timeout 0 error = %v, want allowed", err)
	}
}

func TestParseHeaders_CaseInsensitiveDuplicatesLastWins(t *testing.T) {
	var warn strings.Builder
	got, err := parseHeaders([]string{"content-type: a", "X-Other: 1", "Content-Type: b"}, &warn)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["Content-Type"] != "b" || got["X-Other"] != "1" {
		t.Errorf("headers = %v, want Content-Type=b (last wins) and X-Other", got)
	}
	if !strings.Contains(warn.String(), "Duplicate header") {
		t.Errorf("no duplicate warning: %q", warn.String())
	}
}

func TestParseWith_OutputFlags(t *testing.T) {
	cfg, _ := parseOK(t, "-s", "-i", "-o", "out.json", "--raw", "--timing", "https://x.test")
	if !cfg.Silent || !cfg.Include || cfg.OutputFile != "out.json" || !cfg.Raw || !cfg.Timing {
		t.Errorf("cfg = %+v", cfg)
	}
	cfg, _ = parseOK(t, "--silent", "--include", "--output", "o", "https://x.test")
	if !cfg.Silent || !cfg.Include || cfg.OutputFile != "o" {
		t.Errorf("long forms: cfg = %+v", cfg)
	}
	cfg, _ = parseOK(t, "https://x.test")
	if cfg.Silent || cfg.Include || cfg.OutputFile != "" || cfg.Raw || cfg.Timing {
		t.Errorf("defaults: cfg = %+v", cfg)
	}
}

func TestParseWith_SilentSuppressesWarnings(t *testing.T) {
	_, stderr := parseOK(t, "-s", "-H", "A: 1", "-H", "a: 2", "https://x.test/{{NOPE}}")
	if stderr != "" {
		t.Errorf("-s stderr = %q, want nothing", stderr)
	}
	_, stderr = parseOK(t, "-H", "A: 1", "-H", "a: 2", "https://x.test/{{NOPE}}")
	if !strings.Contains(stderr, "Duplicate header") || !strings.Contains(stderr, "undefined variable: NOPE") {
		t.Errorf("without -s the warnings must appear: %q", stderr)
	}
}

func TestParseWith_TransportOptions(t *testing.T) {
	cfg, _ := parseOK(t, "-k", "--cacert", "ca.pem", "--cert", "c.pem", "--key", "c.key", "--proxy", "http://proxy.test:3128",
		"--max-redirs", "3", "--connect-timeout", "2s", "--http1.1", "https://x.test")
	want := TransportOptions{
		Insecure: true, CACertFile: "ca.pem", ClientCertFile: "c.pem", ClientKeyFile: "c.key",
		ProxyURL: "http://proxy.test:3128", MaxRedirects: 3, ConnectTimeout: 2 * time.Second, HTTP1Only: true,
	}
	if cfg.Transport != want {
		t.Errorf("Transport = %+v, want %+v", cfg.Transport, want)
	}

	// Defaults: the zero value.
	cfg, _ = parseOK(t, "https://x.test")
	if cfg.Transport != (TransportOptions{}) {
		t.Errorf("default Transport = %+v, want the zero value", cfg.Transport)
	}

	// --insecure long form, a bare number of seconds, redirect aliases.
	cfg, _ = parseOK(t, "--insecure", "--connect-timeout", "1.5", "--no-follow", "https://x.test")
	if !cfg.Transport.Insecure || cfg.Transport.ConnectTimeout != 1500*time.Millisecond || !cfg.Transport.NoFollow {
		t.Errorf("Transport = %+v", cfg.Transport)
	}
	cfg, _ = parseOK(t, "--max-redirs", "0", "https://x.test")
	if !cfg.Transport.NoFollow {
		t.Errorf("--max-redirs 0 should not follow redirects: %+v", cfg.Transport)
	}
	cfg, _ = parseOK(t, "--max-redirs", "10", "https://x.test")
	if cfg.Transport.NoFollow || cfg.Transport.MaxRedirects != 0 {
		t.Errorf("--max-redirs 10 is the default: %+v", cfg.Transport)
	}
}

func TestParseWith_InvalidTransportOptionsAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--max-redirs", "-1"},
		{"--key", "k.pem"},
		{"--proxy", "ftp://proxy.test"},
		{"--proxy", "not a url"},
		{"--connect-timeout", "-2s"},
		{"--connect-timeout", "soon"},
	} {
		var stderr strings.Builder
		_, err := ParseWith(append(args, "https://x.test"), &stderr)
		if !errors.Is(err, ErrUsage) {
			t.Errorf("%v: err = %v, want ErrUsage", args, err)
		}
	}
}
