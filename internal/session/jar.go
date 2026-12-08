package session

import (
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

// cookieKey identifies a cookie the way RFC 6265 does: name, domain, path.
type cookieKey struct {
	name, domain, path string
}

func keyOf(c *SerializedCookie) cookieKey {
	return cookieKey{c.Name, c.Domain, c.Path}
}

// recordingJar wraps a net/http/cookiejar.Jar and journals every cookie
// change made through SetCookies. The standard jar cannot list its entries,
// so the journal is what makes persistence possible. Because http.Client
// calls SetCookies for every response, including each redirect hop, cookies
// set on intermediate hops are recorded too.
//
// The journal holds only changes since the last takeChanges: a *SerializedCookie
// is an upsert, nil is a deletion (Max-Age <= 0 or a past Expires).
type recordingJar struct {
	inner *cookiejar.Jar
	now   func() time.Time

	mu      sync.Mutex
	changes map[cookieKey]*SerializedCookie
}

func newRecordingJar(now func() time.Time) (*recordingJar, error) {
	inner, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, err
	}
	return &recordingJar{inner: inner, now: now, changes: make(map[cookieKey]*SerializedCookie)}, nil
}

// SetCookies implements http.CookieJar.
func (j *recordingJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.inner.SetCookies(u, cookies)
	j.record(u, cookies)
}

// Cookies implements http.CookieJar.
func (j *recordingJar) Cookies(u *url.URL) []*http.Cookie {
	return j.inner.Cookies(u)
}

// restore loads persisted cookies into the underlying jar without
// journaling them. Expired cookies are skipped.
func (j *recordingJar) restore(cookies []*SerializedCookie) {
	now := j.now()
	for _, sc := range cookies {
		if isExpired(sc, now) {
			continue
		}
		c := &http.Cookie{
			Name:     sc.Name,
			Value:    sc.Value,
			Path:     sc.Path,
			Expires:  sc.Expires,
			Secure:   sc.Secure,
			HttpOnly: sc.HttpOnly,
			SameSite: parseSameSite(sc.SameSite),
		}
		// Host-only cookies (and any cookie on an IP, which cannot carry a
		// Domain attribute) are restored without Domain so they keep their
		// exact-host scope.
		if !sc.HostOnly && !isIP(sc.Domain) {
			c.Domain = sc.Domain
		}
		if !strings.HasPrefix(c.Path, "/") {
			c.Path = "/"
		}
		j.inner.SetCookies(&url.URL{Scheme: "https", Host: urlHost(sc.Domain), Path: "/"}, []*http.Cookie{c})
	}
}

// takeChanges returns the journal and starts a new empty one.
func (j *recordingJar) takeChanges() map[cookieKey]*SerializedCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	taken := j.changes
	j.changes = make(map[cookieKey]*SerializedCookie)
	return taken
}

// requeueChanges puts back changes that could not be persisted. Changes made
// since takeChanges are newer and win.
func (j *recordingJar) requeueChanges(prev map[cookieKey]*SerializedCookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for k, v := range prev {
		if _, newer := j.changes[k]; !newer {
			j.changes[k] = v
		}
	}
}

// record journals the effect cookiejar.Jar.SetCookies has on its entries. It
// mirrors the jar's acceptance rules (scheme, host, Domain attribute,
// default path, Max-Age/Expires) so that only cookies the jar actually
// stores or removes are recorded; TestRecordingJarMatchesStdJar cross-checks
// it against the real jar.
func (j *recordingJar) record(u *url.URL, cookies []*http.Cookie) {
	if len(cookies) == 0 || (u.Scheme != "http" && u.Scheme != "https") {
		return
	}
	host, ok := canonicalHost(u.Hostname())
	if !ok {
		return
	}
	defPath := defaultPath(u.Path)
	now := j.now()

	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range cookies {
		domain, hostOnly, ok := cookieDomain(host, c.Domain)
		if !ok {
			continue
		}
		path := c.Path
		if path == "" || path[0] != '/' {
			path = defPath
		}
		sc := &SerializedCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			Path:     path,
			HostOnly: hostOnly,
			Secure:   c.Secure,
			HttpOnly: c.HttpOnly,
			SameSite: sameSiteString(c.SameSite),
		}
		switch {
		case c.MaxAge < 0:
			j.changes[keyOf(sc)] = nil
			continue
		case c.MaxAge > 0:
			sc.Expires = now.Add(time.Duration(c.MaxAge) * time.Second).UTC()
		case !c.Expires.IsZero():
			if !c.Expires.After(now) {
				j.changes[keyOf(sc)] = nil
				continue
			}
			sc.Expires = c.Expires.UTC()
		}
		j.changes[keyOf(sc)] = sc
	}
}

// isExpired reports whether a persisted cookie has a past expiry.
func isExpired(c *SerializedCookie, now time.Time) bool {
	return !c.Expires.IsZero() && !c.Expires.After(now)
}

// cookieDomain mirrors cookiejar's domainAndType: it returns the domain the
// cookie is stored under and whether it is host-only, or ok=false when the
// jar would reject the cookie.
func cookieDomain(host, domain string) (string, bool, bool) {
	if domain == "" {
		return host, true, true
	}
	if isIP(host) {
		// An IP host may repeat itself as Domain; such cookies are host-only.
		if host != domain {
			return "", false, false
		}
		return host, true, true
	}
	domain = strings.TrimPrefix(domain, ".")
	if domain == "" || domain[0] == '.' {
		return "", false, false
	}
	if !isASCII(domain) {
		return "", false, false
	}
	domain = strings.ToLower(domain)
	if strings.HasSuffix(domain, ".") {
		return "", false, false
	}
	// Never allow a Domain attribute for a public suffix (RFC 6265 5.3 #5).
	if ps := publicsuffix.List.PublicSuffix(domain); ps != "" && !hasDotSuffix(domain, ps) {
		if host == domain {
			return host, true, true
		}
		return "", false, false
	}
	if host != domain && !hasDotSuffix(host, domain) {
		return "", false, false
	}
	return domain, false, true
}

// canonicalHost lowercases the host, drops a trailing dot and converts
// non-ASCII hosts to punycode, like cookiejar does.
func canonicalHost(host string) (string, bool) {
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", false
	}
	if isASCII(host) {
		return strings.ToLower(host), true
	}
	ascii, err := idna.ToASCII(host)
	if err != nil {
		return "", false
	}
	return strings.ToLower(ascii), true
}

func defaultPath(path string) string {
	if len(path) == 0 || path[0] != '/' {
		return "/"
	}
	i := strings.LastIndex(path, "/")
	if i == 0 {
		return "/"
	}
	return path[:i]
}

func hasDotSuffix(s, suffix string) bool {
	return len(s) > len(suffix) && s[len(s)-len(suffix)-1] == '.' && s[len(s)-len(suffix):] == suffix
}

func isIP(host string) bool {
	if strings.ContainsAny(host, ":%") {
		return true
	}
	return net.ParseIP(host) != nil
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// urlHost formats a stored domain as a URL host (IPv6 literals need brackets).
func urlHost(domain string) string {
	if strings.Contains(domain, ":") {
		return "[" + domain + "]"
	}
	return domain
}

func sameSiteString(s http.SameSite) string {
	switch s {
	case http.SameSiteStrictMode:
		return "Strict"
	case http.SameSiteLaxMode:
		return "Lax"
	case http.SameSiteNoneMode:
		return "None"
	}
	return ""
}

func parseSameSite(s string) http.SameSite {
	switch s {
	case "Strict":
		return http.SameSiteStrictMode
	case "Lax":
		return http.SameSiteLaxMode
	case "None":
		return http.SameSiteNoneMode
	}
	return http.SameSiteDefaultMode
}
