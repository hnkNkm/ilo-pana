package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"ilo-pana/internal/response"
)

// printOptions controls the CLI's human-readable output.
type printOptions struct {
	Verbose bool // show secrets unmasked, and the timing breakdown
	Timing  bool // show the timing breakdown
}

// printResult writes a human-readable account of a request and its result.
func printResult(w io.Writer, r *Result, opts printOptions, responded bool) {
	verbose := opts.Verbose
	fmt.Fprintf(w, "\n→ %s %s\n", r.Request.Method, r.Request.URL)
	for _, h := range sortedFields(r.Request.Headers) {
		fmt.Fprintf(w, "→ %s: %s\n", h.Name, maskFor(h, verbose))
	}
	if len(r.Request.Body) > 0 {
		fmt.Fprintf(w, "→\n")
		if pretty, ok := indentJSON(r.Request.Body); ok {
			for _, line := range strings.Split(string(pretty), "\n") {
				fmt.Fprintf(w, "→ %s\n", line)
			}
		} else if utf8.Valid(r.Request.Body) {
			fmt.Fprintf(w, "→ %s\n", r.Request.Body)
		} else {
			fmt.Fprintf(w, "→ (binary body, %d bytes)\n", r.Request.BodySize)
		}
	}
	fmt.Fprintln(w)
	if !responded {
		return
	}

	fmt.Fprintf(w, "← %s %s (%.2fs)\n", r.Proto, r.Status, r.Elapsed.Seconds())
	for _, h := range r.Headers {
		fmt.Fprintf(w, "← %s: %s\n", h.Name, maskFor(h, verbose))
	}
	fmt.Fprintln(w)
	if opts.Timing || opts.Verbose {
		fmt.Fprintf(w, "← %s\n\n", formatTiming(r.Timing))
	}

	if len(r.Body) == 0 {
		fmt.Fprintln(w, "← (empty response body)")
		return
	}
	if pretty, ok := indentJSON(r.Body); ok && strings.Contains(r.ContentType, "application/json") {
		fmt.Fprintln(w, string(pretty))
		return
	}
	fmt.Fprintln(w, string(r.Body))
}

func maskFor(h Header, verbose bool) string {
	if verbose {
		return h.Value
	}
	return response.MaskValue(h.Name, h.Value)
}

// sortedFields returns the fields ordered by name (stable for equal names).
func sortedFields(fields []Header) []Header {
	out := append([]Header(nil), fields...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// indentJSON re-indents a JSON document, keeping its key order.
func indentJSON(data []byte) ([]byte, bool) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, bytes.TrimSpace(data), "", "  "); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

// formatTiming renders a timing breakdown on one line, leaving out the
// connection phases that did not happen (IP host, reused connection, HTTP).
func formatTiming(t Timing) string {
	var parts []string
	add := func(label string, d time.Duration, always bool) {
		if d > 0 || always {
			parts = append(parts, fmt.Sprintf("%s %s", label, formatDuration(d)))
		}
	}
	add("dns", t.DNS, false)
	add("connect", t.Connect, false)
	add("tls", t.TLS, false)
	add("first byte", t.FirstByte, true)
	add("download", t.Download, true)
	add("total", t.Total, true)
	return "timing: " + strings.Join(parts, " | ")
}

// formatDuration renders a duration in milliseconds with a decimal when
// small, e.g. "0.4ms", "12ms", "1250ms".
func formatDuration(d time.Duration) string {
	ms := float64(d) / float64(time.Millisecond)
	if ms < 10 {
		return fmt.Sprintf("%.1fms", ms)
	}
	return fmt.Sprintf("%.0fms", ms)
}
