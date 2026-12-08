package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"ilo-pana/internal/capture"
	"ilo-pana/internal/client"
	"ilo-pana/internal/config"
	"ilo-pana/internal/session"
)

// capturer applies the --capture rules to a response and stores the values
// in the session, so that later requests can use them as {{NAME}}.
type capturer struct {
	cfg      *config.Config
	results  []capture.Result
	values   map[string]string
	storeErr error
	called   bool
}

// onResult is the client's OnResult hook. It runs for any HTTP status, so a
// token in an error response can be captured too; the values are stored
// before anything else happens with the response.
func (c *capturer) onResult(res *client.Result) {
	c.called = true
	in := capture.Input{StatusCode: res.StatusCode, Body: res.Body}
	for _, h := range res.Headers {
		in.Headers = append(in.Headers, capture.Header{Name: h.Name, Value: h.Value})
	}
	c.values, c.results = capture.Extract(in, c.cfg.Captures)

	if c.cfg.SessionName != "" {
		if err := session.SetVariables(c.cfg.SessionDir, c.cfg.SessionName, c.values); err != nil {
			c.storeErr = err
		}
	}
}

// failed counts the rules that captured nothing.
func (c *capturer) failed() int {
	n := 0
	for _, r := range c.results {
		if !r.OK {
			n++
		}
	}
	return n
}

// report writes one line per rule to w. Secret-looking names are masked
// unless verbose.
func (c *capturer) report(w io.Writer) {
	if !c.called {
		return
	}
	var b strings.Builder
	for _, r := range c.results {
		if r.OK {
			fmt.Fprintf(&b, "captured %s=%s\n", r.Variable, session.DisplayVariable(r.Variable, r.Value, c.cfg.Verbose))
		} else {
			fmt.Fprintf(&b, "capture %s failed: %s\n", r.Variable, r.Message)
		}
	}
	if len(c.values) > 0 && c.cfg.SessionName == "" {
		names := make([]string, 0, len(c.values))
		for name := range c.values {
			names = append(names, name)
		}
		sort.Strings(names)
		fmt.Fprintf(&b, "(not stored: use --session to keep %s for later requests)\n", strings.Join(names, ", "))
	}
	_, _ = io.WriteString(w, b.String()) // diagnostics are best effort
}

// err is the error to exit with when capturing did not work out: a rule
// that found nothing or a session that could not be written.
func (c *capturer) err() error {
	if c.storeErr != nil {
		return fmt.Errorf("failed to store captured variables in session %q: %w", c.cfg.SessionName, c.storeErr)
	}
	if n := c.failed(); n > 0 {
		return fmt.Errorf("%d of %d captures failed", n, len(c.results))
	}
	return nil
}
