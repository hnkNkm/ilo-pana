package session

import (
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"ilo-pana/internal/jsonstore"
)

// Manager handles session lifecycle, cookie recording and persistence.
//
// A Manager keeps track of what it changed (cookies via the recording jar,
// headers via SetHeader) and Save merges those changes into whatever is on
// disk at that moment. Concurrent Managers on one session therefore don't
// overwrite each other's cookies, and a request that sets no cookies leaves
// stored cookies untouched.
type Manager struct {
	mu            sync.Mutex
	name          string
	storage       Storage
	jar           *recordingJar
	headers       map[string]string
	headerChanges map[string]string
	replace       bool // next Save replaces the stored session instead of merging
	now           func() time.Time
}

// NewManager creates a session manager for the named session.
//
//   - Missing session: it is created (empty) and written by the first Save.
//   - opts.Reset: any stored session is ignored and replaced by the first Save.
//   - Unreadable or corrupt session file: an error, and the file is left
//     untouched so nothing is lost; the error suggests --session-new.
func NewManager(name string, opts *Options) (*Manager, error) {
	return newManagerWithClock(name, opts, time.Now)
}

// newManagerWithClock is NewManager with an injectable clock (used for cookie
// expiry and timestamps; tests pass a fixed one).
func newManagerWithClock(name string, opts *Options, now func() time.Time) (*Manager, error) {
	if opts == nil {
		opts = &Options{}
	}
	if err := jsonstore.ValidateName(name); err != nil {
		return nil, fmt.Errorf("session name %q: %w", name, err)
	}

	m := &Manager{
		name:          name,
		storage:       NewFileStorage(opts.Dir),
		headers:       make(map[string]string),
		headerChanges: make(map[string]string),
		replace:       opts.Reset,
		now:           now,
	}
	jar, err := newRecordingJar(now)
	if err != nil {
		return nil, fmt.Errorf("failed to create cookie jar: %w", err)
	}
	m.jar = jar

	if opts.Reset {
		return m, nil
	}
	stored, err := m.storage.Load(name)
	switch {
	case err == nil:
		m.jar.restore(stored.Cookies)
		for k, v := range stored.Headers {
			m.headers[k] = v
		}
	case IsNotExist(err):
		// Auto-created on first Save.
	default:
		return nil, fmt.Errorf("session %q is corrupt or unreadable: %w (use --session-new to reset it)", name, err)
	}
	return m, nil
}

// GetCookieJar returns the cookie jar to install in the HTTP client. It
// records every cookie change, including those from redirect hops.
func (m *Manager) GetCookieJar() http.CookieJar {
	return m.jar
}

// SetHeader sets a custom header for the session and marks it for saving.
func (m *Manager) SetHeader(key, value string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.headers[key] = value
	m.headerChanges[key] = value
}

// ApplyToRequest applies stored session headers to an HTTP request. Headers
// already present on the request win. Cookies are handled by the jar.
func (m *Manager) ApplyToRequest(req *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, value := range m.headers {
		if req.Header.Get(key) == "" {
			req.Header.Set(key, value)
		}
	}
}

// Save persists the changes made through this Manager, merged into the
// current on-disk session (or replacing it after a Reset). Expired cookies
// are pruned. When nothing changed and the session already exists, the file
// is not rewritten.
func (m *Manager) Save() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cookieChanges := m.jar.takeChanges()
	headerChanges := m.headerChanges
	m.headerChanges = make(map[string]string)

	now := m.now()
	build := func(cur *Session) *Session {
		return m.merge(cur, cookieChanges, headerChanges, now)
	}

	var err error
	if m.replace {
		err = m.storage.Save(m.name, build(nil))
	} else {
		err = m.storage.Update(m.name, func(cur *Session) (*Session, error) {
			return build(cur), nil
		})
	}
	if err != nil {
		m.jar.requeueChanges(cookieChanges)
		for k, v := range headerChanges {
			if _, newer := m.headerChanges[k]; !newer {
				m.headerChanges[k] = v
			}
		}
		return err
	}
	m.replace = false
	return nil
}

// merge applies the recorded changes to cur (nil = new session) and returns
// the session to store, or nil when cur needs no rewrite.
func (m *Manager) merge(cur *Session, cookieChanges map[cookieKey]*SerializedCookie, headerChanges map[string]string, now time.Time) *Session {
	s := cur
	dirty := false
	if s == nil {
		s = &Session{Created: now}
		dirty = true
	}
	if s.Version == "" {
		s.Version = FormatVersion
		dirty = true
	}
	if s.Name == "" {
		s.Name = m.name
		dirty = true
	}

	cookies := make(map[cookieKey]*SerializedCookie, len(s.Cookies)+len(cookieChanges))
	for _, sc := range s.Cookies {
		if isExpired(sc, now) {
			dirty = true
			continue
		}
		cookies[keyOf(sc)] = sc
	}
	for k, sc := range cookieChanges {
		dirty = true
		if sc == nil {
			delete(cookies, k)
		} else {
			cookies[k] = sc
		}
	}
	if len(headerChanges) > 0 {
		dirty = true
		if s.Headers == nil {
			s.Headers = make(map[string]string, len(headerChanges))
		}
		for k, v := range headerChanges {
			s.Headers[k] = v
		}
	}
	if !dirty {
		return nil
	}

	s.Cookies = s.Cookies[:0:0]
	for _, sc := range cookies {
		s.Cookies = append(s.Cookies, sc)
	}
	sort.Slice(s.Cookies, func(i, j int) bool {
		a, b := s.Cookies[i], s.Cookies[j]
		if a.Domain != b.Domain {
			return a.Domain < b.Domain
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Name < b.Name
	})
	s.Updated = now
	return s
}
