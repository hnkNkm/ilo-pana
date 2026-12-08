package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/config"
	"ilo-pana/internal/response"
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
	result, err := ex.Execute(context.Background(), RequestParams{Method: "get", URL: server.URL, TimeoutMs: 5000})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("StatusCode = %d, want 200", result.StatusCode)
	}
	if !strings.Contains(result.Body, `"ok":"yes"`) {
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

	result, err := ex.Execute(context.Background(), RequestParams{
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
	_, err := ex.Execute(context.Background(), RequestParams{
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

	_, err := ex.Execute(context.Background(), RequestParams{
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
	_, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: "not-a-url", TimeoutMs: 5000})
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
		res, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL + path, TimeoutMs: 5000, SessionName: "gui", SessionNew: reset})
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
			result, err := ex.Execute(context.Background(), RequestParams{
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
	_, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: "{{BASE}}/x", TimeoutMs: 5000})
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
	result, err := ex.Execute(context.Background(), RequestParams{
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
	_, execErr := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000})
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
	in := `{"method":"POST","url":"u","body":"b","bodyFormat":"multipart","formFields":[{"key":"k","value":"v","isFile":false,"fileName":"","fileContent":null,"contentType":""}],"headers":{"A":"1"},"timeoutMs":1500,"sessionName":"s","sessionNew":true,"variables":{"V":"1"},"environment":"dev","insecure":true,"noFollow":true,"maxRedirects":3}`
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if p.Method != "POST" || p.URL != "u" || p.Body != "b" || p.BodyFormat != config.BodyFormatMultipart ||
		len(p.FormFields) != 1 || p.Headers["A"] != "1" || p.TimeoutMs != 1500 || p.SessionName != "s" ||
		!p.SessionNew || p.Variables["V"] != "1" || p.Environment != "dev" || !p.Insecure || !p.NoFollow || p.MaxRedirects != 3 {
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

// slowServer blocks every request until the test ends and signals when a
// request has arrived.
func slowServer(t *testing.T) (*httptest.Server, <-chan struct{}) {
	t.Helper()
	arrived := make(chan struct{}, 8)
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		select {
		case <-done:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(done)
		server.Close()
	})
	return server, arrived
}

func executeAsync(ex *RequestExecutor, ctx context.Context, params RequestParams) <-chan error {
	out := make(chan error, 1)
	go func() {
		_, err := ex.Execute(ctx, params)
		out <- err
	}()
	return out
}

func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the request to reach the server")
	}
}

func waitErr(t *testing.T, ch <-chan error) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Execute did not return after cancellation")
		return nil
	}
}

func TestRequestExecutor_CancelAbortsInFlightRequest(t *testing.T) {
	server, arrived := slowServer(t)
	ex, _ := newTestExecutor(t)

	result := executeAsync(ex, context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 30000, RequestID: "r1"})
	waitFor(t, arrived)

	if !ex.Cancel("r1") {
		t.Fatal("Cancel() = false for a running request")
	}
	if err := waitErr(t, result); !errors.Is(err, ErrRequestCancelled) {
		t.Fatalf("Execute() error = %v, want ErrRequestCancelled", err)
	}
	if err := ErrRequestCancelled; err.Error() != "request cancelled" {
		t.Errorf("message = %q, the frontend matches \"request cancelled\"", err.Error())
	}
	if ex.Cancel("r1") {
		t.Error("Cancel() = true after the request finished")
	}
}

func TestRequestExecutor_CancelOnlyAffectsItsOwnRequest(t *testing.T) {
	server, arrived := slowServer(t)
	ex, _ := newTestExecutor(t)

	a := executeAsync(ex, context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 30000, RequestID: "a"})
	b := executeAsync(ex, context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 400, RequestID: "b"})
	waitFor(t, arrived)
	waitFor(t, arrived)

	ex.Cancel("a")
	if err := waitErr(t, a); !errors.Is(err, ErrRequestCancelled) {
		t.Errorf("request a error = %v, want cancelled", err)
	}
	// b was not cancelled: it ends with its own timeout, not as cancelled.
	if err := waitErr(t, b); err == nil || errors.Is(err, ErrRequestCancelled) {
		t.Errorf("request b error = %v, want a timeout", err)
	}
}

func TestRequestExecutor_ParentContextCancellation(t *testing.T) {
	server, arrived := slowServer(t)
	ex, _ := newTestExecutor(t)
	ctx, cancel := context.WithCancel(context.Background())

	result := executeAsync(ex, ctx, RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 30000})
	waitFor(t, arrived)
	cancel()
	if err := waitErr(t, result); !errors.Is(err, ErrRequestCancelled) {
		t.Errorf("Execute() error = %v, want ErrRequestCancelled", err)
	}
}

func TestRequestExecutor_TimeoutIsNotReportedAsCancelled(t *testing.T) {
	server, _ := slowServer(t)
	ex, _ := newTestExecutor(t)
	_, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 100, RequestID: "t"})
	if err == nil || errors.Is(err, ErrRequestCancelled) {
		t.Errorf("Execute() error = %v, want a timeout error", err)
	}
	if ex.Cancel("t") {
		t.Error("request id stays registered after a timeout")
	}
}

func TestRequestExecutor_DuplicateRequestID(t *testing.T) {
	server, arrived := slowServer(t)
	ex, _ := newTestExecutor(t)

	first := executeAsync(ex, context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 30000, RequestID: "dup"})
	waitFor(t, arrived)
	if _, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL, RequestID: "dup"}); err == nil {
		t.Error("a second request with the same id should be rejected")
	}
	ex.Cancel("dup")
	waitErr(t, first)
}

func TestRequestExecutor_CancelUnknownID(t *testing.T) {
	ex, _ := newTestExecutor(t)
	if ex.Cancel("nope") {
		t.Error("Cancel() = true for an unknown id")
	}
}

func TestRequestExecutor_RunEvaluatesAssertions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, "hello world")
	}))
	defer server.Close()
	ex, _ := newTestExecutor(t)

	res, err := ex.Run(context.Background(), RequestParams{
		Method: "GET", URL: server.URL, TimeoutMs: 5000,
		Assertions: []assertion.Rule{
			{Kind: assertion.KindStatusRange, Target: "2xx"},
			{Kind: assertion.KindBodyContains, Target: "mars"},
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if res.Response.StatusCode != 201 || len(res.Assertions) != 2 || !res.Assertions[0].Passed || res.Assertions[1].Passed {
		t.Errorf("Run() = %+v / %+v", res.Response, res.Assertions)
	}

	none, err := ex.Run(context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000})
	if err != nil || none.Assertions == nil || len(none.Assertions) != 0 {
		t.Errorf("Run() without rules = %+v, %v; want an empty non-nil list", none, err)
	}
}

func TestRequestExecutor_VerifiesTLSUnlessInsecure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "secure") }))
	defer server.Close()
	ex, _ := newTestExecutor(t)

	if _, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000}); err == nil {
		t.Fatal("a self-signed certificate must be rejected by default")
	}
	data, err := ex.Execute(context.Background(), RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000, Insecure: true})
	if err != nil {
		t.Fatalf("Insecure request error = %v", err)
	}
	if data.Body != "secure" {
		t.Errorf("Body = %q", data.Body)
	}
}

func redirectServer(t *testing.T, hops int) *httptest.Server {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		if r.URL.Path != "/" {
			n, _ = strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/hop/"))
		}
		if n >= hops {
			io.WriteString(w, "arrived")
			return
		}
		http.Redirect(w, r, "/hop/"+strconv.Itoa(n+1), http.StatusFound)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestRequestExecutor_RedirectOptions(t *testing.T) {
	server := redirectServer(t, 3)
	ex, _ := newTestExecutor(t)
	run := func(p RequestParams) (*response.ResponseData, error) {
		p.Method, p.URL, p.TimeoutMs = "GET", server.URL, 5000
		return ex.Execute(context.Background(), p)
	}

	data, err := run(RequestParams{})
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if data.Body != "arrived" || len(data.Redirects) != 3 {
		t.Errorf("followed by default: body=%q redirects=%d", data.Body, len(data.Redirects))
	}

	data, err = run(RequestParams{NoFollow: true})
	if err != nil {
		t.Fatalf("NoFollow: %v", err)
	}
	if data.StatusCode != 302 || len(data.Redirects) != 0 {
		t.Errorf("NoFollow: status=%d redirects=%d, want the first 302 itself", data.StatusCode, len(data.Redirects))
	}

	if _, err = run(RequestParams{MaxRedirects: 2}); err == nil || !strings.Contains(err.Error(), "stopped after 2 redirects") {
		t.Errorf("MaxRedirects 2 over 3 hops: err = %v", err)
	}
	data, err = run(RequestParams{MaxRedirects: 3})
	if err != nil || data.Body != "arrived" {
		t.Errorf("MaxRedirects 3 over 3 hops: err=%v", err)
	}

	for _, bad := range []int{-1, MaxRedirectsLimit + 1} {
		if _, err = run(RequestParams{MaxRedirects: bad}); err == nil || !strings.Contains(err.Error(), "max redirects") {
			t.Errorf("MaxRedirects %d: err = %v, want a range error", bad, err)
		}
	}
}
