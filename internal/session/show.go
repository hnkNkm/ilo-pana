package session

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"ilo-pana/internal/sensitive"
)

// ShowSession displays session information. Keys are printed in sorted order
// so the output is stable. It returns the error of writing to w, if any.
func ShowSession(w io.Writer, session *Session, verbose bool) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Session: %s\n", session.Name)
	fmt.Fprintf(&b, "Created: %s\n", session.Created.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "Updated: %s\n", session.Updated.Format("2006-01-02 15:04:05"))

	if len(session.Cookies) > 0 {
		cookies := append([]*SerializedCookie(nil), session.Cookies...)
		sort.SliceStable(cookies, func(i, j int) bool {
			a, b := cookies[i], cookies[j]
			if a.Domain != b.Domain {
				return a.Domain < b.Domain
			}
			if a.Path != b.Path {
				return a.Path < b.Path
			}
			return a.Name < b.Name
		})
		now := time.Now()
		fmt.Fprintf(&b, "\nCookies (%d):\n", len(cookies))
		for _, cookie := range cookies {
			value := cookie.Value
			if !verbose {
				value = maskValue(value)
			}
			fmt.Fprintf(&b, "  %s=%s (Domain: %s, Path: %s, Expires: %s%s)\n",
				cookie.Name, value, cookie.Domain, cookie.Path,
				formatExpiry(cookie.Expires, now), formatFlags(cookie))
		}
	}

	if len(session.Headers) > 0 {
		fmt.Fprintf(&b, "\nHeaders (%d):\n", len(session.Headers))
		for _, key := range sortedKeys(session.Headers) {
			value := session.Headers[key]
			if verbose || !sensitive.IsSensitiveHeader(key) {
				fmt.Fprintf(&b, "  %s: %s\n", key, value)
			} else {
				fmt.Fprintf(&b, "  %s: %s\n", key, maskValue(value))
			}
		}
	}

	if len(session.Variables) > 0 {
		fmt.Fprintf(&b, "\nVariables (%d):\n", len(session.Variables))
		for _, key := range sortedKeys(session.Variables) {
			value := session.Variables[key]
			if verbose || !isSensitiveVariable(key) {
				fmt.Fprintf(&b, "  %s = %s\n", key, value)
			} else {
				fmt.Fprintf(&b, "  %s = %s\n", key, maskValue(value))
			}
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// formatExpiry renders a cookie expiry: "session" for session cookies, the
// RFC 3339 time otherwise, with an "expired" marker for past times.
func formatExpiry(expires, now time.Time) string {
	if expires.IsZero() {
		return "session"
	}
	s := expires.UTC().Format(time.RFC3339)
	if !expires.After(now) {
		s += " (expired)"
	}
	return s
}

// formatFlags renders the cookie flags as ", Flags: Secure, HttpOnly, ..."
// or an empty string when none are set.
func formatFlags(c *SerializedCookie) string {
	var flags []string
	if c.HostOnly {
		flags = append(flags, "HostOnly")
	}
	if c.Secure {
		flags = append(flags, "Secure")
	}
	if c.HttpOnly {
		flags = append(flags, "HttpOnly")
	}
	if c.SameSite != "" {
		flags = append(flags, "SameSite="+c.SameSite)
	}
	if len(flags) == 0 {
		return ""
	}
	return ", Flags: " + strings.Join(flags, ", ")
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// maskValue masks sensitive values
func maskValue(value string) string {
	if len(value) <= 8 {
		return "****"
	}
	return value[:4] + "****"
}

// DisplayVariable renders a variable value for output: unchanged when
// verbose or when the name does not look secret (token, secret, password,
// key, credential), masked otherwise.
func DisplayVariable(name, value string, verbose bool) string {
	if verbose || !isSensitiveVariable(name) {
		return value
	}
	return maskValue(value)
}

// isSensitiveVariable checks if a variable contains sensitive data
func isSensitiveVariable(key string) bool {
	lower := strings.ToLower(key)
	sensitiveVars := []string{
		"token",
		"secret",
		"password",
		"key",
		"credential",
	}

	for _, sensitive := range sensitiveVars {
		if strings.Contains(lower, sensitive) {
			return true
		}
	}
	return false
}
