package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"ilo-pana/internal/response"
)

// printOptions controls the CLI's human-readable diagnostics.
type printOptions struct {
	Verbose bool // show secrets unmasked, and the timing breakdown
	Timing  bool // show the timing breakdown
}

// printRequest writes the request as it was sent: request line, header
// fields sorted by name (one line per value) and the start of the body.
func printRequest(w io.Writer, r *Result, opts printOptions) {
	fmt.Fprintf(w, "\n→ %s %s\n", r.Request.Method, r.Request.URL)
	for _, h := range sortedFields(r.Request.Headers) {
		fmt.Fprintf(w, "→ %s: %s\n", h.Name, maskFor(h, opts.Verbose))
	}
	if len(r.Request.Body) > 0 {
		fmt.Fprintf(w, "→\n")
		switch {
		case isMultipart(r.Request.Headers):
			fmt.Fprintf(w, "→ (multipart body, %d bytes)\n", r.Request.BodySize)
		case !utf8.Valid(r.Request.Body):
			fmt.Fprintf(w, "→ (binary body, %d bytes)\n", r.Request.BodySize)
		default:
			body := r.Request.Body
			if pretty, ok := indentJSON(body); ok {
				body = pretty
			}
			for _, line := range strings.Split(string(body), "\n") {
				fmt.Fprintf(w, "→ %s\n", line)
			}
			if int64(len(r.Request.Body)) < r.Request.BodySize {
				fmt.Fprintf(w, "→ ... (%d bytes in total)\n", r.Request.BodySize)
			}
		}
	}
	fmt.Fprintln(w)
}

// printResponse writes the redirects that were followed, the status line
// with the elapsed time, the headers (sorted, one line per value) and, if
// asked for, the timing breakdown.
func printResponse(w io.Writer, r *Result, opts printOptions) {
	for _, hop := range r.Redirects {
		fmt.Fprintf(w, "↪ %d %s %s\n", hop.StatusCode, hop.Method, hop.URL)
	}
	fmt.Fprintf(w, "← %s %s (%.2fs)\n", r.Proto, r.Status, r.Elapsed.Seconds())
	for _, h := range r.Headers {
		fmt.Fprintf(w, "← %s: %s\n", h.Name, maskFor(h, opts.Verbose))
	}
	fmt.Fprintln(w)
	if opts.Timing || opts.Verbose {
		fmt.Fprintf(w, "← %s\n\n", formatTiming(r.Timing))
	}
	if len(r.Body) == 0 {
		fmt.Fprintln(w, "← (empty response body)")
	}
}

// printIncluded writes the status line and headers in the plain form of an
// HTTP response (what `curl -i` prints), followed by an empty line.
func printIncluded(w io.Writer, r *Result, verbose bool) {
	fmt.Fprintf(w, "%s %s\n", r.Proto, r.Status)
	for _, h := range r.Headers {
		fmt.Fprintf(w, "%s: %s\n", h.Name, maskFor(h, verbose))
	}
	fmt.Fprintln(w)
}

// writeBody writes the response body. On a terminal a JSON body is
// pretty-printed (unless raw); otherwise the bytes are written untouched so
// that pipes and files get exactly what the server sent.
func writeBody(w io.Writer, r *Result, raw bool) error {
	if len(r.Body) == 0 {
		return nil
	}
	data := r.Body
	terminal := isTerminal(w)
	if terminal && !raw && strings.Contains(strings.ToLower(r.ContentType), "json") {
		if pretty, ok := indentJSON(data); ok {
			data = pretty
		}
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	if terminal && data[len(data)-1] != '\n' {
		_, err := io.WriteString(w, "\n")
		return err
	}
	return nil
}

// isTerminal reports whether w is a character device (an interactive
// terminal), without needing a terminal library. It is a variable so tests
// can simulate a terminal.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func isMultipart(fields []Header) bool {
	for _, h := range fields {
		if strings.EqualFold(h.Name, "Content-Type") {
			return strings.HasPrefix(strings.ToLower(h.Value), "multipart/")
		}
	}
	return false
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
