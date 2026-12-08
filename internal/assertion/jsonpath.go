package assertion

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// segment is one step of a JSON path.
type segment struct {
	key      string // object key (also the digits of an index)
	index    int    // array index, valid when numeric; negative counts from the end
	numeric  bool   // the segment is an integer literal and so also addresses arrays
	wildcard bool   // [*] or .*: every element / member value
}

// parsePath splits a JSON path into segments. Supported syntax:
//
//	a.b.c            dotted keys ("$" and "$." prefixes are optional)
//	a[0]  a.0        array index (also a numeric object key)
//	a[-1]            index from the end
//	a[*]  a.*        wildcard: all elements / member values
//	["a.b"]  ['x y'] quoted key; \" \' and \\ escape inside the quotes
func parsePath(path string) ([]segment, error) {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "$")
	if path == "" {
		return nil, nil
	}

	var segments []segment
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		segments = append(segments, plainSegment(cur.String()))
		cur.Reset()
	}

	for i := 0; i < len(path); i++ {
		switch path[i] {
		case '.':
			flush()
		case '[':
			flush()
			seg, next, err := parseBracket(path, i)
			if err != nil {
				return nil, err
			}
			segments = append(segments, seg)
			i = next
		default:
			cur.WriteByte(path[i])
		}
	}
	flush()
	return segments, nil
}

// parseBracket parses the bracket expression starting at path[open] == '['
// and returns the segment and the index of the closing ']'.
func parseBracket(path string, open int) (segment, int, error) {
	rest := path[open+1:]
	if rest == "" {
		return segment{}, 0, fmt.Errorf("unterminated '[' at position %d", open)
	}

	if q := rest[0]; q == '"' || q == '\'' {
		var key strings.Builder
		for j := 1; j < len(rest); j++ {
			switch rest[j] {
			case '\\':
				if j+1 < len(rest) {
					j++
					key.WriteByte(rest[j])
				}
			case q:
				if j+1 >= len(rest) || rest[j+1] != ']' {
					return segment{}, 0, fmt.Errorf("expected ']' after quoted key at position %d", open+1+j+1)
				}
				return segment{key: key.String()}, open + 1 + j + 1, nil
			default:
				key.WriteByte(rest[j])
			}
		}
		return segment{}, 0, fmt.Errorf("unterminated quoted key at position %d", open)
	}

	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return segment{}, 0, fmt.Errorf("unterminated '[' at position %d", open)
	}
	inner := strings.TrimSpace(rest[:end])
	if inner == "" {
		return segment{}, 0, fmt.Errorf("empty '[]' at position %d", open)
	}
	return plainSegment(inner), open + 1 + end, nil
}

// plainSegment classifies an unquoted token: "*" is a wildcard, an integer
// literal is an index, anything else is a key.
func plainSegment(tok string) segment {
	if tok == "*" {
		return segment{wildcard: true}
	}
	if n, err := strconv.Atoi(tok); err == nil {
		return segment{key: tok, index: n, numeric: true}
	}
	return segment{key: tok}
}

// resolve applies the path to doc and returns every matched value in
// document order (several only when the path has wildcards). An empty result
// means the path does not exist.
func resolve(doc any, segments []segment) []any {
	matches := []any{doc}
	for _, seg := range segments {
		var next []any
		for _, v := range matches {
			next = appendStep(next, v, seg)
		}
		if len(next) == 0 {
			return nil
		}
		matches = next
	}
	return matches
}

func appendStep(out []any, v any, seg segment) []any {
	switch t := v.(type) {
	case map[string]any:
		if seg.wildcard {
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				out = append(out, t[k])
			}
			return out
		}
		if child, ok := t[seg.key]; ok {
			out = append(out, child)
		}
	case []any:
		if seg.wildcard {
			return append(out, t...)
		}
		if !seg.numeric {
			return out
		}
		idx := seg.index
		if idx < 0 {
			idx += len(t)
		}
		if idx >= 0 && idx < len(t) {
			out = append(out, t[idx])
		}
	}
	return out
}

// decodeJSON parses body as a single JSON document. Numbers are kept as
// json.Number so large integers and decimals are not rounded through float64.
func decodeJSON(body string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after the JSON document")
	}
	return doc, nil
}

// stringify renders a JSON value for comparison: strings verbatim, numbers
// as written in the body, everything else as compact JSON.
func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("%v", v)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// valueEquals compares a decoded JSON value with the rule's expected text.
// Numbers compare exactly (arbitrary precision, 1.0 equals 1); everything
// else compares by its string form.
func valueEquals(v any, expected string) bool {
	if n, ok := v.(json.Number); ok {
		if a, ok := parseRat(n.String()); ok {
			if b, ok := parseRat(strings.TrimSpace(expected)); ok {
				return a.Cmp(b) == 0
			}
		}
	}
	return stringify(v) == expected
}

// parseRat parses a decimal number literal exactly. Literals with huge
// exponents are rejected so they cannot exhaust memory.
func parseRat(s string) (*big.Rat, bool) {
	if s == "" || len(s) > 400 {
		return nil, false
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exp, err := strconv.Atoi(strings.TrimPrefix(s[i+1:], "+"))
		if err != nil || exp > 400 || exp < -400 {
			return nil, false
		}
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

// jsonType names the JSON type of a decoded value.
func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", v)
}

// ParseJSON parses body as a single JSON document, keeping numbers exact
// (json.Number). Together with LookupPath and Literal it lets other packages
// reuse the path engine of the assertions.
func ParseJSON(body []byte) (any, error) {
	return decodeJSON(string(body))
}

// LookupPath applies a JSON path (see the supported syntax on parsePath) to
// a document returned by ParseJSON and returns every matched value in
// document order: one for plain paths, several for wildcards. No match is an
// empty result; a malformed path is an error.
func LookupPath(doc any, path string) ([]any, error) {
	segments, err := parsePath(path)
	if err != nil {
		return nil, err
	}
	return resolve(doc, segments), nil
}

// Literal renders a value returned by LookupPath as text: strings verbatim
// (unquoted), numbers exactly as written in the document, objects and arrays
// as compact JSON, booleans and null as true/false/null.
func Literal(v any) string {
	return stringify(v)
}
