package session

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// ShowSession displays session information. Keys are printed in sorted order
// so the output is stable.
func ShowSession(w io.Writer, session *Session, verbose bool) {
	fmt.Fprintf(w, "Session: %s\n", session.Name)
	fmt.Fprintf(w, "Created: %s\n", session.Created.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(w, "Updated: %s\n", session.Updated.Format("2006-01-02 15:04:05"))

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
		fmt.Fprintf(w, "\nCookies (%d):\n", len(cookies))
		for _, cookie := range cookies {
			value := cookie.Value
			if !verbose {
				value = maskValue(value)
			}
			fmt.Fprintf(w, "  %s=%s (Domain: %s, Path: %s, Expires: %s%s)\n",
				cookie.Name, value, cookie.Domain, cookie.Path,
				formatExpiry(cookie.Expires, now), formatFlags(cookie))
		}
	}

	if len(session.Headers) > 0 {
		fmt.Fprintf(w, "\nHeaders (%d):\n", len(session.Headers))
		for _, key := range sortedKeys(session.Headers) {
			value := session.Headers[key]
			if verbose || !isSensitiveHeader(key) {
				fmt.Fprintf(w, "  %s: %s\n", key, value)
			} else {
				fmt.Fprintf(w, "  %s: %s\n", key, maskValue(value))
			}
		}
	}

	if len(session.Variables) > 0 {
		fmt.Fprintf(w, "\nVariables (%d):\n", len(session.Variables))
		for _, key := range sortedKeys(session.Variables) {
			value := session.Variables[key]
			if verbose || !isSensitiveVariable(key) {
				fmt.Fprintf(w, "  %s = %s\n", key, value)
			} else {
				fmt.Fprintf(w, "  %s = %s\n", key, maskValue(value))
			}
		}
	}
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

// isSensitiveHeader checks if a header contains sensitive data
func isSensitiveHeader(key string) bool {
	lower := strings.ToLower(key)
	sensitiveHeaders := []string{
		"authorization",
		"x-api-key",
		"x-auth-token",
		"x-access-token",
		"x-secret-key",
	}

	for _, sensitive := range sensitiveHeaders {
		if strings.Contains(lower, sensitive) {
			return true
		}
	}
	return false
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
