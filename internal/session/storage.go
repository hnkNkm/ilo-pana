package session

import (
	"os"
	"path/filepath"
	"time"

	"ilo-pana/internal/jsonstore"
)

// Storage defines the interface for session persistence
type Storage interface {
	Load(name string) (*Session, error)
	Save(name string, session *Session) error
	// Update atomically read-modify-writes the session stored under name.
	// fn receives nil when it does not exist yet; see jsonstore.Store.Update.
	Update(name string, fn func(*Session) (*Session, error)) error
	Delete(name string) error
	List() ([]string, error)
}

// FileStorage implements file-based session storage on top of jsonstore, so
// sessions share its atomic writes, locking, file modes and name rules.
type FileStorage struct {
	store *jsonstore.Store[Session]
}

// NewFileStorage creates a new file-based storage backend. If dir is empty,
// the default directory (~/.ilo-pana/sessions) is used.
func NewFileStorage(dir string) *FileStorage {
	if dir == "" {
		dir = defaultSessionDir()
	}
	return &FileStorage{store: jsonstore.New[Session](dir, "session")}
}

// defaultSessionDir returns the default session directory
func defaultSessionDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		// Fallback to current directory
		return ".ilo-pana/sessions"
	}
	return filepath.Join(home, ".ilo-pana", "sessions")
}

// Dir returns the storage directory.
func (fs *FileStorage) Dir() string {
	return fs.store.Dir()
}

// Load loads a session from file. A missing session wraps
// jsonstore.ErrNotFound (see IsNotExist).
func (fs *FileStorage) Load(name string) (*Session, error) {
	return fs.store.Load(name)
}

// Save writes a session to file.
func (fs *FileStorage) Save(name string, session *Session) error {
	return fs.store.Save(name, session)
}

// Update performs a serialized read-modify-write of the named session.
func (fs *FileStorage) Update(name string, fn func(*Session) (*Session, error)) error {
	return fs.store.Update(name, fn)
}

// Delete removes a session file.
func (fs *FileStorage) Delete(name string) error {
	return fs.store.Delete(name)
}

// List returns all available session names. It does not create the session
// directory.
func (fs *FileStorage) List() ([]string, error) {
	return fs.store.List()
}

// IsNotExist returns true if the error indicates a session doesn't exist.
func IsNotExist(err error) bool {
	return jsonstore.IsNotFound(err)
}

// LoadVariables returns the variables stored in the named session. A missing
// session has none.
func LoadVariables(dir, name string) (map[string]string, error) {
	sess, err := NewFileStorage(dir).Load(name)
	if err != nil {
		if IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return sess.Variables, nil
}

// SetVariables stores variables in the named session (creating it when it
// does not exist yet), overwriting variables of the same name and keeping
// the rest of the session (cookies, headers, other variables) untouched.
func SetVariables(dir, name string, vars map[string]string) error {
	if len(vars) == 0 {
		return nil
	}
	return NewFileStorage(dir).Update(name, func(cur *Session) (*Session, error) {
		now := time.Now()
		if cur == nil {
			cur = &Session{Version: FormatVersion, Name: name, Created: now}
		}
		if cur.Variables == nil {
			cur.Variables = make(map[string]string, len(vars))
		}
		for k, v := range vars {
			cur.Variables[k] = v
		}
		cur.Updated = now
		return cur, nil
	})
}
