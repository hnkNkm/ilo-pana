package client

import (
	"net/http"
	"sort"
	"time"
)

// Header is one header field. Names keep the case they had on the wire.
type Header struct {
	Name  string
	Value string
}

// RequestInfo describes a request as it was actually written to the
// connection, not as it was configured.
type RequestInfo struct {
	Method string
	URL    string
	// Headers are the header fields in the order they were written,
	// including the ones net/http adds itself (Host, User-Agent,
	// Content-Length, Accept-Encoding) and cookies from the session jar.
	Headers []Header
	// Body holds the first MaxCapturedRequestBody bytes of the request body;
	// BodySize is its full length (-1 when unknown).
	Body     []byte
	BodySize int64
}

// Hop is one redirect that was followed: the request that was sent and the
// redirect status it received.
type Hop struct {
	Method     string
	URL        string
	StatusCode int
}

// Timing is a phase breakdown of one request. A phase that did not happen
// is zero: DNS for an IP-literal host, Connect and TLS on a reused
// connection, TLS for plain HTTP. With redirects, DNS, Connect and TLS add
// up over every connection that was opened; FirstByte is measured from the
// start of the request to the first byte of the final response.
type Timing struct {
	DNS       time.Duration // name resolution
	Connect   time.Duration // TCP connect
	TLS       time.Duration // TLS handshake
	FirstByte time.Duration // time to first byte (includes the phases above)
	Download  time.Duration // first byte until the body was read
	Total     time.Duration // whole request, equal to Result.Elapsed
}

// Result is everything known about one executed request.
type Result struct {
	// Request is the first request as sent. Requests re-sent after a
	// redirect are listed in Redirects (method and URL only).
	Request RequestInfo

	// Redirects are the followed redirects, in order. The final response is
	// not included; it is described by the fields below.
	Redirects []Hop

	// URL is the URL the final response came from.
	URL        string
	Proto      string // e.g. "HTTP/1.1"
	StatusCode int
	Status     string // status line text as received, e.g. "200 OK"

	// Headers are the response headers sorted by name; repeated headers
	// (Set-Cookie, ...) appear once per value, in the order received.
	Headers     []Header
	ContentType string

	// Body is the response body, at most the client's size limit.
	// Truncated reports that the body was longer than the limit.
	Body      []byte
	Truncated bool

	// Elapsed is the time from sending the request until the body was read.
	Elapsed time.Duration

	// Timing breaks Elapsed down into phases.
	Timing Timing

	// SessionSaveErr is set when the session could not be saved; the
	// request itself succeeded.
	SessionSaveErr error
}

// HeaderValues returns all values of the named response header
// (case-insensitive), in the order received.
func (r *Result) HeaderValues(name string) []string {
	var values []string
	for _, h := range r.Headers {
		if equalFold(h.Name, name) {
			values = append(values, h.Value)
		}
	}
	return values
}

// HeaderMap returns the response headers as an http.Header.
func (r *Result) HeaderMap() http.Header {
	h := make(http.Header, len(r.Headers))
	for _, f := range r.Headers {
		h.Add(f.Name, f.Value)
	}
	return h
}

// sortedHeaders flattens an http.Header into fields sorted by name, keeping
// the order of values per name.
func sortedHeaders(h http.Header) []Header {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []Header
	for _, name := range names {
		for _, v := range h[name] {
			out = append(out, Header{Name: name, Value: v})
		}
	}
	return out
}
