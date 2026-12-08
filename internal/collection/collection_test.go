package collection

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/capture"
	"ilo-pana/internal/jsonstore"
)

func tempDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "collections")
	return dir
}

func testRequest(name string) SavedRequest {
	return SavedRequest{
		Name:    name,
		Method:  "GET",
		URL:     "https://example.com/" + name,
		Headers: map[string]string{"Accept": "application/json"},
		Updated: time.Now(),
	}
}

func TestUpsertAddsAndReplaces(t *testing.T) {
	c := &Collection{Name: "api"}
	c.Upsert(testRequest("one"))
	c.Upsert(testRequest("two"))
	c.Upsert(testRequest("one"))

	if len(c.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(c.Requests))
	}
	if _, ok := c.Find("one"); !ok {
		t.Fatal("expected to find request 'one'")
	}
	if _, ok := c.Find("missing"); ok {
		t.Fatal("did not expect to find request 'missing'")
	}
}

func TestRemove(t *testing.T) {
	c := &Collection{Name: "api"}
	c.Upsert(testRequest("one"))

	if !c.Remove("one") {
		t.Fatal("expected Remove to return true for existing request")
	}
	if len(c.Requests) != 0 {
		t.Fatalf("expected 0 requests, got %d", len(c.Requests))
	}
	if c.Remove("one") {
		t.Fatal("expected Remove to return false for missing request")
	}
}

func TestUpsertPreservesCreated(t *testing.T) {
	c := &Collection{Name: "api"}
	req := testRequest("one")
	req.Created = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.Upsert(req)

	req.Updated = time.Now()
	c.Upsert(req)

	got, _ := c.Find("one")
	if !got.Created.Equal(req.Created) {
		t.Fatalf("expected Created to be preserved, got %v", got.Created)
	}
}

func TestFileStorageRoundTrip(t *testing.T) {
	fs := NewFileStorage(tempDir(t))
	c := &Collection{Name: "api", Created: time.Now()}
	c.Upsert(testRequest("one"))
	c.Upsert(testRequest("two"))

	if err := fs.Save(c); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := fs.Load("api")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Name != "api" {
		t.Fatalf("expected name 'api', got %q", loaded.Name)
	}
	if len(loaded.Requests) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(loaded.Requests))
	}

	names, err := fs.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(names) != 1 || names[0] != "api" {
		t.Fatalf("expected [api], got %v", names)
	}
}

func TestFileStorageDelete(t *testing.T) {
	fs := NewFileStorage(tempDir(t))
	c := &Collection{Name: "api"}
	if err := fs.Save(c); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if err := fs.Delete("api"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := fs.Load("api"); !jsonstore.IsNotFound(err) {
		t.Fatalf("expected not-exist error after delete, got %v", err)
	}
}

func TestFileStorageRejectsUnsafeNames(t *testing.T) {
	fs := NewFileStorage(tempDir(t))
	for _, name := range []string{"a/b:c", "../evil", ".."} {
		if err := fs.Save(&Collection{Name: name}); !errors.Is(err, jsonstore.ErrInvalidName) {
			t.Errorf("Save(%q) error = %v, want ErrInvalidName", name, err)
		}
	}
	if names, _ := fs.List(); len(names) != 0 {
		t.Fatalf("nothing should have been written, got %v", names)
	}
}

func TestFileStorageUpdate(t *testing.T) {
	fs := NewFileStorage(tempDir(t))
	err := fs.Update("api", func(c *Collection) (*Collection, error) {
		if c != nil {
			t.Errorf("existing = %+v, want nil", c)
		}
		return &Collection{Name: "api", Requests: []SavedRequest{testRequest("one")}}, nil
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	got, err := fs.Load("api")
	if err != nil || len(got.Requests) != 1 {
		t.Fatalf("Load = %+v, %v", got, err)
	}
}

func TestMarshalUnmarshalRoundTrip(t *testing.T) {
	c := &Collection{Name: "api", Created: time.Now()}
	c.Upsert(testRequest("one"))

	json, err := c.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON failed: %v", err)
	}

	back, err := UnmarshalJSON(json)
	if err != nil {
		t.Fatalf("UnmarshalJSON failed: %v", err)
	}
	if back.Name != "api" {
		t.Fatalf("expected name 'api', got %q", back.Name)
	}
	if len(back.Requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(back.Requests))
	}
}

func TestUnmarshalInvalidJSON(t *testing.T) {
	if _, err := UnmarshalJSON("{not json"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func fullRequest() SavedRequest {
	return SavedRequest{
		Name:         "upload",
		Method:       "POST",
		URL:          "https://example.com/up",
		Headers:      map[string]string{"X-A": "1"},
		Variables:    map[string]string{"ID": "7"},
		BodyFormat:   "multipart",
		FormFields:   []SavedFormField{{Key: "name", Value: "alice"}, {Key: "avatar", Type: "file", FileName: "a.png", ContentType: "image/png"}},
		TimeoutSec:   45,
		SessionName:  "dev-session",
		Environment:  "staging",
		Assertions:   []SavedAssertion{{Name: "ok", Kind: "status_equals", Target: "200"}, {Kind: "json_path_equals", Target: "a.b", Expected: "1"}},
		Auth:         &SavedAuth{Type: "basic", Username: "alice"},
		Insecure:     true,
		NoFollow:     true,
		MaxRedirects: 3,
		Captures: []capture.Rule{
			{Variable: "USER_ID", Source: capture.SourceJSONPath, Expression: "data.user.id"},
			{Variable: "STATUS", Source: capture.SourceStatus},
		},
	}
}

func TestSavedRequestKeepsTheFullEditorState(t *testing.T) {
	c := &Collection{Name: "api"}
	c.Upsert(fullRequest())

	out, err := c.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() error = %v", err)
	}
	got, err := UnmarshalJSON(out)
	if err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}
	req, ok := got.Find("upload")
	if !ok {
		t.Fatal("request lost in the round trip")
	}
	want := fullRequest()
	if !reflect.DeepEqual(req, want) {
		t.Errorf("round trip =\n  %+v\nwant\n  %+v", req, want)
	}
}

func TestSavedRequestNeverStoresSecrets(t *testing.T) {
	out, _ := json.Marshal(fullRequest())
	for _, forbidden := range []string{"password", "token", "fileContent"} {
		if strings.Contains(strings.ToLower(string(out)), forbidden) {
			t.Errorf("saved request JSON mentions %q: %s", forbidden, out)
		}
	}
}

func TestSavedRequestOmitsEmptyOptionalFields(t *testing.T) {
	out, _ := json.Marshal(SavedRequest{Name: "n", Method: "GET", URL: "u"})
	for _, key := range []string{"bodyFormat", "formFields", "timeoutSec", "sessionName", "environment", "assertions", "auth", "insecure", "noFollow", "maxRedirects", "captures"} {
		if strings.Contains(string(out), `"`+key+`"`) {
			t.Errorf("empty %s should be omitted: %s", key, out)
		}
	}
}

func TestOldCollectionFilesStillLoad(t *testing.T) {
	old := `{"name":"legacy","requests":[{"name":"r","method":"POST","url":"https://e.com","headers":{"A":"1"},"body":"x","variables":{"V":"1"},"created":"2024-01-01T00:00:00Z","updated":"2024-01-02T00:00:00Z"}],"created":"2024-01-01T00:00:00Z","updated":"2024-01-02T00:00:00Z"}`
	c, err := UnmarshalJSON(old)
	if err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}
	req, _ := c.Find("r")
	if req.Method != "POST" || req.Body != "x" || req.Headers["A"] != "1" || req.Variables["V"] != "1" {
		t.Errorf("legacy request = %+v", req)
	}
	if req.BodyFormat != "" || len(req.FormFields) != 0 || req.TimeoutSec != 0 || req.Auth != nil || len(req.Assertions) != 0 || req.Insecure || req.NoFollow || req.MaxRedirects != 0 {
		t.Errorf("new fields should default to empty: %+v", req)
	}
}

func TestDisabledRowsRoundTripAndOldFilesStillLoad(t *testing.T) {
	c := &Collection{Name: "api"}
	req := testRequest("one")
	req.DisabledHeaders = map[string]string{"X-Off": "1"}
	req.DisabledVariables = map[string]string{"TOKEN": "t"}
	c.Upsert(req)

	// Export/import through JSON keeps them.
	text, err := c.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	back, err := UnmarshalJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := back.Find("one")
	if got.DisabledHeaders["X-Off"] != "1" || got.DisabledVariables["TOKEN"] != "t" {
		t.Errorf("disabled rows lost: %+v", got)
	}

	// Through the file storage too, under the documented JSON keys.
	fs := NewFileStorage(tempDir(t))
	if err := fs.Save(c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"disabledHeaders"`) || !strings.Contains(text, `"disabledVariables"`) {
		t.Errorf("JSON keys changed: %s", text)
	}
	loaded, err := fs.Load("api")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := loaded.Find("one"); r.DisabledHeaders["X-Off"] != "1" {
		t.Errorf("storage round trip lost the rows: %+v", r)
	}

	// Without disabled rows nothing is written, and a file from before these
	// fields existed loads with them empty.
	plain, _ := (&Collection{Name: "p", Requests: []SavedRequest{testRequest("r")}}).ToJSON()
	if strings.Contains(plain, "disabled") {
		t.Errorf("empty disabled rows must be omitted: %s", plain)
	}
	old, err := UnmarshalJSON(`{"name":"old","requests":[{"name":"r","method":"GET","url":"u","headers":{"A":"1"},"created":"2026-01-01T00:00:00Z","updated":"2026-01-01T00:00:00Z"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := old.Find("r"); r.Headers["A"] != "1" || r.DisabledHeaders != nil || r.DisabledVariables != nil {
		t.Errorf("old file: %+v", r)
	}
}

func TestSavedRequestCapturesRoundTripAndOldFilesHaveNone(t *testing.T) {
	req := fullRequest()
	c := &Collection{Name: "api"}
	c.Upsert(req)
	out, err := c.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	compact, _ := json.Marshal(req)
	if !strings.Contains(string(compact), `"captures":[{"variable":"USER_ID","source":"json_path","expression":"data.user.id"},{"variable":"STATUS","source":"status"}]`) {
		t.Errorf("captures are stored as rules: %s", compact)
	}
	back, err := UnmarshalJSON(out)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := back.Find("upload")
	if !reflect.DeepEqual(got.Captures, req.Captures) {
		t.Errorf("captures = %+v, want %+v", got.Captures, req.Captures)
	}

	old, err := UnmarshalJSON(`{"name":"l","requests":[{"name":"r","method":"GET","url":"u","created":"2024-01-01T00:00:00Z","updated":"2024-01-01T00:00:00Z"}],"created":"2024-01-01T00:00:00Z","updated":"2024-01-01T00:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := old.Find("r"); len(r.Captures) != 0 {
		t.Errorf("an old request has captures: %+v", r.Captures)
	}
}
