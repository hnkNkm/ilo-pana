package client

import (
	"context"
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
	hop       int // index of the request currently being written (0 = initial)
	headers   []Header
	redirects []Hop
}

func (r *recorder) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.hop++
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

	rec := &recorder{}
	ctx = context.WithValue(req.Context(), recorderKey{}, rec)
	req = req.WithContext(httptrace.WithClientTrace(ctx, rec.trace()))

	res := &Result{Request: RequestInfo{
		Method:   req.Method,
		URL:      req.URL.String(),
		BodySize: req.ContentLength,
	}}
	res.Request.Body = captureBody(req)

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	rec.mu.Lock()
	res.Request.Headers = rec.headers
	res.Redirects = rec.redirects
	rec.mu.Unlock()
	if err != nil {
		return res, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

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
	defer rc.Close()
	data, _ := io.ReadAll(io.LimitReader(rc, MaxCapturedRequestBody))
	return data
}

func equalFold(a, b string) bool { return strings.EqualFold(a, b) }
