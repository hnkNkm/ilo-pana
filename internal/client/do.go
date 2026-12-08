package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

// MaxCapturedRequestBody bounds how much of the request body is kept in
// Result.Request.Body.
const MaxCapturedRequestBody = 64 * 1024

type recorderKey struct{}

// recorder collects what the transport and the redirect policy report while
// a request is in flight. Callbacks may run on different goroutines.
type recorder struct {
	mu        sync.Mutex
	start     time.Time
	hop       int // number of connections requested so far; 1 = the initial request
	headers   []Header
	redirects []Hop

	dns, connect, tls time.Duration
	dnsStart          time.Time
	tlsStart          time.Time
	connectStart      map[string]time.Time // by network+address
	firstByte         time.Duration
}

func (r *recorder) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.hop++
		},
		DNSStart: func(httptrace.DNSStartInfo) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.dnsStart = time.Now()
		},
		DNSDone: func(httptrace.DNSDoneInfo) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if !r.dnsStart.IsZero() {
				r.dns += time.Since(r.dnsStart)
			}
		},
		ConnectStart: func(network, addr string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.connectStart == nil {
				r.connectStart = map[string]time.Time{}
			}
			r.connectStart[network+" "+addr] = time.Now()
		},
		ConnectDone: func(network, addr string, err error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			// Only the attempt that connected counts; failed or slower
			// attempts (dual-stack races) are not part of the wait.
			if started, ok := r.connectStart[network+" "+addr]; ok && err == nil {
				r.connect += time.Since(started)
			}
		},
		TLSHandshakeStart: func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.tlsStart = time.Now()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if err == nil && !r.tlsStart.IsZero() {
				r.tls += time.Since(r.tlsStart)
			}
		},
		GotFirstResponseByte: func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.firstByte = time.Since(r.start)
		},
		WroteHeaderField: func(key string, value []string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.hop != 1 { // only the initial request
				return
			}
			for _, v := range value {
				r.headers = append(r.headers, Header{Name: key, Value: v})
			}
		},
	}
}

// timing assembles the breakdown once the total time is known.
func (r *recorder) timing(total time.Duration) Timing {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := Timing{DNS: r.dns, Connect: r.connect, TLS: r.tls, FirstByte: r.firstByte, Total: total}
	if t.FirstByte > 0 && total > t.FirstByte {
		t.Download = total - t.FirstByte
	}
	return t
}

func (r *recorder) addRedirect(h Hop) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.redirects = append(r.redirects, h)
}

// recorderFrom returns the recorder attached to a request's context.
func recorderFrom(req *http.Request) *recorder {
	rec, _ := req.Context().Value(recorderKey{}).(*recorder)
	return rec
}

// Do executes the configured request and returns everything about it. It is
// the single execution path: Execute* only format its Result.
//
// A response with any HTTP status is a success here; only transport-level
// problems are errors. On error the returned Result may still be non-nil and
// carries what was captured up to that point (for example the request as it
// was sent). Cancelling ctx aborts the request, including the body read.
func (c *Client) Do(ctx context.Context) (*Result, error) {
	return c.do(ctx, c.MaxBodyBytes)
}

// do is Do with an explicit response body limit (0 = unlimited).
func (c *Client) do(ctx context.Context, maxBody int64) (*Result, error) {
	req, err := c.prepareRequest(ctx)
	if err != nil {
		return nil, err
	}

	rec := &recorder{start: time.Now()}
	ctx = context.WithValue(req.Context(), recorderKey{}, rec)
	req = req.WithContext(httptrace.WithClientTrace(ctx, rec.trace()))

	res := &Result{Request: RequestInfo{
		Method:   req.Method,
		URL:      req.URL.String(),
		BodySize: req.ContentLength,
	}}
	res.Request.Body = captureBody(req)

	start := rec.start
	resp, err := c.httpClient.Do(req)
	rec.mu.Lock()
	res.Request.Headers = rec.headers
	res.Redirects = rec.redirects
	rec.mu.Unlock()
	if err != nil {
		res.Timing = rec.timing(time.Since(start))
		return res, fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // everything was read; a close error cannot matter

	res.URL = resp.Request.URL.String()
	res.Proto = resp.Proto
	res.StatusCode = resp.StatusCode
	res.Status = resp.Status
	res.Headers = sortedHeaders(resp.Header)
	res.ContentType = resp.Header.Get("Content-Type")

	body, readErr := readBody(resp.Body, maxBody)
	res.Body = body.data
	res.Truncated = body.truncated
	res.Elapsed = time.Since(start)
	res.Timing = rec.timing(res.Elapsed)

	if c.session != nil {
		res.SessionSaveErr = c.session.Save()
	}
	if readErr != nil {
		return res, fmt.Errorf("failed to read response body: %w", readErr)
	}
	return res, nil
}

type bodyRead struct {
	data      []byte
	truncated bool
}

// readBody reads the response body, keeping at most max bytes (0 = no limit)
// and reporting whether there was more.
func readBody(r io.Reader, max int64) (bodyRead, error) {
	if max <= 0 {
		data, err := io.ReadAll(r)
		return bodyRead{data: data}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if int64(len(data)) > max {
		return bodyRead{data: data[:max], truncated: true}, err
	}
	return bodyRead{data: data}, err
}

// captureBody returns a copy of the start of the request body for display.
func captureBody(req *http.Request) []byte {
	if req.GetBody == nil {
		return nil
	}
	rc, err := req.GetBody()
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }() // in-memory copy of the body; nothing to lose
	data, _ := io.ReadAll(io.LimitReader(rc, MaxCapturedRequestBody))
	return data
}

func equalFold(a, b string) bool { return strings.EqualFold(a, b) }
