package session

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/jsonstore"
)

// t0 is the fixed clock of most tests. It lies in the future of the real
// clock because the standard cookiejar underneath always uses real time and
// would drop cookies it considers already expired.
var t0 = time.Date(2099, 3, 4, 5, 6, 7, 0, time.UTC)

func sessionsDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "sessions")
}

// newManager creates a Manager with a fixed clock.
func newManager(t *testing.T, dir, name string, reset bool) *Manager {
	t.Helper()
	m, err := newManagerWithClock(name, &Options{Dir: dir, Reset: reset}, func() time.Time { return t0 })
	if err != nil {
		t.Fatalf("NewManager(%q) error = %v", name, err)
	}
	return m
}

func mustSave(t *testing.T, m *Manager) {
	t.Helper()
	if err := m.Save(); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
}

func loadSession(t *testing.T, dir, name string) *Session {
	t.Helper()
	s, err := NewFileStorage(dir).Load(name)
	if err != nil {
		t.Fatalf("Load(%q) error = %v", name, err)
	}
	return s
}

func cookieMap(s *Session) map[string]*SerializedCookie {
	m := make(map[string]*SerializedCookie)
	for _, c := range s.Cookies {
		m[c.Name] = c
	}
	return m
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func cookieNames(cs []*http.Cookie) []string {
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

// get performs a GET through a client using the manager's jar and returns the
// Cookie header the server saw.
func get(t *testing.T, m *Manager, rawURL string) {
	t.Helper()
	client := &http.Client{Jar: m.GetCookieJar()}
	resp, err := client.Get(rawURL)
	if err != nil {
		t.Fatalf("GET %s error = %v", rawURL, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCookiesSurviveRequestsThatSetNoCookies(t *testing.T) {
	var seenCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc123", Path: "/"})
		default:
			seenCookie = r.Header.Get("Cookie")
		}
	}))
	defer srv.Close()
	dir := sessionsDir(t)

	// Run 1: login sets the cookie.
	m1 := newManager(t, dir, "dev", false)
	get(t, m1, srv.URL+"/login")
	mustSave(t, m1)

	// Run 2: a request that sets no cookies must send the stored cookie
	// and must not wipe it from the file.
	m2 := newManager(t, dir, "dev", false)
	get(t, m2, srv.URL+"/whoami")
	if seenCookie != "sid=abc123" {
		t.Fatalf("server saw Cookie %q, want sid=abc123", seenCookie)
	}
	mustSave(t, m2)

	got := cookieMap(loadSession(t, dir, "dev"))
	if c := got["sid"]; c == nil || c.Value != "abc123" {
		t.Fatalf("stored cookies after second run = %+v, want sid=abc123", got)
	}

	// Run 3 still sees it.
	m3 := newManager(t, dir, "dev", false)
	seenCookie = ""
	get(t, m3, srv.URL+"/again")
	if seenCookie != "sid=abc123" {
		t.Errorf("third run saw Cookie %q, want sid=abc123", seenCookie)
	}
}

func TestRedirectHopCookiesAreRecorded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.SetCookie(w, &http.Cookie{Name: "hop", Value: "1", Path: "/"})
			http.Redirect(w, r, "/end", http.StatusFound)
		case "/end":
			reply(w, "done")
		}
	}))
	defer srv.Close()
	dir := sessionsDir(t)

	m := newManager(t, dir, "hops", false)
	get(t, m, srv.URL+"/start")
	mustSave(t, m)

	if c := cookieMap(loadSession(t, dir, "hops"))["hop"]; c == nil || c.Value != "1" {
		t.Fatalf("redirect-hop cookie not persisted: %+v", loadSession(t, dir, "hops").Cookies)
	}
}

func TestMaxAgeExpiryAndDeletion(t *testing.T) {
	dir := sessionsDir(t)
	u := mustURL(t, "http://example.com/app/page")

	m := newManager(t, dir, "ttl", false)
	jar := m.GetCookieJar()
	jar.SetCookies(u, []*http.Cookie{
		{Name: "keep", Value: "k"},
		{Name: "gone", Value: "g"},
		{Name: "gone2", Value: "g"},
		{Name: "gone3", Value: "g"},
	})
	mustSave(t, m)

	m2 := newManager(t, dir, "ttl", false)
	m2.GetCookieJar().SetCookies(u, []*http.Cookie{
		{Name: "timed", Value: "t", MaxAge: 3600},
		{Name: "gone", Value: "x", MaxAge: -1},                             // Max-Age=0 on the wire
		{Name: "gone2", Value: "x", MaxAge: -50},                           // negative
		{Name: "gone3", Value: "x", Expires: t0.Add(-time.Minute)},         // Expires in the past
		{Name: "never", Value: "x", MaxAge: -1},                            // deleting something unknown
		{Name: "abs", Value: "x", Expires: t0.Add(48 * time.Hour)},         // absolute expiry
		{Name: "both", Value: "x", MaxAge: 60, Expires: t0.Add(time.Hour)}, // Max-Age wins
	})
	mustSave(t, m2)

	got := cookieMap(loadSession(t, dir, "ttl"))
	for _, name := range []string{"gone", "gone2", "gone3", "never"} {
		if _, ok := got[name]; ok {
			t.Errorf("cookie %q should have been deleted, got %+v", name, got[name])
		}
	}
	if c := got["keep"]; c == nil || !c.Expires.IsZero() {
		t.Errorf("keep = %+v, want a session cookie", c)
	}
	if c := got["timed"]; c == nil || !c.Expires.Equal(t0.Add(time.Hour)) {
		t.Errorf("timed = %+v, want Expires %v (Max-Age=3600)", c, t0.Add(time.Hour))
	}
	if c := got["abs"]; c == nil || !c.Expires.Equal(t0.Add(48*time.Hour)) {
		t.Errorf("abs = %+v, want Expires %v", c, t0.Add(48*time.Hour))
	}
	if c := got["both"]; c == nil || !c.Expires.Equal(t0.Add(time.Minute)) {
		t.Errorf("both = %+v, want Expires %v (Max-Age wins)", c, t0.Add(time.Minute))
	}
	if c := got["keep"]; c != nil && c.Path != "/app" {
		t.Errorf("keep.Path = %q, want default path /app", c.Path)
	}
}

func TestExpiredCookiesArePrunedOnLoadAndSave(t *testing.T) {
	dir := sessionsDir(t)
	err := NewFileStorage(dir).Save("old", &Session{
		Version: FormatVersion, Name: "old", Created: t0, Updated: t0,
		Cookies: []*SerializedCookie{
			{Name: "stale", Value: "s", Domain: "example.com", Path: "/", HostOnly: true, Expires: t0.Add(-time.Hour)},
			{Name: "fresh", Value: "f", Domain: "example.com", Path: "/", HostOnly: true, Expires: t0.Add(time.Hour)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	m := newManager(t, dir, "old", false)
	if got := cookieNames(m.GetCookieJar().Cookies(mustURL(t, "http://example.com/"))); strings.Join(got, ",") != "fresh" {
		t.Fatalf("cookies after load = %v, want [fresh]", got)
	}
	m.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "new", Value: "n"}})
	mustSave(t, m)

	got := cookieMap(loadSession(t, dir, "old"))
	if _, ok := got["stale"]; ok || got["fresh"] == nil || got["new"] == nil {
		t.Errorf("stored cookies = %v, want fresh+new without stale", got)
	}
}

func TestHostOnlyScopeSurvivesReload(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "scope", false)
	jar := m.GetCookieJar()
	jar.SetCookies(mustURL(t, "https://example.com/"), []*http.Cookie{
		{Name: "hostonly", Value: "1"},
		{Name: "domainwide", Value: "2", Domain: "example.com"},
		{Name: "secure", Value: "3", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode},
	})
	mustSave(t, m)

	stored := cookieMap(loadSession(t, dir, "scope"))
	if !stored["hostonly"].HostOnly || stored["domainwide"].HostOnly {
		t.Fatalf("HostOnly flags = %v/%v, want true/false", stored["hostonly"].HostOnly, stored["domainwide"].HostOnly)
	}
	if c := stored["secure"]; !c.Secure || !c.HttpOnly || c.SameSite != "Lax" {
		t.Errorf("secure cookie flags lost: %+v", c)
	}

	m2 := newManager(t, dir, "scope", false)
	apex := cookieNames(m2.GetCookieJar().Cookies(mustURL(t, "https://example.com/")))
	sub := cookieNames(m2.GetCookieJar().Cookies(mustURL(t, "https://www.example.com/")))
	if strings.Join(apex, ",") != "domainwide,hostonly,secure" {
		t.Errorf("apex cookies = %v, want all three", apex)
	}
	if strings.Join(sub, ",") != "domainwide" {
		t.Errorf("subdomain cookies = %v, want only domainwide (host-only must not widen)", sub)
	}
}

func TestLegacyCookieOnIPStillRestores(t *testing.T) {
	// Older versions saved Domain=<request host> without a HostOnly flag.
	dir := sessionsDir(t)
	err := NewFileStorage(dir).Save("legacy", &Session{
		Name: "legacy",
		Cookies: []*SerializedCookie{
			{Name: "sid", Value: "v", Domain: "127.0.0.1", Path: "/"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := newManager(t, dir, "legacy", false)
	if got := cookieNames(m.GetCookieJar().Cookies(mustURL(t, "http://127.0.0.1:8080/x"))); len(got) != 1 {
		t.Errorf("legacy IP cookie not restored: %v", got)
	}
}

func TestResetReplacesExistingSession(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "dev", false)
	m.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "old", Value: "o"}})
	m.SetHeader("X-Old", "1")
	mustSave(t, m)

	r := newManager(t, dir, "dev", true)
	if got := r.GetCookieJar().Cookies(mustURL(t, "http://example.com/")); len(got) != 0 {
		t.Errorf("reset session still has cookies: %v", cookieNames(got))
	}
	req, _ := http.NewRequest("GET", "http://example.com/", nil)
	r.ApplyToRequest(req)
	if req.Header.Get("X-Old") != "" {
		t.Error("reset session still applies old headers")
	}
	r.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "new", Value: "n"}})
	mustSave(t, r)

	s := loadSession(t, dir, "dev")
	if _, ok := cookieMap(s)["old"]; ok || cookieMap(s)["new"] == nil || len(s.Headers) != 0 {
		t.Errorf("after reset+save: cookies=%v headers=%v, want only new cookie", cookieMap(s), s.Headers)
	}

	// A later plain run keeps the reset session's data (replace is one-shot).
	again := newManager(t, dir, "dev", false)
	again.SetHeader("X-Later", "2")
	mustSave(t, again)
	if s := loadSession(t, dir, "dev"); cookieMap(s)["new"] == nil || s.Headers["X-Later"] != "2" {
		t.Errorf("session after later run = %+v", s)
	}
}

func TestResetOverwritesCorruptFile(t *testing.T) {
	dir := sessionsDir(t)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dev.json"), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	m := newManager(t, dir, "dev", true)
	m.SetHeader("X-A", "1")
	mustSave(t, m)
	if s := loadSession(t, dir, "dev"); s.Headers["X-A"] != "1" {
		t.Errorf("headers after reset = %v", s.Headers)
	}
}

func TestMissingSessionIsAutoCreated(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "fresh", false)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("NewManager must not touch disk for a new session (stat err = %v)", err)
	}
	mustSave(t, m)

	s := loadSession(t, dir, "fresh")
	if s.Name != "fresh" || s.Version != FormatVersion || !s.Created.Equal(t0) || !s.Updated.Equal(t0) {
		t.Errorf("new session = %+v", s)
	}
	if info, err := os.Stat(filepath.Join(dir, "fresh.json")); err != nil || info.Mode().Perm() != 0600 {
		t.Errorf("file mode = %v, %v; want 0600", info, err)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0700 {
		t.Errorf("dir mode = %v, want 0700", info.Mode().Perm())
	}
}

func TestCorruptSessionIsAnErrorAndLeftUntouched(t *testing.T) {
	dir := sessionsDir(t)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "dev.json")
	if err := os.WriteFile(path, []byte(`{"cookies": [`), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := NewManager("dev", &Options{Dir: dir})
	if err == nil {
		t.Fatal("NewManager() on corrupt session = nil error")
	}
	if !strings.Contains(err.Error(), "--session-new") || IsNotExist(err) {
		t.Errorf("error = %v, want a non-not-found error suggesting --session-new", err)
	}
	if data, _ := os.ReadFile(path); string(data) != `{"cookies": [` {
		t.Errorf("corrupt file was modified: %q", data)
	}
}

func TestInvalidSessionNames(t *testing.T) {
	dir := sessionsDir(t)
	for _, name := range []string{"", "a/b", "../x", "a:b"} {
		if _, err := NewManager(name, &Options{Dir: dir}); !errors.Is(err, jsonstore.ErrInvalidName) {
			t.Errorf("NewManager(%q) error = %v, want ErrInvalidName", name, err)
		}
	}
}

func TestHeadersArePersistedAndApplied(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "h", false)
	m.SetHeader("X-Env", "dev")
	mustSave(t, m)

	m2 := newManager(t, dir, "h", false)
	req, _ := http.NewRequest("GET", "http://example.com/", nil)
	req.Header.Set("X-Explicit", "mine")
	m2.SetHeader("X-Explicit", "stored")
	m2.ApplyToRequest(req)
	if req.Header.Get("X-Env") != "dev" {
		t.Errorf("stored header not applied: %v", req.Header)
	}
	if req.Header.Get("X-Explicit") != "mine" {
		t.Errorf("explicit header overridden: %v", req.Header)
	}
}

// Managers created per request (the GUI does this) may run concurrently on
// one session: neither's cookies may be lost.
func TestConcurrentManagersMergeChanges(t *testing.T) {
	dir := sessionsDir(t)
	u := mustURL(t, "http://example.com/")

	a := newManager(t, dir, "shared", false)
	b := newManager(t, dir, "shared", false) // both loaded the same (empty) state
	a.GetCookieJar().SetCookies(u, []*http.Cookie{{Name: "a", Value: "1"}})
	b.GetCookieJar().SetCookies(u, []*http.Cookie{{Name: "b", Value: "2"}})
	mustSave(t, a)
	mustSave(t, b)

	got := cookieMap(loadSession(t, dir, "shared"))
	if got["a"] == nil || got["b"] == nil {
		t.Errorf("stored cookies = %v, want both a and b", got)
	}
}

func TestSaveWithoutChangesDoesNotRewrite(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "quiet", false)
	m.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "a", Value: "1"}})
	mustSave(t, m)

	m2 := newManager(t, dir, "quiet", false)
	m2.now = func() time.Time { return t0.Add(time.Hour) }
	mustSave(t, m2)
	if s := loadSession(t, dir, "quiet"); !s.Updated.Equal(t0) {
		t.Errorf("Updated = %v, want unchanged %v", s.Updated, t0)
	}
}

type failOnceStorage struct {
	Storage
	failed bool
}

func (f *failOnceStorage) Update(name string, fn func(*Session) (*Session, error)) error {
	if !f.failed {
		f.failed = true
		return errors.New("disk full")
	}
	return f.Storage.Update(name, fn)
}

func TestFailedSaveKeepsChangesForRetry(t *testing.T) {
	dir := sessionsDir(t)
	m := newManager(t, dir, "retry", false)
	m.storage = &failOnceStorage{Storage: m.storage}
	m.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "a", Value: "1"}})
	m.SetHeader("X-A", "1")

	if err := m.Save(); err == nil {
		t.Fatal("first Save() should fail")
	}
	mustSave(t, m)
	s := loadSession(t, dir, "retry")
	if cookieMap(s)["a"] == nil || s.Headers["X-A"] != "1" {
		t.Errorf("changes lost after failed save: %+v", s)
	}
}

// The recorder mirrors cookiejar's acceptance rules; verify it agrees with
// the real jar for a range of Set-Cookie shapes, including after a
// serialize/restore round trip.
func TestRecordingJarMatchesStdJar(t *testing.T) {
	cases := []struct {
		name   string
		setURL string
		cookie http.Cookie
		probe  string
	}{
		{"host-only", "http://www.example.com/a/b", http.Cookie{Name: "c"}, "http://www.example.com/a/x"},
		{"host-only other path", "http://www.example.com/a/b", http.Cookie{Name: "c"}, "http://www.example.com/z"},
		{"domain parent", "http://www.example.com/", http.Cookie{Name: "c", Domain: "example.com"}, "http://api.example.com/"},
		{"domain leading dot", "http://www.example.com/", http.Cookie{Name: "c", Domain: ".example.com"}, "http://api.example.com/"},
		{"domain uppercase", "http://www.example.com/", http.Cookie{Name: "c", Domain: "EXAMPLE.com"}, "http://example.com/"},
		{"domain of other site", "http://www.example.com/", http.Cookie{Name: "c", Domain: "other.com"}, "http://other.com/"},
		{"domain sibling", "http://a.example.com/", http.Cookie{Name: "c", Domain: "b.example.com"}, "http://b.example.com/"},
		{"public suffix", "http://example.com/", http.Cookie{Name: "c", Domain: "com"}, "http://other.com/"},
		{"ip with domain", "http://127.0.0.1:8080/", http.Cookie{Name: "c", Domain: "127.0.0.1"}, "http://127.0.0.1/"},
		{"ip host-only", "http://127.0.0.1:8080/", http.Cookie{Name: "c"}, "http://127.0.0.1:9999/"},
		{"localhost", "http://localhost:3000/", http.Cookie{Name: "c"}, "http://localhost:3000/"},
		{"localhost domain", "http://localhost:3000/", http.Cookie{Name: "c", Domain: "localhost"}, "http://localhost:3000/"},
		{"explicit path", "http://example.com/a/b", http.Cookie{Name: "c", Path: "/x"}, "http://example.com/x/y"},
		{"explicit path miss", "http://example.com/a/b", http.Cookie{Name: "c", Path: "/x"}, "http://example.com/a/b"},
		{"relative path attr", "http://example.com/a/b", http.Cookie{Name: "c", Path: "x"}, "http://example.com/a/q"},
		{"secure on http", "http://example.com/", http.Cookie{Name: "c", Secure: true}, "https://example.com/"},
		{"max-age", "http://example.com/", http.Cookie{Name: "c", MaxAge: 60}, "http://example.com/"},
		{"already expired", "http://example.com/", http.Cookie{Name: "c", Expires: time.Now().Add(-time.Hour)}, "http://example.com/"},
		{"punycode host", "http://bücher.example/", http.Cookie{Name: "c"}, "http://xn--bcher-kva.example/"},
		{"trailing dot host", "http://example.com./", http.Cookie{Name: "c"}, "http://example.com/"},
		{"ftp scheme", "ftp://example.com/", http.Cookie{Name: "c"}, "http://example.com/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jar, err := newRecordingJar(time.Now)
			if err != nil {
				t.Fatal(err)
			}
			c := tc.cookie
			c.Value = "v"
			jar.SetCookies(mustURL(t, tc.setURL), []*http.Cookie{&c})

			// What the std jar sends vs what we recorded.
			want := len(jar.inner.Cookies(mustURL(t, tc.probe))) > 0
			recorded := 0
			var stored []*SerializedCookie
			for _, sc := range jar.takeChanges() {
				if sc != nil {
					recorded++
					stored = append(stored, sc)
				}
			}
			// A cookie the std jar stores somewhere must be recorded, and
			// vice versa (cookies we record but the probe can't reach are
			// fine only when the std jar also stored nothing for the probe).
			if want && recorded != 1 {
				t.Fatalf("std jar sends the cookie but recorder captured %d", recorded)
			}
			if !want {
				// Restore into a fresh jar: it must not send either.
				fresh, _ := newRecordingJar(time.Now)
				fresh.restore(stored)
				if got := len(fresh.Cookies(mustURL(t, tc.probe))); got != 0 {
					t.Fatalf("restored jar sends a cookie the original did not")
				}
				return
			}
			fresh, _ := newRecordingJar(time.Now)
			fresh.restore(stored)
			if got := len(fresh.Cookies(mustURL(t, tc.probe))); got != 1 {
				t.Fatalf("restored jar sends %d cookies for %s, want 1", got, tc.probe)
			}
		})
	}
}

func TestShowSessionIsSortedAndShowsExpiryAndFlags(t *testing.T) {
	s := &Session{
		Name: "dev", Created: t0, Updated: t0,
		Cookies: []*SerializedCookie{
			{Name: "z", Value: "zzzzzzzzzzzz", Domain: "b.example", Path: "/", Secure: true, HttpOnly: true, HostOnly: true, SameSite: "Lax", Expires: time.Date(2199, 1, 2, 3, 4, 5, 0, time.UTC)},
			{Name: "a", Value: "aaaaaaaaaaaa", Domain: "a.example", Path: "/p"},
		},
		Headers:   map[string]string{"X-B": "2", "Authorization": "Bearer abcdefghijkl", "X-A": "1"},
		Variables: map[string]string{"b": "2", "a": "1", "api_token": "tokentokentoken"},
	}

	var out bytes.Buffer
	if err := ShowSession(&out, s, false); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if i, j := strings.Index(got, "a=aaaa****"), strings.Index(got, "z=zzzz****"); i < 0 || j < 0 || i > j {
		t.Errorf("cookies not sorted/masked:\n%s", got)
	}
	for _, want := range []string{
		"(Domain: b.example, Path: /, Expires: 2199-01-02T03:04:05Z, Flags: HostOnly, Secure, HttpOnly, SameSite=Lax)",
		"(Domain: a.example, Path: /p, Expires: session)",
		"Authorization: Bear****",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "X-A: 1") > strings.Index(got, "X-B: 2") || strings.Index(got, "a = 1") > strings.Index(got, "b = 2") {
		t.Errorf("headers/variables not sorted:\n%s", got)
	}

	out.Reset()
	if err := ShowSession(&out, s, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "z=zzzzzzzzzzzz") || !strings.Contains(out.String(), "Bearer abcdefghijkl") {
		t.Errorf("verbose output should unmask values:\n%s", out.String())
	}
}

// reply writes a handler's response body. A write error only means that the
// client went away, which these tests do not care about.
func reply(w http.ResponseWriter, body string) {
	_, _ = io.WriteString(w, body)
}

func TestSetVariablesCreatesAndMergesWithoutTouchingTheRest(t *testing.T) {
	dir := sessionsDir(t)

	if vars, err := LoadVariables(dir, "chain"); err != nil || vars != nil {
		t.Fatalf("LoadVariables on a missing session = %v, %v; want nil, nil", vars, err)
	}
	if err := SetVariables(dir, "chain", map[string]string{"TOKEN": "t1", "ID": "7"}); err != nil {
		t.Fatalf("SetVariables() error = %v", err)
	}
	s := loadSession(t, dir, "chain")
	if s.Name != "chain" || s.Version != FormatVersion || s.Variables["TOKEN"] != "t1" || s.Variables["ID"] != "7" {
		t.Errorf("created session = %+v", s)
	}

	// Cookies and headers saved by a Manager survive; variables are
	// overwritten per name and the other ones are kept.
	m := newManager(t, dir, "chain", false)
	m.GetCookieJar().SetCookies(mustURL(t, "http://example.com/"), []*http.Cookie{{Name: "sid", Value: "c"}})
	m.SetHeader("X-Env", "dev")
	mustSave(t, m)
	if err := SetVariables(dir, "chain", map[string]string{"TOKEN": "t2"}); err != nil {
		t.Fatal(err)
	}
	s = loadSession(t, dir, "chain")
	if s.Variables["TOKEN"] != "t2" || s.Variables["ID"] != "7" || cookieMap(s)["sid"] == nil || s.Headers["X-Env"] != "dev" {
		t.Errorf("session after merge = %+v", s)
	}

	// A Manager save after the variables were stored must keep them.
	m2 := newManager(t, dir, "chain", false)
	m2.SetHeader("X-More", "1")
	mustSave(t, m2)
	if got, _ := LoadVariables(dir, "chain"); got["TOKEN"] != "t2" || got["ID"] != "7" {
		t.Errorf("Manager.Save dropped the variables: %v", got)
	}

	if err := SetVariables(dir, "a/b", map[string]string{"X": "1"}); err == nil {
		t.Error("invalid session names must be rejected")
	}
	if err := SetVariables(dir, "chain", nil); err != nil {
		t.Errorf("no variables is a no-op: %v", err)
	}
}

func TestDisplayVariableMasksSecretNames(t *testing.T) {
	if got := DisplayVariable("TOKEN", "abcdefghijkl", false); got != "abcd****" {
		t.Errorf("secret name = %q", got)
	}
	if got := DisplayVariable("api_key", "short", false); got != "****" {
		t.Errorf("short secret = %q", got)
	}
	if got := DisplayVariable("TOKEN", "abcdefghijkl", true); got != "abcdefghijkl" {
		t.Errorf("verbose = %q", got)
	}
	if got := DisplayVariable("ID", "42", false); got != "42" {
		t.Errorf("plain name = %q", got)
	}
}
