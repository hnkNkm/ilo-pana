package jsonstore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type item struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

func newTestStore(t *testing.T) *Store[item] {
	t.Helper()
	return New[item](filepath.Join(t.TempDir(), "store"), "item")
}

func TestRoundTrip(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save("one", &item{Name: "one", Value: 1}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := s.Load("one")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Value != 1 {
		t.Errorf("Value = %d, want 1", loaded.Value)
	}

	names, err := s.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(names) != 1 || names[0] != "one" {
		t.Errorf("List = %v, want [one]", names)
	}
}

func TestErrNotFoundWrapped(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Load("missing")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Load error %v does not wrap ErrNotFound", err)
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}

	if err := s.Delete("missing"); !IsNotFound(err) {
		t.Errorf("Delete error = %v, want not-found", err)
	}
	if err := s.Delete("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete error %v does not wrap ErrNotFound", err)
	}
}

func TestAtomicWriteAndFileModes(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save("one", &item{Name: "one"}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	entries, err := os.ReadDir(s.Dir())
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file %q left behind after Save", e.Name())
		}
		if e.Name() != "one.json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			t.Fatalf("Info failed: %v", err)
		}
		if got := info.Mode().Perm(); got != 0600 {
			t.Errorf("file mode = %o, want 0600", got)
		}
	}

	dirInfo, err := os.Stat(s.Dir())
	if err != nil {
		t.Fatalf("Stat dir failed: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0700 {
		t.Errorf("dir mode = %o, want 0700", got)
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"plain":    "plain",
		"a/b:c":    "a_b_c",
		"a..b":     "a_b",
		`we"ird*?`: "we_ird__",
		"~tilde":   "_tilde",
	}
	for in, want := range cases {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSaveOverwrites(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save("one", &item{Name: "one", Value: 1}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if err := s.Save("one", &item{Name: "one", Value: 2}); err != nil {
		t.Fatalf("second Save failed: %v", err)
	}
	loaded, err := s.Load("one")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Value != 2 {
		t.Errorf("Value = %d, want 2 (overwrite)", loaded.Value)
	}
}

func TestUpdate_CreatesFromNilAndPersists(t *testing.T) {
	s := newTestStore(t)
	err := s.Update("one", func(cur *item) (*item, error) {
		if cur != nil {
			t.Errorf("cur = %+v, want nil for a missing object", cur)
		}
		return &item{Name: "one", Value: 1}, nil
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	loaded, err := s.Load("one")
	if err != nil || loaded.Value != 1 {
		t.Fatalf("Load = %+v, %v; want Value 1", loaded, err)
	}
}

func TestUpdate_ErrorAndNilLeaveStoreUntouched(t *testing.T) {
	s := newTestStore(t)
	if err := s.Save("one", &item{Name: "one", Value: 1}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	boom := errors.New("boom")
	if err := s.Update("one", func(*item) (*item, error) { return &item{Value: 99}, boom }); !errors.Is(err, boom) {
		t.Fatalf("Update error = %v, want boom", err)
	}
	if err := s.Update("one", func(*item) (*item, error) { return nil, nil }); err != nil {
		t.Fatalf("Update(nil) error = %v", err)
	}
	loaded, _ := s.Load("one")
	if loaded.Value != 1 {
		t.Errorf("Value = %d, want 1 (untouched)", loaded.Value)
	}
}

func TestUpdate_CorruptFileIsAnError(t *testing.T) {
	s := newTestStore(t)
	if err := os.MkdirAll(s.Dir(), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir(), "one.json")
	if err := os.WriteFile(path, []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	err := s.Update("one", func(*item) (*item, error) { called = true; return &item{}, nil })
	if err == nil || called {
		t.Fatalf("Update on corrupt file: err = %v, fn called = %v; want error and no call", err, called)
	}
	if IsNotFound(err) {
		t.Errorf("corrupt file must not look like not-found: %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "{not json" {
		t.Errorf("corrupt file was modified: %q", data)
	}
}

// Many goroutines doing read-modify-write through independent Store
// instances on one directory must not lose updates or hit partial files.
func TestUpdate_ConcurrentAcrossInstances(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	type counter struct{ N int }
	const workers, perWorker = 8, 10

	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := New[counter](dir, "counter") // fresh instance per goroutine
			for i := 0; i < perWorker; i++ {
				errs <- s.Update("c", func(cur *counter) (*counter, error) {
					if cur == nil {
						cur = &counter{}
					}
					cur.N++
					return cur, nil
				})
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Update failed: %v", err)
		}
	}

	got, err := New[counter](dir, "counter").Load("c")
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.N != workers*perWorker {
		t.Errorf("N = %d, want %d (lost updates)", got.N, workers*perWorker)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temp file %q left behind", e.Name())
		}
	}
}

func TestListMissingDirDoesNotCreateIt(t *testing.T) {
	s := newTestStore(t)
	names, err := s.List()
	if err != nil || len(names) != 0 {
		t.Fatalf("List = %v, %v; want empty, nil", names, err)
	}
	if _, err := os.Stat(s.Dir()); !os.IsNotExist(err) {
		t.Errorf("List created the directory (stat err = %v)", err)
	}
}
