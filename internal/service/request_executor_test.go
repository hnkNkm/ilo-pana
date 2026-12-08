package service

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ilo-pana/internal/config"
)

func newTestExecutor(t *testing.T) (*RequestExecutor, *EnvironmentService) {
	t.Helper()
	envs := newEnvironmentService(t, fixedClock(clockT1))
	return NewRequestExecutor(envs), envs
}

func TestRequestExecutor_BasicExecution(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"ok": "yes"})
	}))
	defer server.Close()

	ex, _ := newTestExecutor(t)
	result, err := ex.Execute(RequestParams{Method: "get", URL: server.URL, TimeoutMs: 5000})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("StatusCode = %d, want 200", result.StatusCode)
	}
	if !strings.Contains(result.Body, `"ok": "yes"`) {
		t.Errorf("Body = %q, want ok:yes", result.Body)
	}
}

func TestRequestExecutor_EnvironmentMergeAndOverride(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"path":    r.URL.Path,
			"headers": r.Header,
		})
	}))
	defer server.Close()

	ex, envs := newTestExecutor(t)
	if err := envs.Save("dev", map[string]string{
		"BASE": server.URL,
		"ID":   "7",
		"MODE": "env",
	}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	result, err := ex.Execute(RequestParams{
		Method:      "GET",
		URL:         "{{BASE}}/env/{{ID}}",
		Headers:     map[string]string{"X-Mode": "{{MODE}}"},
		TimeoutMs:   5000,
		Environment: "dev",
		Variables:   map[string]string{"MODE": "request"},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var resp struct {
		Path    string              `json:"path"`
		Headers map[string][]string `json:"headers"`
	}
	if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if resp.Path != "/env/7" {
		t.Errorf("path = %q, want /env/7", resp.Path)
	}
	if got := resp.Headers["X-Mode"][0]; got != "request" {
		t.Errorf("X-Mode = %q, want request (request variable should win)", got)
	}
}

func TestRequestExecutor_MissingEnvironment(t *testing.T) {
	ex, _ := newTestExecutor(t)
	_, err := ex.Execute(RequestParams{
		Method:      "GET",
		URL:         "http://example.com",
		TimeoutMs:   5000,
		Environment: "does-not-exist",
	})
	if err == nil {
		t.Fatal("Execute() error = nil, want error for missing environment")
	}
	if !strings.Contains(err.Error(), `failed to load environment "does-not-exist"`) {
		t.Errorf("error = %v, want wrapped load failure", err)
	}
}

func TestRequestExecutor_EnvironmentLoadFailure(t *testing.T) {
	boom := errors.New("disk on fire")
	envs := NewEnvironmentService(&failingEnvironmentStorage{err: boom}, fixedClock(clockT1))
	ex := NewRequestExecutor(envs)

	_, err := ex.Execute(RequestParams{
		Method:      "GET",
		URL:         "http://example.com",
		TimeoutMs:   5000,
		Environment: "dev",
	})
	if !errors.Is(err, boom) {
		t.Errorf("Execute() error = %v, want %v", err, boom)
	}
}

func TestRequestExecutor_InvalidURL(t *testing.T) {
	ex, _ := newTestExecutor(t)
	_, err := ex.Execute(RequestParams{Method: "GET", URL: "not-a-url", TimeoutMs: 5000})
	if err == nil || !strings.Contains(err.Error(), "invalid URL") {
		t.Errorf("Execute() error = %v, want invalid URL", err)
	}
}

func TestRequestExecutor_SessionNewResetsStoredCookies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		}
		w.Write([]byte("cookie=" + r.Header.Get("Cookie")))
	}))
	defer server.Close()

	ex, _ := newTestExecutor(t)
	ex.SessionDir = filepath.Join(t.TempDir(), "sessions")
	run := func(path string, reset bool) string {
		t.Helper()
		res, err := ex.Execute(RequestParams{Method: "GET", URL: server.URL + path, TimeoutMs: 5000, SessionName: "gui", SessionNew: reset})
		if err != nil {
			t.Fatalf("Execute(%s) error = %v", path, err)
		}
		return res.Body
	}

	run("/login", false)
	if got := run("/other", false); got != "cookie=sid=abc" {
		t.Fatalf("stored cookie not sent: %q", got)
	}
	if got := run("/other", true); got != "cookie=" {
		t.Errorf("SessionNew should reset the session, request sent %q", got)
	}
	if got := run("/other", false); got != "cookie=" {
		t.Errorf("old cookie came back after reset: %q", got)
	}
}

// A collection or imported spec must not be able to read process
// environment variables through {{NAME}}.
func TestRequestExecutor_DoesNotExpandProcessEnvironment(t *testing.T) {
	t.Setenv("ILO_TEST_SECRET", "s3cret-value")
	var gotHeader, gotPath, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Leak")
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer server.Close()

	for name, vars := range map[string]map[string]string{
		"with other variables": {"OTHER": "1"},
		"no variables":         nil,
	} {
		t.Run(name, func(t *testing.T) {
			ex, _ := newTestExecutor(t)
			result, err := ex.Execute(RequestParams{
				Method:    "POST",
				URL:       server.URL + "/{{ILO_TEST_SECRET}}",
				Headers:   map[string]string{"X-Leak": "{{ILO_TEST_SECRET}}"},
				Body:      "{{ILO_TEST_SECRET}} {{MISSING}}",
				TimeoutMs: 5000,
				Variables: vars,
			})
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if gotHeader != "{{ILO_TEST_SECRET}}" || !strings.HasSuffix(gotPath, "/{{ILO_TEST_SECRET}}") || gotBody != "{{ILO_TEST_SECRET}} {{MISSING}}" {
				t.Errorf("environment leaked or expansion skipped: header=%q path=%q body=%q", gotHeader, gotPath, gotBody)
			}
			if result.Warning != "undefined variables: ILO_TEST_SECRET, MISSING" {
				t.Errorf("Warning = %q, want undefined variables listed", result.Warning)
			}
		})
	}
}

func TestRequestExecutor_UndefinedVariablesAppearInRequestErrors(t *testing.T) {
	ex, _ := newTestExecutor(t)
	_, err := ex.Execute(RequestParams{Method: "GET", URL: "{{BASE}}/x", TimeoutMs: 5000})
	if err == nil || !strings.Contains(err.Error(), "invalid URL") || !strings.Contains(err.Error(), "undefined variables: BASE") {
		t.Errorf("Execute() error = %v, want invalid URL mentioning the undefined variable", err)
	}
}

func TestRequestExecutor_DoesNotMutateCallerFormFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		w.Write([]byte(r.PostForm.Get("k")))
	}))
	defer server.Close()

	fields := []config.FormField{{Key: "k", Value: "{{V}}", FileName: "{{V}}.txt"}}
	ex, _ := newTestExecutor(t)
	result, err := ex.Execute(RequestParams{
		Method: "POST", URL: server.URL, TimeoutMs: 5000,
		BodyFormat: config.BodyFormatURLEncoded,
		FormFields: fields,
		Variables:  map[string]string{"V": "expanded"},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.Body != "expanded" {
		t.Errorf("body = %q, want expanded form value", result.Body)
	}
	if fields[0].Value != "{{V}}" || fields[0].FileName != "{{V}}.txt" {
		t.Errorf("caller's FormFields were mutated: %+v", fields[0])
	}
}

// The localhost warning of ValidateURL is printed once per request.
func TestRequestExecutor_ValidatesURLOnce(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()

	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	ex, _ := newTestExecutor(t)
	_, execErr := ex.Execute(RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000})
	w.Close()
	os.Stderr = old
	out, _ := io.ReadAll(r)
	if execErr != nil {
		t.Fatalf("Execute() error = %v", execErr)
	}
	if got := strings.Count(string(out), "Connecting to local address"); got != 1 {
		t.Errorf("localhost warning printed %d times, want 1:\n%s", got, out)
	}
}

func TestRequestExecutor_GenerateCurl(t *testing.T) {
	ex, envs := newTestExecutor(t)
	if err := envs.Save("dev", map[string]string{"HOST": "dev.example.com", "TOKEN": "env-token"}); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	t.Run("resolves environment and request variables, request wins", func(t *testing.T) {
		got, err := ex.GenerateCurl(CurlParams{
			Method:      "POST",
			URL:         "https://{{HOST}}/v1/{{ID}}",
			Headers:     map[string]string{"Authorization": "Bearer {{TOKEN}}"},
			Body:        `{"id":"{{ID}}"}`,
			Environment: "dev",
			Variables:   map[string]string{"ID": "7", "TOKEN": "request-token"},
		})
		if err != nil {
			t.Fatalf("GenerateCurl() error = %v", err)
		}
		for _, want := range []string{"'https://dev.example.com/v1/7'", "Bearer request-token", `{"id":"7"}`} {
			if !strings.Contains(got, want) {
				t.Errorf("curl command lacks %q:\n%s", want, got)
			}
		}
	})

	t.Run("undefined variables stay literal and the process environment is never read", func(t *testing.T) {
		t.Setenv("ILO_PANA_TEST_SECRET", "s3cret")
		got, err := ex.GenerateCurl(CurlParams{
			Method: "GET",
			URL:    "https://example.com/{{MISSING}}?k={{ILO_PANA_TEST_SECRET}}",
		})
		if err != nil {
			t.Fatalf("GenerateCurl() error = %v", err)
		}
		if !strings.Contains(got, "{{MISSING}}") || !strings.Contains(got, "{{ILO_PANA_TEST_SECRET}}") {
			t.Errorf("undefined variables should stay literal:\n%s", got)
		}
		if strings.Contains(got, "s3cret") {
			t.Errorf("process environment leaked into the command:\n%s", got)
		}
	})

	t.Run("form fields are expanded and rendered as multipart", func(t *testing.T) {
		got, err := ex.GenerateCurl(CurlParams{
			Method:     "POST",
			URL:        "https://example.com/up",
			BodyFormat: config.BodyFormatMultipart,
			FormFields: []config.FormField{{Key: "name", Value: "{{WHO}}"}},
			Variables:  map[string]string{"WHO": "alice"},
		})
		if err != nil {
			t.Fatalf("GenerateCurl() error = %v", err)
		}
		if !strings.Contains(got, "-F 'name=alice'") {
			t.Errorf("want -F field with expanded value:\n%s", got)
		}
	})

	t.Run("the caller's fields are not modified", func(t *testing.T) {
		fields := []config.FormField{{Key: "n", Value: "{{WHO}}"}}
		_, err := ex.GenerateCurl(CurlParams{Method: "POST", URL: "https://e.com", BodyFormat: config.BodyFormatURLEncoded, FormFields: fields, Variables: map[string]string{"WHO": "x"}})
		if err != nil {
			t.Fatal(err)
		}
		if fields[0].Value != "{{WHO}}" {
			t.Errorf("input field mutated: %q", fields[0].Value)
		}
	})

	t.Run("unknown environment is an error", func(t *testing.T) {
		if _, err := ex.GenerateCurl(CurlParams{Method: "GET", URL: "https://e.com", Environment: "nope"}); err == nil {
			t.Error("GenerateCurl() with an unknown environment should fail")
		}
	})
}

// The Wails bridge sends camelCase keys; pin the JSON contract the frontend uses.
func TestRequestParams_JSONKeys(t *testing.T) {
	var p RequestParams
	in := `{"method":"POST","url":"u","body":"b","bodyFormat":"multipart","formFields":[{"key":"k","value":"v","isFile":false,"fileName":"","fileContent":null,"contentType":""}],"headers":{"A":"1"},"timeoutMs":1500,"sessionName":"s","sessionNew":true,"variables":{"V":"1"},"environment":"dev"}`
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if p.Method != "POST" || p.URL != "u" || p.Body != "b" || p.BodyFormat != config.BodyFormatMultipart ||
		len(p.FormFields) != 1 || p.Headers["A"] != "1" || p.TimeoutMs != 1500 || p.SessionName != "s" ||
		!p.SessionNew || p.Variables["V"] != "1" || p.Environment != "dev" {
		t.Errorf("decoded params = %+v", p)
	}

	var c CurlParams
	if err := json.Unmarshal([]byte(`{"method":"GET","url":"u","headers":{},"body":"","bodyFormat":"urlencoded","formFields":[],"environment":"e","variables":{"A":"b"}}`), &c); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if c.Method != "GET" || c.BodyFormat != config.BodyFormatURLEncoded || c.Environment != "e" || c.Variables["A"] != "b" {
		t.Errorf("decoded curl params = %+v", c)
	}
}
