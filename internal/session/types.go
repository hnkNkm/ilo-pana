// Package session handles HTTP session management including cookies and custom headers
package session

import (
	"time"
)

// FormatVersion is the version written to new session files.
const FormatVersion = "1.0"

// Session represents a stored HTTP session with cookies and headers
type Session struct {
	Version   string              `json:"version"`
	Name      string              `json:"name"`
	Created   time.Time           `json:"created"`
	Updated   time.Time           `json:"updated"`
	Cookies   []*SerializedCookie `json:"cookies,omitempty"`
	Headers   map[string]string   `json:"headers,omitempty"`
	Variables map[string]string   `json:"variables,omitempty"`
}

// SerializedCookie represents a cookie that can be saved to JSON.
//
// Domain is the effective domain the cookie is stored under (the request
// host for host-only cookies, the Domain attribute without its leading dot
// otherwise). HostOnly cookies are restored without a Domain attribute so
// they are not widened to subdomains. A zero Expires marks a session cookie.
type SerializedCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	HostOnly bool      `json:"hostOnly,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	Secure   bool      `json:"secure,omitempty"`
	HttpOnly bool      `json:"httpOnly,omitempty"`
	SameSite string    `json:"sameSite,omitempty"`
}

// Options configures session behavior
type Options struct {
	// Dir is the directory holding session files. Empty means the default
	// (~/.ilo-pana/sessions).
	Dir string

	// Reset discards any stored session of the same name: it is not loaded,
	// and the first Save replaces it. A missing session is always created
	// on first Save, with or without Reset.
	Reset bool
}
