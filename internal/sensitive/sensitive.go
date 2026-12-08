// Package sensitive is the single definition of which HTTP header names
// carry secrets. It is shared by output masking (response), the session
// viewer and redirect handling (client).
package sensitive

import (
	"sort"
	"strings"
)

// exact lists header names (lowercase) that are always sensitive.
var exact = map[string]struct{}{
	"authorization":       {},
	"proxy-authorization": {},
	"cookie":              {},
	"set-cookie":          {},
	"x-api-key":           {},
	"x-auth-token":        {},
	"x-access-token":      {},
	"x-secret-key":        {},
	"x-csrf-token":        {},
}

// suffixes are lowercase name endings that mark a header as sensitive
// (X-Refresh-Token, X-Service-Api-Key, ...).
var suffixes = []string{"-token", "-api-key", "-apikey", "-secret", "-secret-key", "-password"}

// redirectHints are substrings that make a header name look like a secret.
// They are deliberately broad: dropping a header on a cross-host redirect is
// cheap, leaking a credential is not.
var redirectHints = []string{"token", "secret", "key", "auth", "session", "cookie"}

// IsSensitiveHeader reports whether the header named name is known to carry
// a secret (credentials, cookies, API keys, tokens). The comparison is
// case-insensitive.
func IsSensitiveHeader(name string) bool {
	lower := strings.ToLower(name)
	if _, ok := exact[lower]; ok {
		return true
	}
	for _, suffix := range suffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// ShouldStripOnRedirect reports whether the header named name must not be
// forwarded when a redirect leaves the original host: every sensitive header
// plus any header whose name contains token, secret, key, auth, session or
// cookie.
func ShouldStripOnRedirect(name string) bool {
	if IsSensitiveHeader(name) {
		return true
	}
	lower := strings.ToLower(name)
	for _, hint := range redirectHints {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// Rules is the definition of sensitive header names in a form other
// front ends (the GUI) can apply themselves, so they never keep a second
// list: a name is sensitive when it equals one of Exact or ends with one of
// Suffixes, compared case-insensitively.
type Rules struct {
	Exact    []string `json:"exact"`
	Suffixes []string `json:"suffixes"`
}

// GetRules returns the rules IsSensitiveHeader applies (lowercase names).
func GetRules() Rules {
	exactNames := make([]string, 0, len(exact))
	for name := range exact {
		exactNames = append(exactNames, name)
	}
	sort.Strings(exactNames)
	return Rules{Exact: exactNames, Suffixes: append([]string(nil), suffixes...)}
}
