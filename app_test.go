package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/capture"
	"ilo-pana/internal/collection"
	"ilo-pana/internal/config"
	"ilo-pana/internal/environment"
	"ilo-pana/internal/response"
	"ilo-pana/internal/service"
)

func TestExecuteRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]interface{}{
			"method":  r.Method,
			"path":    r.URL.Path,
			"headers": r.Header,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp) // a write error means the client left
	}))
	defer server.Close()

	app := newTestApp(t)

	t.Run("basic_get", func(t *testing.T) {
		result, err := execute(app, service.RequestParams{
			Method:    "get",
			URL:       server.URL + "/json",
			TimeoutMs: 5000,
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		if result.StatusCode != 200 {
			t.Errorf("StatusCode = %d, want 200", result.StatusCode)
		}
		if len(result.Body) == 0 {
			t.Error("Body is empty")
		}
	})

	t.Run("variable_expansion", func(t *testing.T) {
		result, err := execute(app, service.RequestParams{
			Method:    "GET",
			URL:       "{{BASE}}/users/{{ID}}",
			Headers:   map[string]string{"X-Token": "token-{{TOKEN}}"},
			TimeoutMs: 5000,
			Variables: map[string]string{
				"BASE":  server.URL,
				"ID":    "42",
				"TOKEN": "abc",
			},
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		var resp struct {
			Path    string              `json:"path"`
			Headers map[string][]string `json:"headers"`
		}
		if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		if resp.Path != "/users/42" {
			t.Errorf("path = %q, want /users/42", resp.Path)
		}
		if got := resp.Headers["X-Token"][0]; got != "token-abc" {
			t.Errorf("X-Token = %q, want token-abc", got)
		}
	})

	t.Run("environment_variable_expansion", func(t *testing.T) {
		if err := app.SaveEnvironment("dev", map[string]string{
			"BASE": server.URL,
			"ID":   "7",
		}); err != nil {
			t.Fatalf("SaveEnvironment() error = %v", err)
		}

		result, err := execute(app, service.RequestParams{
			Method:      "GET",
			URL:         "{{BASE}}/env/{{ID}}",
			TimeoutMs:   5000,
			Environment: "dev",
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		var resp struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		if resp.Path != "/env/7" {
			t.Errorf("path = %q, want /env/7", resp.Path)
		}
	})

	t.Run("request_variables_override_environment", func(t *testing.T) {
		result, err := execute(app, service.RequestParams{
			Method:      "GET",
			URL:         "{{BASE}}/override",
			Headers:     map[string]string{"X-Mode": "{{MODE}}"},
			TimeoutMs:   5000,
			Environment: "dev",
			Variables:   map[string]string{"MODE": "request"},
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		var resp struct {
			Headers map[string][]string `json:"headers"`
		}
		if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		if got := resp.Headers["X-Mode"][0]; got != "request" {
			t.Errorf("X-Mode = %q, want %q (request variable should win)", got, "request")
		}
	})

	t.Run("missing_environment_errors", func(t *testing.T) {
		_, err := execute(app, service.RequestParams{
			Method:      "GET",
			URL:         server.URL,
			TimeoutMs:   5000,
			Environment: "does-not-exist",
		})
		if err == nil {
			t.Error("ExecuteRequest() error = nil, want error for missing environment")
		}
	})

	t.Run("invalid_url", func(t *testing.T) {
		_, err := execute(app, service.RequestParams{
			Method:    "GET",
			URL:       "not-a-url",
			TimeoutMs: 5000,
		})
		if err == nil {
			t.Error("ExecuteRequest() error = nil, want error for invalid URL")
		}
	})

	t.Run("timeout_clamped_to_max", func(t *testing.T) {
		// TimeoutMs above the 5-minute cap should be accepted (clamped server-side)
		result, err := execute(app, service.RequestParams{
			Method:    "GET",
			URL:       server.URL,
			TimeoutMs: 999999999,
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		if result.StatusCode != 200 {
			t.Errorf("StatusCode = %d, want 200", result.StatusCode)
		}
	})

	t.Run("multipart_upload", func(t *testing.T) {
		result, err := execute(app, service.RequestParams{
			Method:     "POST",
			URL:        server.URL + "/multipart",
			BodyFormat: "multipart",
			FormFields: []config.FormField{
				{Key: "title", Value: "doc"},
				{Key: "file", IsFile: true, FileName: "a.txt", FileContent: []byte("contents"), ContentType: "text/plain"},
			},
			TimeoutMs: 5000,
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() multipart error = %v", err)
		}
		var resp struct {
			Headers map[string][]string `json:"headers"`
		}
		if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		contentType := ""
		if v := resp.Headers["Content-Type"]; len(v) > 0 {
			contentType = v[0]
		}
		if !strings.HasPrefix(contentType, "multipart/form-data; boundary=") {
			t.Errorf("Content-Type = %q, want multipart with boundary", contentType)
		}
	})

	t.Run("urlencoded_form", func(t *testing.T) {
		result, err := execute(app, service.RequestParams{
			Method:     "POST",
			URL:        server.URL + "/form",
			BodyFormat: "urlencoded",
			FormFields: []config.FormField{
				{Key: "name", Value: "alice"},
			},
			TimeoutMs: 5000,
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() urlencoded error = %v", err)
		}
		var resp struct {
			Headers map[string][]string `json:"headers"`
		}
		if err := json.Unmarshal([]byte(result.Body), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if v := resp.Headers["Content-Type"]; len(v) == 0 || v[0] != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %v, want urlencoded", v)
		}
	})
}

// newTestApp returns an App backed by temp-dir storages.
func newTestApp(t *testing.T) *App {
	t.Helper()
	collections := service.NewCollectionService(
		collection.NewFileStorage(filepath.Join(t.TempDir(), "collections")),
		service.RealClock(),
	)
	environments := service.NewEnvironmentService(
		environment.NewFileStorage(filepath.Join(t.TempDir(), "environments")),
		service.RealClock(),
	)
	return &App{
		executor:     service.NewRequestExecutor(environments),
		collections:  collections,
		environments: environments,
		openapi:      service.NewOpenAPIImporter(collections, service.RealClock()),
	}
}

func TestEnvironmentsCRUD(t *testing.T) {
	app := newTestApp(t)
	t.Run("save_and_list", func(t *testing.T) {
		if err := app.SaveEnvironment("dev", map[string]string{"BASE_URL": "http://localhost:8080"}); err != nil {
			t.Fatalf("SaveEnvironment() error = %v", err)
		}
		if err := app.SaveEnvironment("prod", map[string]string{"BASE_URL": "https://api.example.com"}); err != nil {
			t.Fatalf("SaveEnvironment() error = %v", err)
		}
		names, err := app.ListEnvironments()
		if err != nil {
			t.Fatalf("ListEnvironments() error = %v", err)
		}
		if len(names) != 2 {
			t.Errorf("ListEnvironments() = %v, want 2", names)
		}
	})

	t.Run("load_and_upsert_preserves_created", func(t *testing.T) {
		first, err := app.GetEnvironment("dev")
		if err != nil {
			t.Fatalf("GetEnvironment() error = %v", err)
		}
		created := first.Created

		if err := app.SaveEnvironment("dev", map[string]string{"BASE_URL": "http://localhost:9090"}); err != nil {
			t.Fatalf("SaveEnvironment() upsert error = %v", err)
		}
		second, err := app.GetEnvironment("dev")
		if err != nil {
			t.Fatalf("GetEnvironment() error = %v", err)
		}
		if !second.Created.Equal(created) {
			t.Errorf("Created changed on upsert: %v -> %v", created, second.Created)
		}
		if second.Variables["BASE_URL"] != "http://localhost:9090" {
			t.Errorf("variables not updated: %v", second.Variables)
		}
	})

	t.Run("validation", func(t *testing.T) {
		if err := app.SaveEnvironment("", map[string]string{}); err == nil {
			t.Error("expected error for empty name")
		}
		if err := app.DeleteEnvironment("missing"); err == nil {
			t.Error("expected error for missing environment")
		}
	})

	t.Run("delete", func(t *testing.T) {
		if err := app.DeleteEnvironment("prod"); err != nil {
			t.Fatalf("DeleteEnvironment() error = %v", err)
		}
		names, err := app.ListEnvironments()
		if err != nil {
			t.Fatalf("ListEnvironments() error = %v", err)
		}
		if len(names) != 1 || names[0] != "dev" {
			t.Errorf("ListEnvironments() = %v, want [dev]", names)
		}
	})
}

func TestCollectionsCRUD(t *testing.T) {
	app := newTestApp(t)

	req := collection.SavedRequest{
		Name:    "get-pikachu",
		Method:  "GET",
		URL:     "https://pokeapi.co/api/v2/pokemon/pikachu",
		Headers: map[string]string{"Accept": "application/json"},
	}

	t.Run("save_and_list", func(t *testing.T) {
		if err := app.SaveRequest("pokemon", req); err != nil {
			t.Fatalf("SaveRequest() error = %v", err)
		}
		names, err := app.ListCollections()
		if err != nil {
			t.Fatalf("ListCollections() error = %v", err)
		}
		if len(names) != 1 || names[0] != "pokemon" {
			t.Errorf("ListCollections() = %v, want [pokemon]", names)
		}
	})

	t.Run("load_and_upsert", func(t *testing.T) {
		req2 := req
		req2.Name = "get-raichu"
		req2.URL = "https://pokeapi.co/api/v2/pokemon/raichu"
		if err := app.SaveRequest("pokemon", req2); err != nil {
			t.Fatalf("SaveRequest() error = %v", err)
		}

		// Upsert same name: should replace, not duplicate
		req3 := req
		req3.Method = "POST"
		if err := app.SaveRequest("pokemon", req3); err != nil {
			t.Fatalf("SaveRequest() upsert error = %v", err)
		}

		c, err := app.GetCollection("pokemon")
		if err != nil {
			t.Fatalf("GetCollection() error = %v", err)
		}
		if len(c.Requests) != 2 {
			t.Errorf("expected 2 requests, got %d", len(c.Requests))
		}
		got, ok := c.Find("get-pikachu")
		if !ok {
			t.Fatal("expected to find get-pikachu")
		}
		if got.Method != "POST" {
			t.Errorf("upserted method = %q, want POST", got.Method)
		}
	})

	t.Run("validation", func(t *testing.T) {
		if err := app.SaveRequest("", req); err == nil {
			t.Error("SaveRequest() with empty collection name should error")
		}
		bad := req
		bad.Name = ""
		if err := app.SaveRequest("pokemon", bad); err == nil {
			t.Error("SaveRequest() with empty request name should error")
		}
	})

	t.Run("delete_request", func(t *testing.T) {
		if err := app.DeleteRequest("pokemon", "get-raichu"); err != nil {
			t.Fatalf("DeleteRequest() error = %v", err)
		}
		c, _ := app.GetCollection("pokemon")
		if _, ok := c.Find("get-raichu"); ok {
			t.Error("get-raichu should be deleted")
		}
		if err := app.DeleteRequest("pokemon", "nope"); err == nil {
			t.Error("DeleteRequest() of missing request should error")
		}
	})

	t.Run("export_import", func(t *testing.T) {
		exported, err := app.ExportCollection("pokemon")
		if err != nil {
			t.Fatalf("ExportCollection() error = %v", err)
		}
		if err := app.DeleteCollection("pokemon"); err != nil {
			t.Fatalf("DeleteCollection() error = %v", err)
		}
		if err := app.ImportCollection(exported); err != nil {
			t.Fatalf("ImportCollection() error = %v", err)
		}
		c, err := app.GetCollection("pokemon")
		if err != nil {
			t.Fatalf("GetCollection() after import error = %v", err)
		}
		if len(c.Requests) != 1 {
			t.Errorf("expected 1 request after import, got %d", len(c.Requests))
		}
		if err := app.ImportCollection("{bad json"); err == nil {
			t.Error("ImportCollection() of invalid JSON should error")
		}
	})
}

func TestImportOpenAPI(t *testing.T) {
	app := newTestApp(t)

	const spec = `
openapi: 3.0.3
info:
  title: Petstore
servers:
  - url: https://api.example.com/v1
paths:
  /pets/{petId}:
    get:
      operationId: getPet
      parameters:
        - name: petId
          in: path
          required: true
          schema: {type: string}
  /pets:
    post:
      operationId: createPet
      requestBody:
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Pet'
components:
  schemas:
    Pet:
      type: object
      properties:
        name: {type: string, default: rex}
`

	t.Run("import_into_named_collection", func(t *testing.T) {
		n, err := app.ImportOpenAPI(spec, "petstore")
		if err != nil {
			t.Fatalf("ImportOpenAPI() error = %v", err)
		}
		if n != 2 {
			t.Errorf("imported = %d, want 2", n)
		}
		c, err := app.GetCollection("petstore")
		if err != nil {
			t.Fatalf("GetCollection() error = %v", err)
		}
		if len(c.Requests) != 2 {
			t.Fatalf("requests = %d, want 2", len(c.Requests))
		}
		var get, post *collection.SavedRequest
		for i := range c.Requests {
			switch c.Requests[i].Method {
			case "GET":
				get = &c.Requests[i]
			case "POST":
				post = &c.Requests[i]
			}
		}
		if get == nil || get.URL != "https://api.example.com/v1/pets/{{petId}}" {
			t.Errorf("unexpected imported GET request: %+v", get)
		}
		if get.Variables["petId"] != "" {
			t.Errorf("petId variable not registered: %+v", get.Variables)
		}
		if post == nil || !strings.Contains(post.Body, `"name": "rex"`) {
			t.Errorf("POST body should include generated example: %+v", post)
		}
	})

	t.Run("import_without_name_uses_title", func(t *testing.T) {
		// Fresh app: "Petstore" would otherwise collide (case-only) with the
		// "petstore" collection created above.
		app := newTestApp(t)
		if _, err := app.ImportOpenAPI(spec, ""); err != nil {
			t.Fatalf("ImportOpenAPI() without collection name error = %v", err)
		}
		if _, err := app.GetCollection("Petstore"); err != nil {
			t.Errorf("collection should be named after spec title: %v", err)
		}
	})

	t.Run("invalid_spec_errors", func(t *testing.T) {
		if _, err := app.ImportOpenAPI("not: a: spec", "x"); err == nil {
			t.Error("ImportOpenAPI() of invalid spec should error")
		}
	})
}

func TestImportCurl(t *testing.T) {
	app := newTestApp(t)

	t.Run("parses a request", func(t *testing.T) {
		req, err := app.ImportCurl(`curl -X PUT https://example.com/x -H 'A: 1' -d 'b=2'`)
		if err != nil {
			t.Fatalf("ImportCurl() error = %v", err)
		}
		if req.Method != "PUT" || req.URL != "https://example.com/x" || req.Body != "b=2" || req.Headers["A"] != "1" {
			t.Errorf("ImportCurl() = %+v", req)
		}
	})

	t.Run("returns nil on error", func(t *testing.T) {
		req, err := app.ImportCurl(`curl -X`)
		if err == nil {
			t.Fatal("ImportCurl() error = nil, want error")
		}
		if req != nil {
			t.Errorf("ImportCurl() = %+v on error, want nil", req)
		}
	})

	t.Run("form upload carries fields and warnings", func(t *testing.T) {
		req, err := app.ImportCurl(`curl -F name=alice -F 'avatar=@/tmp/a.png;type=image/png' https://example.com/up`)
		if err != nil {
			t.Fatalf("ImportCurl() error = %v", err)
		}
		if req.BodyFormat != config.BodyFormatMultipart || len(req.FormFields) != 2 || !req.FormFields[1].IsFile ||
			req.FormFields[1].FileName != "a.png" || len(req.FormFields[1].FileContent) != 0 || len(req.Warnings) == 0 {
			t.Errorf("ImportCurl() = %+v", req)
		}
		out, _ := json.Marshal(req)
		for _, key := range []string{`"bodyFormat":"multipart"`, `"formFields":[`, `"isFile":true`, `"warnings":[`} {
			if !strings.Contains(string(out), key) {
				t.Errorf("JSON %s lacks %s", out, key)
			}
		}
	})
}

func TestGenerateCurl(t *testing.T) {
	app := newTestApp(t)
	if err := app.SaveEnvironment("dev", map[string]string{"HOST": "dev.example.com"}); err != nil {
		t.Fatalf("SaveEnvironment() error = %v", err)
	}
	got, err := app.GenerateCurl(service.CurlParams{Method: "GET", URL: "https://{{HOST}}/a", Environment: "dev"})
	if err != nil {
		t.Fatalf("GenerateCurl() error = %v", err)
	}
	if !strings.Contains(got, "'https://dev.example.com/a'") {
		t.Errorf("GenerateCurl() = %q, want resolved host", got)
	}
}

func TestCancelRequest(t *testing.T) {
	arrived := make(chan struct{}, 1)
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		select {
		case <-done:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(done)

	app := newTestApp(t)
	errc := make(chan error, 1)
	go func() {
		_, err := execute(app, service.RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 30000, RequestID: "req-1"})
		errc <- err
	}()
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("request never reached the server")
	}

	if !app.CancelRequest("req-1") {
		t.Fatal("CancelRequest() = false for a running request")
	}
	select {
	case err := <-errc:
		if err == nil || err.Error() != "request cancelled" {
			t.Errorf("ExecuteRequest() error = %v, want \"request cancelled\"", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ExecuteRequest did not return after CancelRequest")
	}
	if app.CancelRequest("req-1") {
		t.Error("CancelRequest() = true after the request finished")
	}
	if app.CancelRequest("unknown") {
		t.Error("CancelRequest() = true for an unknown id")
	}
}

// execute runs a request through the App and returns just the response.
func execute(app *App, params service.RequestParams) (*response.ResponseData, error) {
	res, err := app.ExecuteRequest(params)
	if err != nil {
		return nil, err
	}
	return res.Response, nil
}

// The frontend sends uploads as base64 strings (compact in JS memory); Go's JSON
// decoder turns them into the FormField bytes the multipart body is built from.
func TestExecuteRequest_Base64Upload(t *testing.T) {
	content := []byte("PNG\x00\x01binary\xffcontent\n")
	var gotFile []byte
	var gotName, gotType, gotTitle string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotTitle = r.FormValue("title")
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer func() { _ = f.Close() }() // read-only upload part
		gotName, gotType = hdr.Filename, hdr.Header.Get("Content-Type")
		gotFile, _ = io.ReadAll(f)
	}))
	defer server.Close()

	payload := fmt.Sprintf(`{"method":"POST","url":%q,"bodyFormat":"multipart","timeoutMs":5000,"formFields":[`+
		`{"key":"title","value":"doc","isFile":false,"fileName":"","fileContent":null,"contentType":""},`+
		`{"key":"file","value":"","isFile":true,"fileName":"logo.png","fileContent":%q,"contentType":"image/png"}]}`,
		server.URL, base64.StdEncoding.EncodeToString(content))
	var params service.RequestParams
	if err := json.Unmarshal([]byte(payload), &params); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	res, err := newTestApp(t).ExecuteRequest(params)
	if err != nil {
		t.Fatalf("ExecuteRequest() error = %v", err)
	}
	if res.Response.StatusCode != 200 {
		t.Fatalf("status = %d", res.Response.StatusCode)
	}
	if !bytes.Equal(gotFile, content) || gotName != "logo.png" || gotType != "image/png" || gotTitle != "doc" {
		t.Errorf("server got file %q name %q type %q title %q", gotFile, gotName, gotType, gotTitle)
	}
}

func TestExecuteRequest_AssertionsInTheSameRoundTrip(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Trace", "abc")
		_, _ = fmt.Fprint(w, `{"name":"pikachu","stats":[1,2,3]}`)
	}))
	defer server.Close()
	app := newTestApp(t)

	t.Run("results come back with the response, in rule order", func(t *testing.T) {
		res, err := app.ExecuteRequest(service.RequestParams{
			Method:    "GET",
			URL:       server.URL,
			TimeoutMs: 5000,
			Assertions: []assertion.Rule{
				{Name: "ok", Kind: assertion.KindStatusEquals, Target: "200"},
				{Kind: assertion.KindJSONPathEquals, Target: "name", Expected: "raichu"},
				{Kind: assertion.KindJSONPathLength, Target: "stats", Expected: "3"},
				{Kind: assertion.KindHeaderEquals, Target: "x-trace", Expected: "abc"},
			},
		})
		if err != nil {
			t.Fatalf("ExecuteRequest() error = %v", err)
		}
		if res.Response == nil || res.Response.StatusCode != 200 {
			t.Fatalf("response = %+v", res.Response)
		}
		var passed []bool
		for _, r := range res.Assertions {
			passed = append(passed, r.Passed)
		}
		if !reflect.DeepEqual(passed, []bool{true, false, true, true}) {
			t.Errorf("passed = %v, want [true false true true]: %+v", passed, res.Assertions)
		}
		if res.Assertions[0].Rule.Name != "ok" {
			t.Errorf("rule not echoed back: %+v", res.Assertions[0].Rule)
		}
	})

	t.Run("no rules means an empty, non-null result list", func(t *testing.T) {
		res, err := app.ExecuteRequest(service.RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000})
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(res)
		if !strings.Contains(string(out), `"assertions":[]`) || !strings.Contains(string(out), `"response":{`) {
			t.Errorf("JSON = %s, want response and an empty assertions array", out)
		}
	})

	t.Run("a failed request has no result and no assertions run", func(t *testing.T) {
		res, err := app.ExecuteRequest(service.RequestParams{Method: "GET", URL: "not-a-url", TimeoutMs: 5000, Assertions: []assertion.Rule{{Kind: assertion.KindStatusEquals, Target: "200"}}})
		if err == nil || res != nil {
			t.Errorf("ExecuteRequest() = %+v, %v; want nil result and an error", res, err)
		}
	})
}

func TestAssertionKinds(t *testing.T) {
	kinds := newTestApp(t).AssertionKinds()
	if len(kinds) == 0 {
		t.Fatal("AssertionKinds() is empty")
	}
	byKind := map[string]bool{}
	for _, k := range kinds {
		if k.Description == "" || byKind[string(k.Kind)] {
			t.Errorf("kind %+v has no description or is duplicated", k)
		}
		byKind[string(k.Kind)] = true
	}
	for _, want := range []string{"status_equals", "body_matches", "json_path_length", "json_path_type", "header_equals", "response_time_below"} {
		if !byKind[want] {
			t.Errorf("AssertionKinds() lacks %q", want)
		}
	}

	// The frontend reads these exact JSON keys.
	out, _ := json.Marshal(kinds[0])
	for _, key := range []string{`"kind":`, `"usesTarget":`, `"usesExpected":`, `"description":`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("JSON %s lacks %s", out, key)
		}
	}
}

func TestSensitiveHeaderRules(t *testing.T) {
	rules := newTestApp(t).SensitiveHeaderRules()
	out, _ := json.Marshal(rules)
	for _, want := range []string{`"exact":[`, `"suffixes":[`, `"authorization"`, `"set-cookie"`, `"-token"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("rules JSON %s lacks %s", out, want)
		}
	}
}

func TestExecuteRequest_GUIReceivesTheResponseAsReceived(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Api-Key", "secret-key-value")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		_, _ = fmt.Fprint(w, `{"z":1,"a":12345678901234567890}`)
	}))
	defer server.Close()
	res, err := newTestApp(t).ExecuteRequest(service.RequestParams{Method: "GET", URL: server.URL, TimeoutMs: 5000})
	if err != nil {
		t.Fatal(err)
	}
	if res.Response.Body != `{"z":1,"a":12345678901234567890}` {
		t.Errorf("body = %q", res.Response.Body)
	}
	out, _ := json.Marshal(res.Response)
	for _, want := range []string{`"name":"X-Api-Key","value":"secret-key-value"`, `"name":"Set-Cookie","value":"a=1"`, `"name":"Set-Cookie","value":"b=2"`, `"sizeBytes":32`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("JSON %s lacks %s", out, want)
		}
	}
}

func TestExecuteRequestCaptures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"v1"`)
		if r.URL.Path == "/denied" {
			w.WriteHeader(http.StatusForbidden)
		}
		_, _ = io.WriteString(w, `{"access_token":"tok-9","user":{"id":7}}`)
	}))
	defer server.Close()
	app := newTestApp(t)

	rules := []capture.Rule{
		{Variable: "TOKEN", Source: capture.SourceJSONPath, Expression: "access_token"},
		{Variable: "UID", Source: capture.SourceJSONPath, Expression: "user.id"},
		{Variable: "ETAG", Source: capture.SourceHeader, Expression: "ETag"},
		{Variable: "CODE", Source: capture.SourceStatus},
		{Variable: "UID2", Source: capture.SourceBodyRegex, Expression: `"id":(\d+)`},
		{Variable: "NOPE", Source: capture.SourceJSONPath, Expression: "missing"},
	}
	for _, path := range []string{"/login", "/denied"} {
		res, err := app.ExecuteRequest(service.RequestParams{Method: "GET", URL: server.URL + path, TimeoutMs: 5000, Captures: rules})
		if err != nil {
			t.Fatalf("%s: ExecuteRequest() error = %v", path, err)
		}
		got := map[string]string{}
		for _, c := range res.Captures {
			if c.OK {
				got[c.Variable] = c.Value
			}
		}
		wantCode := "200"
		if path == "/denied" {
			wantCode = "403" // HTTP errors still capture
		}
		want := map[string]string{"TOKEN": "tok-9", "UID": "7", "ETAG": `"v1"`, "CODE": wantCode, "UID2": "7"}
		if !reflect.DeepEqual(got, want) || len(res.Captures) != len(rules) || res.Captures[5].OK {
			t.Errorf("%s: captures = %+v", path, res.Captures)
		}
	}

	// The frontend reads these exact JSON keys, in both directions.
	out, err := json.Marshal(service.ExecuteResult{Captures: []capture.Result{{Variable: "A", OK: true, Value: "1", Message: "m"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"captures":`, `"variable":"A"`, `"ok":true`, `"value":"1"`, `"message":"m"`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("ExecuteResult JSON %s lacks %s", out, key)
		}
	}
	var params service.RequestParams
	in := `{"method":"GET","url":"http://x.test","captures":[{"variable":"T","source":"json_path","expression":"a.b"}]}`
	if err := json.Unmarshal([]byte(in), &params); err != nil || len(params.Captures) != 1 || params.Captures[0].Source != capture.SourceJSONPath || params.Captures[0].Expression != "a.b" {
		t.Errorf("RequestParams JSON: %+v, %v", params.Captures, err)
	}
}

func TestExecuteRequestDoesNotCaptureOnTransportFailure(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := closed.URL
	closed.Close()
	res, err := newTestApp(t).ExecuteRequest(service.RequestParams{
		Method: "GET", URL: url, TimeoutMs: 5000,
		Captures: []capture.Rule{{Variable: "CODE", Source: capture.SourceStatus}},
	})
	if err == nil || res != nil {
		t.Errorf("res = %+v, err = %v; want an error and no captures", res, err)
	}
}

func TestCaptureSources(t *testing.T) {
	sources := newTestApp(t).CaptureSources()
	byName := map[capture.Source]capture.SourceInfo{}
	for _, s := range sources {
		byName[s.Source] = s
	}
	for _, want := range []capture.Source{capture.SourceJSONPath, capture.SourceHeader, capture.SourceStatus, capture.SourceBodyRegex} {
		if _, ok := byName[want]; !ok {
			t.Errorf("CaptureSources() lacks %q", want)
		}
	}
	if byName[capture.SourceStatus].UsesExpression || !byName[capture.SourceJSONPath].UsesExpression {
		t.Errorf("UsesExpression flags are wrong: %+v", byName)
	}

	// The frontend reads these exact JSON keys.
	out, _ := json.Marshal(sources[0])
	for _, key := range []string{`"source":`, `"label":`, `"usesExpression":`, `"expressionHint":`, `"description":`, `"cliName":`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("JSON %s lacks %s", out, key)
		}
	}
}
