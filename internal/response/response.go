// Package response describes an HTTP response for the GUI and masks
// sensitive header values for terminal output.
package response

import (
	"bytes"
	"encoding/base64"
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
	}
	if data.Headers == nil {
		data.Headers = []Header{}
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
