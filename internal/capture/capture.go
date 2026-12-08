// Package capture extracts values from an HTTP response so that they can be
// used as {{VARIABLES}} in later requests (request chaining). It is pure: it
// knows nothing about clients, sessions or storage.
package capture

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/variables"
)

// Source says where a value is taken from.
type Source string

const (
	SourceJSONPath  Source = "json_path"  // Expression is a JSON path into the body
	SourceHeader    Source = "header"     // Expression is a header name (first value)
	SourceStatus    Source = "status"     // the status code; Expression is unused
	SourceBodyRegex Source = "body_regex" // Expression is a regexp; group 1 or the whole match
)

// Rule describes one value to capture.
type Rule struct {
	Variable   string `json:"variable"`
	Source     Source `json:"source"`
	Expression string `json:"expression,omitempty"`
}

// Header is one response header field.
type Header struct {
	Name  string
	Value string
}

// Input is the part of a response that captures look at.
type Input struct {
	StatusCode int
	Headers    []Header
	Body       []byte
}

// Result is the outcome of one rule.
type Result struct {
	Variable string `json:"variable"`
	OK       bool   `json:"ok"`
	Value    string `json:"value"`
	Message  string `json:"message"`
}

// Validate reports whether the rule is well formed: a variable name that
// {{NAME}} can refer to, a known source and, where needed, an expression.
func (r Rule) Validate() error {
	if !variables.IsValidName(r.Variable) {
		return fmt.Errorf("invalid variable name %q: must start with a letter or underscore and contain only letters, digits and underscores", r.Variable)
	}
	switch r.Source {
	case SourceStatus:
		return nil
	case SourceJSONPath, SourceHeader, SourceBodyRegex:
		if strings.TrimSpace(r.Expression) == "" && r.Source != SourceJSONPath {
			return fmt.Errorf("capture %s: the %s source needs an expression", r.Variable, r.Source)
		}
		if r.Source == SourceBodyRegex {
			if _, err := regexp.Compile(r.Expression); err != nil {
				return fmt.Errorf("capture %s: invalid regular expression %q: %v", r.Variable, r.Expression, err)
			}
		}
		return nil
	}
	return fmt.Errorf("capture %s: unknown source %q", r.Variable, r.Source)
}

// Extract applies the rules to the response. It returns the captured values
// (only successful rules; a later rule for the same variable wins) and one
// Result per rule, in rule order. A rule that cannot be applied fails with a
// message; it never panics and never affects the other rules.
//
// Values are exact text: a JSON number is its literal as written in the body
// (no float rounding), a string is unquoted, an object or array is compact
// JSON. A JSON path with a wildcard captures its first match.
func Extract(in Input, rules []Rule) (map[string]string, []Result) {
	values := make(map[string]string, len(rules))
	results := make([]Result, 0, len(rules))

	var doc any
	var docErr error
	parsed := false

	for _, rule := range rules {
		res := Result{Variable: rule.Variable}
		if err := rule.Validate(); err != nil {
			res.Message = err.Error()
			results = append(results, res)
			continue
		}

		switch rule.Source {
		case SourceStatus:
			res.Value, res.OK = strconv.Itoa(in.StatusCode), true
			res.Message = "status code"

		case SourceHeader:
			name := strings.TrimSpace(rule.Expression)
			if value, found := firstHeader(in.Headers, name); found {
				res.Value, res.OK = value, true
				res.Message = fmt.Sprintf("header %s", name)
			} else {
				res.Message = fmt.Sprintf("header %q not present", name)
			}

		case SourceJSONPath:
			if !parsed {
				doc, docErr = assertion.ParseJSON(in.Body)
				parsed = true
			}
			if docErr != nil {
				res.Message = fmt.Sprintf("response body is not valid JSON: %v", docErr)
				break
			}
			matches, err := assertion.LookupPath(doc, rule.Expression)
			switch {
			case err != nil:
				res.Message = fmt.Sprintf("invalid JSON path %q: %v", rule.Expression, err)
			case len(matches) == 0:
				res.Message = fmt.Sprintf("JSON path %q not found", rule.Expression)
			default:
				res.Value, res.OK = assertion.Literal(matches[0]), true
				res.Message = fmt.Sprintf("JSON path %q", rule.Expression)
			}

		case SourceBodyRegex:
			re := regexp.MustCompile(rule.Expression) // validated above
			match := re.FindSubmatch(in.Body)
			switch {
			case match == nil:
				res.Message = fmt.Sprintf("regular expression %q did not match the body", rule.Expression)
			case len(match) > 1 && match[1] == nil:
				res.Message = fmt.Sprintf("group 1 of %q did not take part in the match", rule.Expression)
			case len(match) > 1:
				res.Value, res.OK = string(match[1]), true
				res.Message = fmt.Sprintf("group 1 of /%s/", rule.Expression)
			default:
				res.Value, res.OK = string(match[0]), true
				res.Message = fmt.Sprintf("match of /%s/", rule.Expression)
			}
		}

		if res.OK {
			values[rule.Variable] = res.Value
		}
		results = append(results, res)
	}
	return values, results
}

func firstHeader(headers []Header, name string) (string, bool) {
	for _, h := range headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value, true
		}
	}
	return "", false
}

// ParseSpec parses the command-line form NAME=SOURCE:EXPRESSION, e.g.
// TOKEN=json:access_token, ETAG=header:ETag, ID=regex:id=(\d+) or
// CODE=status. SOURCE is json, header, status or regex (the full names
// json_path and body_regex are accepted too). The text after the first '='
// is split at the first ':'; EXPRESSION may contain further '=' and ':'.
func ParseSpec(spec string) (Rule, error) {
	name, rest, ok := strings.Cut(spec, "=")
	if !ok || name == "" {
		return Rule{}, fmt.Errorf("invalid capture %q: expected NAME=SOURCE:EXPRESSION (sources: json, header, status, regex)", spec)
	}
	sourceName, expr, _ := strings.Cut(rest, ":")

	var source Source
	switch strings.ToLower(sourceName) {
	case "json", "json_path":
		source = SourceJSONPath
	case "header":
		source = SourceHeader
	case "status":
		source = SourceStatus
	case "regex", "body_regex":
		source = SourceBodyRegex
	default:
		return Rule{}, fmt.Errorf("invalid capture %q: unknown source %q (use json, header, status or regex)", spec, sourceName)
	}
	rule := Rule{Variable: name, Source: source, Expression: expr}
	if err := rule.Validate(); err != nil {
		return Rule{}, fmt.Errorf("invalid capture %q: %w", spec, err)
	}
	return rule, nil
}
