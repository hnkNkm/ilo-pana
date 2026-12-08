package service

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"ilo-pana/internal/collection"
	"ilo-pana/internal/jsonstore"
)

// failingCollectionStorage implements collection.Storage and fails every call.
type failingCollectionStorage struct{ err error }

func (f *failingCollectionStorage) Load(name string) (*collection.Collection, error) {
	return nil, f.err
}
func (f *failingCollectionStorage) Save(c *collection.Collection) error { return f.err }
func (f *failingCollectionStorage) Update(name string, fn func(*collection.Collection) (*collection.Collection, error)) error {
	return f.err
}
func (f *failingCollectionStorage) Delete(name string) error { return f.err }
func (f *failingCollectionStorage) List() ([]string, error)  { return nil, f.err }

func newCollectionService(t *testing.T, now Clock) *CollectionService {
	t.Helper()
	return NewCollectionService(
		collection.NewFileStorage(filepath.Join(t.TempDir(), "collections")),
		now,
	)
}

func TestCollectionService_StampsTimestamps(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))

	req := collection.SavedRequest{
		Name:   "get-pikachu",
		Method: "GET",
		URL:    "https://pokeapi.co/api/v2/pokemon/pikachu",
	}
	if err := svc.SaveRequest("pokemon", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}

	c, err := svc.Get("pokemon")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !c.Created.Equal(clockT1) || !c.Updated.Equal(clockT1) {
		t.Errorf("collection stamps = %v/%v, want both %v", c.Created, c.Updated, clockT1)
	}
	got, ok := c.Find("get-pikachu")
	if !ok {
		t.Fatal("request not found")
	}
	if !got.Updated.Equal(clockT1) {
		t.Errorf("request Updated = %v, want %v", got.Updated, clockT1)
	}
	if !got.Created.Equal(clockT1) {
		t.Errorf("new request Created = %v, want %v", got.Created, clockT1)
	}
}

func TestCollectionService_UpsertPreservesCreated(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "get-pikachu", Method: "GET", URL: "u1"}
	if err := svc.SaveRequest("pokemon", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}

	// Advance the clock and replace the request.
	svc.now = fixedClock(clockT2)
	req2 := collection.SavedRequest{Name: "get-pikachu", Method: "POST", URL: "u2"}
	if err := svc.SaveRequest("pokemon", req2); err != nil {
		t.Fatalf("SaveRequest() upsert error = %v", err)
	}

	c, err := svc.Get("pokemon")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !c.Created.Equal(clockT1) {
		t.Errorf("collection Created changed on upsert: %v, want %v", c.Created, clockT1)
	}
	if !c.Updated.Equal(clockT2) {
		t.Errorf("collection Updated = %v, want %v", c.Updated, clockT2)
	}
	got, _ := c.Find("get-pikachu")
	if !got.Created.Equal(clockT1) {
		t.Errorf("request Created not preserved: %v, want %v", got.Created, clockT1)
	}
	if !got.Updated.Equal(clockT2) || got.Method != "POST" {
		t.Errorf("request not replaced: updated=%v method=%s", got.Updated, got.Method)
	}
}

func TestCollectionService_SaveRequestIgnoresClientCreatedForNewRequest(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "r", Method: "GET", URL: "u", Created: clockT2.AddDate(1, 0, 0)}
	if err := svc.SaveRequest("api", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}
	c, _ := svc.Get("api")
	got, _ := c.Find("r")
	if !got.Created.Equal(clockT1) {
		t.Errorf("Created = %v, want service clock %v", got.Created, clockT1)
	}
}

func TestCollectionService_SaveRequestKeepsZeroCreatedOfOldRequest(t *testing.T) {
	// A request stored before Created was recorded stays loadable and is not
	// given a made-up creation time when it is saved again.
	storage := collection.NewFileStorage(filepath.Join(t.TempDir(), "collections"))
	old := &collection.Collection{
		Name:     "legacy",
		Created:  clockT1,
		Updated:  clockT1,
		Requests: []collection.SavedRequest{{Name: "r", Method: "GET", URL: "u1"}},
	}
	if err := storage.Save(old); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	svc := NewCollectionService(storage, fixedClock(clockT2))
	if err := svc.SaveRequest("legacy", collection.SavedRequest{Name: "r", Method: "GET", URL: "u2"}); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}
	c, _ := svc.Get("legacy")
	got, _ := c.Find("r")
	if !got.Created.IsZero() || !got.Updated.Equal(clockT2) || got.URL != "u2" {
		t.Errorf("request = created %v updated %v url %s, want zero/%v/u2", got.Created, got.Updated, got.URL, clockT2)
	}
}

func TestCollectionService_ImportFillsMissingTimestamps(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT2))
	data := `{"name":"shared","requests":[
		{"name":"old","method":"GET","url":"u","created":"0001-01-01T00:00:00Z","updated":"0001-01-01T00:00:00Z"},
		{"name":"dated","method":"GET","url":"u","created":"2026-01-02T03:04:05Z","updated":"2026-01-02T03:04:05Z"}]}`
	if err := svc.Import(data); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	c, err := svc.Get("shared")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !c.Created.Equal(clockT2) || !c.Updated.Equal(clockT2) {
		t.Errorf("collection stamps = %v/%v, want both %v", c.Created, c.Updated, clockT2)
	}
	old, _ := c.Find("old")
	if !old.Created.Equal(clockT2) || !old.Updated.Equal(clockT2) {
		t.Errorf("old request stamps = %v/%v, want both %v", old.Created, old.Updated, clockT2)
	}
	dated, _ := c.Find("dated")
	if !dated.Created.Equal(clockT1) || !dated.Updated.Equal(clockT1) {
		t.Errorf("dated request stamps = %v/%v, want both %v kept", dated.Created, dated.Updated, clockT1)
	}
}

func TestCollectionService_ModifySharedByWriters(t *testing.T) {
	// SaveRequest and the OpenAPI importer must share one load-or-create (Modify)
	// path, so a collection created through one writer is never
	// re-created (or its Created reset) by the other.
	svc := newCollectionService(t, fixedClock(clockT1))
	importer := NewOpenAPIImporter(svc, fixedClock(clockT1))

	// Writer 1: the importer creates the collection.
	if _, err := importer.Import(petstoreSpec, "pokemon"); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	c, err := svc.Get("pokemon")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !c.Created.Equal(clockT1) {
		t.Fatalf("Created = %v, want %v", c.Created, clockT1)
	}

	// Writer 2: SaveRequest must load the existing collection.
	svc.now = fixedClock(clockT2)
	if err := svc.SaveRequest("pokemon", collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}
	c, err = svc.Get("pokemon")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !c.Created.Equal(clockT1) {
		t.Errorf("SaveRequest re-created collection: Created = %v, want %v", c.Created, clockT1)
	}
	if !c.Updated.Equal(clockT2) {
		t.Errorf("Updated = %v, want %v", c.Updated, clockT2)
	}
	if len(c.Requests) != 3 {
		t.Errorf("requests = %d, want 3 (2 imported + 1 saved)", len(c.Requests))
	}
}

func TestCollectionService_Validation(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}

	if err := svc.SaveRequest("", req); err == nil || !strings.Contains(err.Error(), "collection name is required") {
		t.Errorf("empty collection name error = %v", err)
	}
	if err := svc.SaveRequest("pokemon", collection.SavedRequest{}); err == nil || !strings.Contains(err.Error(), "request name is required") {
		t.Errorf("empty request name error = %v", err)
	}
	if err := svc.DeleteRequest("missing", "r1"); err == nil {
		t.Error("DeleteRequest() on missing collection should error")
	}
	if err := svc.DeleteCollection("missing"); err == nil {
		t.Error("DeleteCollection() on missing collection should error")
	}
}

func TestCollectionService_DeleteRequest(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}
	req2 := collection.SavedRequest{Name: "r2", Method: "GET", URL: "u2"}
	if err := svc.SaveRequest("pokemon", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}
	if err := svc.SaveRequest("pokemon", req2); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}

	if err := svc.DeleteRequest("pokemon", "r1"); err != nil {
		t.Fatalf("DeleteRequest() error = %v", err)
	}
	c, _ := svc.Get("pokemon")
	if _, ok := c.Find("r1"); ok {
		t.Error("r1 should be deleted")
	}
	if !c.Updated.Equal(clockT1) {
		t.Errorf("Updated after delete = %v, want %v", c.Updated, clockT1)
	}
	if err := svc.DeleteRequest("pokemon", "nope"); err == nil || !strings.Contains(err.Error(), `request "nope" not found`) {
		t.Errorf("DeleteRequest() missing error = %v", err)
	}
}

func TestCollectionService_ExportImport(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}
	if err := svc.SaveRequest("pokemon", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}

	exported, err := svc.Export("pokemon")
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if err := svc.DeleteCollection("pokemon"); err != nil {
		t.Fatalf("DeleteCollection() error = %v", err)
	}
	if err := svc.Import(exported); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	c, err := svc.Get("pokemon")
	if err != nil {
		t.Fatalf("Get() after import error = %v", err)
	}
	if len(c.Requests) != 1 {
		t.Errorf("requests after import = %d, want 1", len(c.Requests))
	}
	if !c.Created.Equal(clockT1) {
		t.Errorf("Created after import = %v, want %v", c.Created, clockT1)
	}
	if err := svc.Import("{bad json"); err == nil {
		t.Error("Import() of invalid JSON should error")
	}
	if err := svc.Import(`{"requests": []}`); err == nil {
		t.Error("Import() without name should error")
	}
}

func TestCollectionService_StorageErrors(t *testing.T) {
	boom := errors.New("disk on fire")
	svc := NewCollectionService(&failingCollectionStorage{err: boom}, fixedClock(clockT1))

	if err := svc.SaveRequest("pokemon", collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}); !errors.Is(err, boom) {
		t.Errorf("SaveRequest() error = %v, want %v", err, boom)
	}
	if _, err := svc.Get("pokemon"); !errors.Is(err, boom) {
		t.Errorf("Get() error = %v, want %v", err, boom)
	}
	if _, err := svc.List(); !errors.Is(err, boom) {
		t.Errorf("List() error = %v, want %v", err, boom)
	}
	if err := svc.DeleteCollection("pokemon"); !errors.Is(err, boom) {
		t.Errorf("DeleteCollection() error = %v, want %v", err, boom)
	}
	if err := svc.Import(`{"name": "x"}`); !errors.Is(err, boom) {
		t.Errorf("Import() error = %v, want %v", err, boom)
	}
}

// Wails runs bound calls concurrently; every request saved concurrently into
// one collection must survive, also through separate service/storage
// instances that share a directory.
func TestCollectionService_ConcurrentSaveRequestKeepsAll(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "collections")
	const n = 40

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc := NewCollectionService(collection.NewFileStorage(dir), fixedClock(clockT1))
			errs <- svc.SaveRequest("pokemon", collection.SavedRequest{
				Name: fmt.Sprintf("r%02d", i), Method: "GET", URL: "u",
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("SaveRequest() error = %v", err)
		}
	}

	c, err := NewCollectionService(collection.NewFileStorage(dir), fixedClock(clockT1)).Get("pokemon")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(c.Requests) != n {
		t.Errorf("requests = %d, want %d", len(c.Requests), n)
	}
}

func TestCollectionService_ConcurrentSaveAndDelete(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	for i := 0; i < 10; i++ {
		if err := svc.SaveRequest("pokemon", collection.SavedRequest{Name: fmt.Sprintf("old%d", i), Method: "GET", URL: "u"}); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := svc.DeleteRequest("pokemon", fmt.Sprintf("old%d", i)); err != nil {
				t.Errorf("DeleteRequest() error = %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := svc.SaveRequest("pokemon", collection.SavedRequest{Name: fmt.Sprintf("new%d", i), Method: "GET", URL: "u"}); err != nil {
				t.Errorf("SaveRequest() error = %v", err)
			}
		}()
	}
	wg.Wait()
	c, err := svc.Get("pokemon")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Requests) != 10 {
		t.Errorf("requests = %d, want 10 (all old deleted, all new kept)", len(c.Requests))
	}
	for _, r := range c.Requests {
		if !strings.HasPrefix(r.Name, "new") {
			t.Errorf("unexpected leftover request %q", r.Name)
		}
	}
}

func TestCollectionService_RejectsCollidingNames(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{Name: "r1", Method: "GET", URL: "u"}

	if err := svc.SaveRequest("a/b", req); !errors.Is(err, jsonstore.ErrInvalidName) {
		t.Errorf(`SaveRequest("a/b") error = %v, want ErrInvalidName`, err)
	}
	if err := svc.SaveRequest("dev", req); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveRequest("Dev", req); !errors.Is(err, jsonstore.ErrNameConflict) {
		t.Errorf(`SaveRequest("Dev") error = %v, want ErrNameConflict`, err)
	}
	if err := svc.Import(`{"name": "a:b"}`); !errors.Is(err, jsonstore.ErrInvalidName) {
		t.Errorf("Import() with unsafe name error = %v, want ErrInvalidName", err)
	}
	if names, _ := svc.List(); len(names) != 1 || names[0] != "dev" {
		t.Errorf("List() = %v, want [dev]", names)
	}
}

func TestCollectionService_SavedRequestKeepsFullStateThroughExportImport(t *testing.T) {
	svc := newCollectionService(t, fixedClock(clockT1))
	req := collection.SavedRequest{
		Name:        "upload",
		Method:      "POST",
		URL:         "https://e.com/up",
		BodyFormat:  "multipart",
		FormFields:  []collection.SavedFormField{{Key: "avatar", Type: "file", FileName: "a.png", ContentType: "image/png"}},
		TimeoutSec:  45,
		SessionName: "s",
		Environment: "dev",
		Assertions:  []collection.SavedAssertion{{Kind: "status_equals", Target: "200"}},
		Auth:        &collection.SavedAuth{Type: "bearer"},
	}
	if err := svc.SaveRequest("api", req); err != nil {
		t.Fatalf("SaveRequest() error = %v", err)
	}

	exported, err := svc.Export("api")
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if err := svc.DeleteCollection("api"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Import(exported); err != nil {
		t.Fatalf("Import() error = %v", err)
	}
	c, err := svc.Get("api")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := c.Find("upload")
	req.Created, req.Updated = got.Created, got.Updated
	if !reflect.DeepEqual(got, req) {
		t.Errorf("after export/import =\n  %+v\nwant\n  %+v", got, req)
	}
}
