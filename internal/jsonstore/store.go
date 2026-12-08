// Package jsonstore provides a generic JSON file store with atomic writes,
// sentinel errors, and shared name sanitization. It backs both collection and
// environment persistence.
package jsonstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ErrNotFound is the sentinel error for missing stored objects. Wrap it with
// %w and test with errors.Is.
var ErrNotFound = errors.New("not found")

// ErrInvalidName is wrapped by errors for names that cannot be stored without
// being altered by SanitizeName (or that are empty, reserved or too long).
var ErrInvalidName = errors.New("invalid name")

// ErrNameConflict is wrapped by errors for names that differ from an
// existing entry only by case, which would silently share a file on
// case-insensitive file systems.
var ErrNameConflict = errors.New("name conflict")

// MaxNameLength is the maximum length of a stored name in bytes. It keeps
// "<name>.json" and the temp file name well under common 255-byte limits.
const MaxNameLength = 128

// Store persists typed objects as JSON files in a single directory.
type Store[T any] struct {
	dir  string
	kind string // noun for error messages, e.g. "collection"
}

// New creates a store rooted at dir. kind is used in error messages.
func New[T any](dir, kind string) *Store[T] {
	return &Store[T]{dir: dir, kind: kind}
}

// Dir returns the storage directory.
func (s *Store[T]) Dir() string {
	return s.dir
}

// Load loads the object stored under name. It wraps ErrNotFound when the file
// does not exist.
func (s *Store[T]) Load(name string) (*T, error) {
	filename := s.path(name)

	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%s %q: %w", s.kind, name, ErrNotFound)
		}
		return nil, fmt.Errorf("failed to open %s file: %w", s.kind, err)
	}
	defer func() { _ = file.Close() }() // read-only: a close error cannot matter

	var obj T
	if err := json.NewDecoder(file).Decode(&obj); err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", s.kind, err)
	}
	return &obj, nil
}

// Save writes obj under name atomically (unique temp file in the same
// directory + fsync + rename). Files are created with 0600 and the directory
// with 0700. Writers to the same directory are serialized process-wide.
func (s *Store[T]) Save(name string, obj *T) error {
	unlock := s.lock()
	defer unlock()
	if err := s.checkWritable(name); err != nil {
		return err
	}
	return s.write(name, obj)
}

// Update performs a serialized read-modify-write of the object stored under
// name. fn receives the current object, or nil when none exists yet, and
// returns the object to store. Returning a nil object leaves the store
// untouched; returning an error aborts without writing. A stored file that
// cannot be decoded is reported as an error rather than treated as missing.
//
// The lock is held process-wide per directory, so concurrent Updates through
// separate Store instances on the same directory never lose each other's
// changes. fn must not call back into the store.
func (s *Store[T]) Update(name string, fn func(*T) (*T, error)) error {
	unlock := s.lock()
	defer unlock()
	if err := s.checkWritable(name); err != nil {
		return err
	}

	cur, err := s.Load(name)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		cur = nil
	}
	next, err := fn(cur)
	if err != nil {
		return err
	}
	if next == nil {
		return nil
	}
	return s.write(name, next)
}

// checkWritable rejects names that must not be written: invalid names, and
// new names that differ only by case from an existing entry. Existing files
// (including ones written before validation existed) stay loadable, and a
// name that exactly matches an existing entry may always be rewritten. The
// caller must hold the directory lock.
func (s *Store[T]) checkWritable(name string) error {
	if err := ValidateName(name); err != nil {
		return fmt.Errorf("%s name %q: %w", s.kind, name, err)
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to list %ss: %w", s.kind, err)
	}
	conflict := ""
	for _, entry := range entries {
		base, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || entry.IsDir() {
			continue
		}
		if base == name {
			return nil
		}
		if conflict == "" && strings.EqualFold(base, name) {
			conflict = base
		}
	}
	if conflict != "" {
		return fmt.Errorf("%s name %q: %w: existing %s %q differs only by case", s.kind, name, ErrNameConflict, s.kind, conflict)
	}
	return nil
}

// write encodes obj to a unique temp file next to the target and renames it
// into place. The caller must hold the directory lock.
func (s *Store[T]) write(name string, obj *T) error {
	if err := s.ensureDir(); err != nil {
		return err
	}

	filename := s.path(name)
	file, err := os.CreateTemp(s.dir, "."+filepath.Base(filename)+".*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create %s file: %w", s.kind, err)
	}
	tmpFile := file.Name()
	// abandon drops the temp file after a failure; its own errors cannot
	// improve on the failure being reported.
	abandon := func() {
		_ = file.Close()
		_ = os.Remove(tmpFile)
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(obj); err != nil {
		abandon()
		return fmt.Errorf("failed to encode %s: %w", s.kind, err)
	}
	if err := file.Sync(); err != nil {
		abandon()
		return fmt.Errorf("failed to sync %s file: %w", s.kind, err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to close %s file: %w", s.kind, err)
	}

	if err := os.Rename(tmpFile, filename); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to save %s file: %w", s.kind, err)
	}
	return nil
}

// dirLocks holds one mutex per absolute store directory. Mutexes are never
// removed: the set of store directories in a process is tiny and fixed.
var dirLocks sync.Map // absolute dir -> *sync.Mutex

// lock acquires the process-wide mutex for the store directory and returns
// its release function. Keying by directory (not by Store instance) makes
// every Store and FileStorage that points at the same directory share it.
func (s *Store[T]) lock() func() {
	key := s.dir
	if abs, err := filepath.Abs(s.dir); err == nil {
		key = abs
	}
	mu, _ := dirLocks.LoadOrStore(key, new(sync.Mutex))
	m := mu.(*sync.Mutex)
	m.Lock()
	return m.Unlock
}

// Delete removes the file stored under name. It wraps ErrNotFound when the
// file does not exist.
func (s *Store[T]) Delete(name string) error {
	unlock := s.lock()
	defer unlock()

	filename := s.path(name)
	if err := os.Remove(filename); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s %q: %w", s.kind, name, ErrNotFound)
		}
		return fmt.Errorf("failed to delete %s: %w", s.kind, err)
	}
	return nil
}

// List returns the base names of all stored objects, in directory order.
func (s *Store[T]) List() ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("failed to list %ss: %w", s.kind, err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".json") {
			names = append(names, strings.TrimSuffix(name, ".json"))
		}
	}
	return names, nil
}

// path returns the full path for an object file. Writes validate names first
// (see ValidateName), so colliding names cannot be created; Load and Delete
// still sanitize so that files written before validation existed stay
// reachable.
func (s *Store[T]) path(name string) string {
	return filepath.Join(s.dir, SanitizeName(name)+".json")
}

// ensureDir ensures the storage directory exists.
func (s *Store[T]) ensureDir() error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return fmt.Errorf("failed to create %s directory: %w", s.kind, err)
	}
	return nil
}

// ValidateName reports whether name can be stored as-is. It rejects names
// that SanitizeName would change (so distinct names never collapse onto one
// file), empty, "." and ".." names, control characters and names longer than
// MaxNameLength bytes. The returned error wraps ErrInvalidName.
func ValidateName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: must not be empty", ErrInvalidName)
	case name == "." || name == "..":
		return fmt.Errorf("%w: %q is reserved", ErrInvalidName, name)
	case len(name) > MaxNameLength:
		return fmt.Errorf("%w: longer than %d bytes", ErrInvalidName, MaxNameLength)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: must not contain control characters", ErrInvalidName)
		}
	}
	if SanitizeName(name) != name {
		return fmt.Errorf(`%w: must not contain any of / \ .. ~ : * ? " < > |`, ErrInvalidName)
	}
	return nil
}

// SanitizeName removes path separators and dangerous characters from names.
func SanitizeName(name string) string {
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		"..", "_",
		"~", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	return replacer.Replace(name)
}

// IsNotFound reports whether err is (or wraps) ErrNotFound or is an
// os.IsNotExist error.
func IsNotFound(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrNotFound) || os.IsNotExist(err)
}
