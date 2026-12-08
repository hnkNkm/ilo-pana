// Package response describes an HTTP response for the GUI and masks
// sensitive header values for terminal output.
package response

import (
	"bytes"
	"encoding/base64"
	"math"
	"net/http"
	"time"
	"unicode/utf8"

	"ilo-pana/internal/sensitive"
)

// MaxResponseSize is the most response body the GUI keeps (10 MB). A longer
// body is cut here and flagged with ResponseData.Truncated.
const MaxResponseSize = 10 * 1024 * 1024

// Header is one response header field. Names keep the case they had on the
// wire; repeated headers (Set-Cookie, ...) appear once per value, in order.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ResponseData is a response as the GUI receives it. Nothing is masked or
// reformatted here: header values and the body are exactly what arrived, and
// the frontend decides how to present them.
type ResponseData struct {
	StatusCode int    `json:"statusCode"`
	Status     string `json:"status"` // status line text, e.g. "200 OK"
	Proto      string `json:"proto"`  // e.g. "HTTP/2.0"
	URL        string `json:"url"`    // the URL the response came from (after redirects)

	// Headers keep duplicates and the received order of values.
	Headers     []Header `json:"headers"`
	ContentType string   `json:"contentType"`

	// SizeBytes is the number of body bytes received. When Truncated is set
	// the body was longer and SizeBytes is the limit it was cut at.
	SizeBytes int64 `json:"sizeBytes"`
	Truncated bool  `json:"truncated"`

	// Body is the body text exactly as received. For content that is not
	// valid UTF-8 text IsBinary is set, Body is empty and BodyBase64 holds
	// the bytes.
	Body       string `json:"body"`
	BodyBase64 string `json:"bodyBase64,omitempty"`
	IsBinary   bool   `json:"isBinary"`

	ElapsedMs int64  `json:"elapsedMs"`
	Warning   string `json:"warning,omitempty"`

	// Timing is the phase breakdown of the request.
	Timing Timing `json:"timing"`
	// Request is the request as it was written to the connection.
	Request SentRequest `json:"request"`
	// Redirects are the redirects that were followed, in order.
	Redirects []Hop `json:"redirects"`
	// Cookies are the Set-Cookie headers of the response, parsed.
	Cookies []Cookie `json:"cookies"`
}

// Timing is a phase breakdown in milliseconds. A phase that did not happen
// is zero (DNS for an IP literal, Connect/TLS on a reused connection, TLS for
// plain HTTP). FirstByte includes the phases before it.
type Timing struct {
	DNSMs       float64 `json:"dnsMs"`
	ConnectMs   float64 `json:"connectMs"`
	TLSMs       float64 `json:"tlsMs"`
	FirstByteMs float64 `json:"firstByteMs"`
	DownloadMs  float64 `json:"downloadMs"`
	TotalMs     float64 `json:"totalMs"`
}

// SentRequest describes a request as sent: the header fields include the ones
// net/http adds itself and cookies from the session jar. Values are unmasked.
type SentRequest struct {
	Method  string   `json:"method"`
	URL     string   `json:"url"`
	Headers []Header `json:"headers"`
	// BodySize is the full body length in bytes (-1 when unknown).
	BodySize int64 `json:"bodySize"`
	// Body is the start of the body when it is text; BodyIsBinary is set (and
	// Body empty) otherwise. Body may be shorter than BodySize.
	Body         string `json:"body"`
	BodyIsBinary bool   `json:"bodyIsBinary"`
}

// Hop is one followed redirect: the request that was sent and the status it
// got back.
type Hop struct {
	Method     string `json:"method"`
	URL        string `json:"url"`
	StatusCode int    `json:"statusCode"`
}

// Cookie is a parsed Set-Cookie header.
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Expires  string `json:"expires"` // RFC 3339 (UTC), "" for a session cookie
	MaxAge   int    `json:"maxAge"`  // seconds; 0 = not set, negative = delete
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
	SameSite string `json:"sameSite"` // "Lax", "Strict", "None" or ""
	Raw      string `json:"raw"`
}

// Parts are the pieces of a received response that Build turns into
// ResponseData.
type Parts struct {
	StatusCode  int
	Status      string
	Proto       string
	URL         string
	Headers     []Header
	ContentType string
	Body        []byte
	Truncated   bool
	Elapsed     time.Duration
	Timing      Timing
	Request     SentRequest
	Redirects   []Hop
}

// Build converts a received response into ResponseData without altering it.
func Build(p Parts) *ResponseData {
	data := &ResponseData{
		StatusCode:  p.StatusCode,
		Status:      p.Status,
		Proto:       p.Proto,
		URL:         p.URL,
		Headers:     p.Headers,
		ContentType: p.ContentType,
		SizeBytes:   int64(len(p.Body)),
		Truncated:   p.Truncated,
		ElapsedMs:   p.Elapsed.Milliseconds(),
		Timing:      p.Timing,
		Request:     p.Request,
		Redirects:   p.Redirects,
		Cookies:     ParseCookies(p.Headers),
	}
	if data.Headers == nil {
		data.Headers = []Header{}
	}
	if data.Request.Headers == nil {
		data.Request.Headers = []Header{}
	}
	if data.Redirects == nil {
		data.Redirects = []Hop{}
	}
	if isBinary(p.Body, p.Truncated) {
		data.IsBinary = true
		data.BodyBase64 = base64.StdEncoding.EncodeToString(p.Body)
	} else {
		data.Body = string(p.Body)
	}
	return data
}

// isBinary reports whether the body is not text: it contains NUL bytes or is
// not valid UTF-8. A body cut at the size limit may end inside a multi-byte
// character; that alone does not make it binary.
func isBinary(body []byte, truncated bool) bool {
	if bytes.IndexByte(body, 0) >= 0 {
		return true
	}
	if utf8.Valid(body) {
		return false
	}
	if truncated {
		for cut := 1; cut < utf8.UTFMax && cut < len(body); cut++ {
			if utf8.Valid(body[:len(body)-cut]) {
				return false
			}
		}
	}
	return true
}

// MaskValue masks the value of a sensitive header: the first 6 characters
// followed by ***MASKED***, or just ***MASKED*** for values of 10 characters
// or fewer. Other headers are returned unchanged. Terminal output uses it;
// the GUI receives unmasked values and masks them in the interface.
func MaskValue(key, value string) string {
	if sensitive.IsSensitiveHeader(key) {
		if len(value) > 10 {
			return value[:6] + "***MASKED***"
		}
		return "***MASKED***"
	}
	return value
}

// Millis converts a duration to milliseconds with one decimal.
func Millis(d time.Duration) float64 {
	return math.Round(d.Seconds()*10000) / 10
}

// ParseCookies parses the Set-Cookie headers among headers, in order.
// Malformed cookies are skipped, as net/http does.
func ParseCookies(headers []Header) []Cookie {
	h := http.Header{}
	for _, f := range headers {
		h.Add(f.Name, f.Value)
	}
	parsed := (&http.Response{Header: h}).Cookies()
	cookies := make([]Cookie, 0, len(parsed))
	for _, c := range parsed {
		cookie := Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			MaxAge:   c.MaxAge,
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
			Raw:      c.Raw,
		}
		if !c.Expires.IsZero() {
			cookie.Expires = c.Expires.UTC().Format(time.RFC3339)
		}
		switch c.SameSite {
		case http.SameSiteLaxMode:
			cookie.SameSite = "Lax"
		case http.SameSiteStrictMode:
			cookie.SameSite = "Strict"
		case http.SameSiteNoneMode:
			cookie.SameSite = "None"
		}
		cookies = append(cookies, cookie)
	}
	return cookies
}

// BodyText returns b as text for display, or "" and true when it is not
// valid UTF-8 text (binary content). truncated says that b is only the start
// of a longer body, which may end inside a multi-byte character.
func BodyText(b []byte, truncated bool) (text string, binary bool) {
	if isBinary(b, truncated) {
		return "", true
	}
	return string(b), false
}
