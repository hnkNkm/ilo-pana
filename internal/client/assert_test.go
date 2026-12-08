package client

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/config"
)

func rules(t *testing.T, specs ...string) []assertion.Rule {
	t.Helper()
	var out []assertion.Rule
	for _, s := range specs {
		r, err := assertion.ParseSpec(s)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func TestAssertions_PassingChecksExitZero(t *testing.T) {
	srv := jsonServer(t)
	_, stderr, err := execute(t, &config.Config{URL: srv.URL, Silent: true, Assertions: rules(t,
		"status_equals:200", "header_exists:content-type", "json_path_equals:b=1", "json_path_length:a=2", "response_time_below:5000",
		"header_equals:X-Api-Key=server-secret-key", // assertions see the real header value, not the masked one
	)})
	if err != nil {
		t.Fatalf("Execute() error = %v\n%s", err, stderr)
	}
	if got := strings.Count(stderr, "[PASS]"); got != 6 || strings.Contains(stderr, "[FAIL]") {
		t.Errorf("stderr should have 6 PASS lines, even with -s:\n%s", stderr)
	}
	if !strings.Contains(stderr, "[PASS] json_path_equals:b=1: JSON path") {
		t.Errorf("lines should name the rule and give the message:\n%s", stderr)
	}
}

func TestAssertions_FailureExitsFive(t *testing.T) {
	srv := jsonServer(t)
	stdout, stderr, err := execute(t, &config.Config{URL: srv.URL, Assertions: rules(t, "status_equals:200", "json_path_equals:b=2", "header_exists:X-Missing")})
	if ExitCode(err) != ExitAssertion || err == nil || !strings.Contains(err.Error(), "2 of 3 assertions failed") {
		t.Fatalf("error = %v, exit %d; want exit 5 and a count", err, ExitCode(err))
	}
	if !strings.Contains(stderr, "[PASS] status_equals:200") || !strings.Contains(stderr, "[FAIL] json_path_equals:b=2") || !strings.Contains(stderr, "[FAIL] header_exists:X-Missing") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if stdout != jsonBody {
		t.Errorf("the body is still written to stdout, got %q", stdout)
	}
}

func TestAssertions_TakePrecedenceOverFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }))
	defer srv.Close()

	_, _, err := execute(t, &config.Config{URL: srv.URL, FailStatus: true, Assertions: rules(t, "status_equals:200")})
	if ExitCode(err) != ExitAssertion {
		t.Errorf("exit %d, want 5 when both --fail and an assertion fail", ExitCode(err))
	}
	// Passing assertions do not hide --fail.
	_, _, err = execute(t, &config.Config{URL: srv.URL, FailStatus: true, Assertions: rules(t, "status_equals:500")})
	if ExitCode(err) != ExitHTTPStatus {
		t.Errorf("exit %d, want 22", ExitCode(err))
	}
}

func TestAssertions_NotEvaluatedWhenTheRequestFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()
	_, stderr, err := execute(t, &config.Config{URL: url, Assertions: rules(t, "status_equals:200")})
	if ExitCode(err) != ExitConnection || strings.Contains(stderr, "[FAIL]") {
		t.Errorf("exit %d, stderr %q; a connection failure stays exit 3 without assertion lines", ExitCode(err), stderr)
	}
}

func TestAssertions_SeeTheRawBody(t *testing.T) {
	srv := jsonServer(t)
	// The raw (compact) body, not a pretty-printed one.
	_, _, err := execute(t, &config.Config{URL: srv.URL, Assertions: rules(t, `body_contains:{"b":1,"a":[1,2]}`)})
	if err != nil {
		t.Errorf("body_contains on the raw body failed: %v", err)
	}
}
