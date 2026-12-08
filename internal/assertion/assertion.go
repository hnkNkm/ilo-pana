// Package assertion evaluates validation rules against HTTP responses.
package assertion

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"ilo-pana/internal/response"
	"ilo-pana/internal/sensitive"
)

// Kind identifies the type of an assertion rule.
type Kind string

const (
	KindStatusEquals     Kind = "status_equals"
	KindStatusRange      Kind = "status_range" // e.g. "200-299" or "2xx"
	KindBodyContains     Kind = "body_contains"
	KindBodyNotContains  Kind = "body_not_contains"
	KindJSONPathExists   Kind = "json_path_exists"
	KindJSONPathEquals   Kind = "json_path_equals"
	KindJSONPathContains Kind = "json_path_contains"

	KindJSONPathNotExists Kind = "json_path_not_exists"
	KindJSONPathLength    Kind = "json_path_length"
	KindJSONPathType      Kind = "json_path_type"
	KindHeaderExists      Kind = "header_exists"
	KindHeaderEquals      Kind = "header_equals"
	KindHeaderContains    Kind = "header_contains"
	KindBodyMatches       Kind = "body_matches"
	KindResponseTimeBelow Kind = "response_time_below"
)

// Rule is a single assertion configured by the user.
type Rule struct {
	Name     string `json:"name"`
	Kind     Kind   `json:"kind"`
	Target   string `json:"target,omitempty"`   // JSON path, header name, status expression or regexp (see Kinds)
	Expected string `json:"expected,omitempty"` // expected value for equals/contains/length/type rules
}

// Result is the outcome of evaluating one rule.
type Result struct {
	Rule    Rule   `json:"rule"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

// KindInfo describes an assertion kind for UIs that let the user pick one.
type KindInfo struct {
	Kind         Kind   `json:"kind"`
	UsesTarget   bool   `json:"usesTarget"`
	UsesExpected bool   `json:"usesExpected"`
	Description  string `json:"description"`
}

// Syntax returns the command-line form of the kind, e.g.
// "json_path_equals:TARGET=EXPECTED" (see ParseSpec).
func (k KindInfo) Syntax() string {
	spec := string(k.Kind)
	if k.UsesTarget {
		spec += ":TARGET"
	}
	if k.UsesExpected {
		spec += "=EXPECTED"
	}
	return spec
}

// ParseSpec parses the command-line form of a rule, KIND:TARGET[=EXPECTED]:
//
//   - KIND is one of Kinds(). Everything after the first ':' belongs to the
//     rule.
//   - For kinds that use an expected value (json_path_equals, header_equals,
//     ...), the text is split at the first '=' that is not escaped; TARGET
//     is before it, EXPECTED after it (it may contain further '='). Write
//     "\=" for a literal '=' inside TARGET. The '=' is required, an empty
//     EXPECTED is written "TARGET=".
//   - For all other kinds the whole text is TARGET, '=' and '\' included
//     (body_contains:a=b searches for "a=b").
func ParseSpec(spec string) (Rule, error) {
	kindName, rest, ok := strings.Cut(spec, ":")
	if !ok {
		return Rule{}, fmt.Errorf("invalid assertion %q: expected KIND:TARGET[=EXPECTED]", spec)
	}
	var info *KindInfo
	for _, k := range Kinds() {
		if string(k.Kind) == kindName {
			k := k
			info = &k
			break
		}
	}
	if info == nil {
		names := make([]string, 0, len(Kinds()))
		for _, k := range Kinds() {
			names = append(names, string(k.Kind))
		}
		return Rule{}, fmt.Errorf("invalid assertion %q: unknown kind %q (known: %s)", spec, kindName, strings.Join(names, ", "))
	}

	rule := Rule{Name: spec, Kind: info.Kind}
	if !info.UsesExpected {
		rule.Target = rest
		return rule, nil
	}

	var target strings.Builder
	for i := 0; i < len(rest); i++ {
		switch {
		case rest[i] == '\\' && i+1 < len(rest) && rest[i+1] == '=':
			target.WriteByte('=')
			i++
		case rest[i] == '=':
			rule.Target = target.String()
			rule.Expected = rest[i+1:]
			return rule, nil
		default:
			target.WriteByte(rest[i])
		}
	}
	return Rule{}, fmt.Errorf("invalid assertion %q: %s needs an expected value, write %s", spec, info.Kind, info.Syntax())
}

// Kinds lists every supported assertion kind in display order.
func Kinds() []KindInfo {
	return []KindInfo{
		{KindStatusEquals, true, false, "Target: exact status code, e.g. 200."},
		{KindStatusRange, true, false, "Target: status range, e.g. 200-299 or 2xx."},
		{KindBodyContains, true, false, "Target: text the body must contain."},
		{KindBodyNotContains, true, false, "Target: text the body must not contain."},
		{KindBodyMatches, true, false, "Target: Go (RE2) regular expression that must match somewhere in the body."},
		{KindJSONPathExists, true, false, "Target: JSON path that must exist (with [*]: at least one match)."},
		{KindJSONPathNotExists, true, false, "Target: JSON path that must not exist."},
		{KindJSONPathEquals, true, true, "Target: JSON path; Expected: value. Numbers compare exactly. With [*]: every match must equal it."},
		{KindJSONPathContains, true, true, "Target: JSON path; Expected: substring of the value. With [*]: at least one match must contain it."},
		{KindJSONPathLength, true, true, "Target: JSON path of an array, string or object; Expected: N, >N, <N, >=N or <=N. With [*]: every match must satisfy it."},
		{KindJSONPathType, true, true, "Target: JSON path; Expected: string, number, boolean, null, array or object. With [*]: every match must have the type."},
		{KindHeaderExists, true, false, "Target: response header name (case-insensitive)."},
		{KindHeaderEquals, true, true, "Target: response header name (case-insensitive); Expected: exact value."},
		{KindHeaderContains, true, true, "Target: response header name (case-insensitive); Expected: substring of the value."},
		{KindResponseTimeBelow, true, false, "Target: limit in milliseconds; the response time must be below it."},
	}
}

// Evaluate runs every rule against the response and returns the results
// in rule order. A nil response fails all rules. The body is parsed as JSON
// at most once, however many JSON path rules there are.
//
// JSON path syntax: see parsePath (dots, [0], [-1], [*], ["quoted.key"]).
// A path with [*] can match several values: exists and contains pass when any
// match qualifies, while equals, length and type require every match to
// qualify (and at least one match to exist).
func Evaluate(data *response.ResponseData, rules []Rule) []Result {
	ev := &evaluator{data: data}
	results := make([]Result, 0, len(rules))
	for _, rule := range rules {
		results = append(results, ev.evaluate(rule))
	}
	return results
}

// evaluator evaluates rules against one response, caching the parsed body.
type evaluator struct {
	data   *response.ResponseData
	parsed bool
	doc    any
	docErr error
}

func (ev *evaluator) json() (any, error) {
	if !ev.parsed {
		ev.doc, ev.docErr = decodeJSON(ev.data.Body)
		ev.parsed = true
	}
	return ev.doc, ev.docErr
}

// lookupHeader finds a response header by case-insensitive name. It is the
// only place that knows how headers are stored in ResponseData. A header sent
// several times yields its values joined with ", " (the HTTP list form).
func lookupHeader(data *response.ResponseData, name string) (string, bool) {
	name = strings.TrimSpace(name)
	var values []string
	for _, h := range data.Headers {
		if strings.EqualFold(h.Name, name) {
			values = append(values, h.Value)
		}
	}
	if len(values) == 0 {
		return "", false
	}
	return strings.Join(values, ", "), true
}

func (ev *evaluator) evaluate(rule Rule) Result {
	result := Result{Rule: rule}
	data := ev.data
	if data == nil {
		result.Message = "no response to evaluate"
		return result
	}

	switch rule.Kind {
	case KindStatusEquals:
		want, err := strconv.Atoi(strings.TrimSpace(rule.Target))
		if err != nil {
			result.Message = fmt.Sprintf("invalid status expression %q", rule.Target)
			return result
		}
		result.Passed = data.StatusCode == want
		result.Message = fmt.Sprintf("status %d %s %d", data.StatusCode, passWord(result.Passed), want)
	case KindStatusRange:
		ok, msg := statusInRange(data.StatusCode, strings.TrimSpace(rule.Target))
		result.Passed, result.Message = ok, msg
	case KindBodyContains:
		result.Passed = strings.Contains(data.Body, rule.Target)
		result.Message = fmt.Sprintf("body %s contain %q", passWord(result.Passed), rule.Target)
	case KindBodyNotContains:
		result.Passed = !strings.Contains(data.Body, rule.Target)
		result.Message = fmt.Sprintf("body %s not contain %q", passWord(result.Passed), rule.Target)
	case KindBodyMatches:
		re, err := regexp.Compile(rule.Target)
		if err != nil {
			result.Message = fmt.Sprintf("invalid regular expression %q: %v", rule.Target, err)
			return result
		}
		result.Passed = re.MatchString(data.Body)
		result.Message = fmt.Sprintf("body %s match /%s/", passWord(result.Passed), rule.Target)
	case KindHeaderExists, KindHeaderEquals, KindHeaderContains:
		ev.evaluateHeader(&result)
	case KindResponseTimeBelow:
		limit, err := strconv.ParseInt(strings.TrimSpace(rule.Target), 10, 64)
		if err != nil || limit < 0 {
			result.Message = fmt.Sprintf("invalid time limit %q (milliseconds expected)", rule.Target)
			return result
		}
		result.Passed = data.ElapsedMs < limit
		verdict := "below"
		if !result.Passed {
			verdict = "not below"
		}
		result.Message = fmt.Sprintf("response time %d ms is %s %d ms", data.ElapsedMs, verdict, limit)
	case KindJSONPathExists, KindJSONPathNotExists, KindJSONPathEquals, KindJSONPathContains, KindJSONPathLength, KindJSONPathType:
		ev.evaluateJSONPath(&result)
	default:
		result.Message = fmt.Sprintf("unknown assertion kind %q", rule.Kind)
	}
	return result
}

func (ev *evaluator) evaluateHeader(result *Result) {
	rule := result.Rule
	value, found := lookupHeader(ev.data, rule.Target)
	if !found {
		result.Message = fmt.Sprintf("header %q not present", rule.Target)
		return
	}
	masked := ""
	if sensitive.IsSensitiveHeader(rule.Target) && strings.Contains(value, "***MASKED***") {
		masked = " (the value is masked in the response data)"
	}
	switch rule.Kind {
	case KindHeaderExists:
		result.Passed = true
		result.Message = fmt.Sprintf("header %q is present", rule.Target)
	case KindHeaderEquals:
		result.Passed = value == rule.Expected
		result.Message = fmt.Sprintf("header %q = %q (expected %q)%s", rule.Target, value, rule.Expected, masked)
	case KindHeaderContains:
		result.Passed = strings.Contains(value, rule.Expected)
		result.Message = fmt.Sprintf("header %q %s contain %q%s", rule.Target, passWord(result.Passed), rule.Expected, masked)
	}
}

func (ev *evaluator) evaluateJSONPath(result *Result) {
	rule := result.Rule
	doc, err := ev.json()
	if err != nil {
		if rule.Kind == KindJSONPathNotExists {
			// Nothing can exist in a body that is not JSON.
			result.Passed = true
			result.Message = fmt.Sprintf("JSON path %q does not exist (body is not JSON)", rule.Target)
			return
		}
		result.Message = fmt.Sprintf("response body is not valid JSON: %v", err)
		return
	}
	segments, err := parsePath(rule.Target)
	if err != nil {
		result.Message = fmt.Sprintf("invalid JSON path %q: %v", rule.Target, err)
		return
	}
	matches := resolve(doc, segments)

	if rule.Kind == KindJSONPathNotExists {
		result.Passed = len(matches) == 0
		result.Message = fmt.Sprintf("JSON path %q %s exist", rule.Target, passWord(!result.Passed))
		return
	}
	if len(matches) == 0 {
		result.Message = fmt.Sprintf("JSON path %q not found", rule.Target)
		return
	}

	switch rule.Kind {
	case KindJSONPathExists:
		result.Passed = true
		result.Message = fmt.Sprintf("JSON path %q exists", rule.Target)
	case KindJSONPathEquals:
		result.Passed = every(matches, func(v any) bool { return valueEquals(v, rule.Expected) })
		result.Message = fmt.Sprintf("JSON path %q = %s (expected %q)", rule.Target, describe(matches), rule.Expected)
	case KindJSONPathContains:
		result.Passed = some(matches, func(v any) bool { return strings.Contains(stringify(v), rule.Expected) })
		result.Message = fmt.Sprintf("JSON path %q %s contain %q (value %s)", rule.Target, passWord(result.Passed), rule.Expected, describe(matches))
	case KindJSONPathType:
		want := strings.ToLower(strings.TrimSpace(rule.Expected))
		switch want {
		case "string", "number", "boolean", "null", "array", "object":
		default:
			result.Message = fmt.Sprintf("invalid type %q (use string, number, boolean, null, array or object)", rule.Expected)
			return
		}
		result.Passed = every(matches, func(v any) bool { return jsonType(v) == want })
		result.Message = fmt.Sprintf("JSON path %q is %s (expected %s)", rule.Target, describeTypes(matches), want)
	case KindJSONPathLength:
		op, n, err := parseCountExpr(rule.Expected)
		if err != nil {
			result.Message = err.Error()
			return
		}
		lengths := make([]string, len(matches))
		result.Passed = true
		for i, v := range matches {
			l, ok := lengthOf(v)
			if !ok {
				result.Passed = false
				result.Message = fmt.Sprintf("JSON path %q has no length (it is %s)", rule.Target, jsonType(v))
				return
			}
			lengths[i] = strconv.Itoa(l)
			if !compareCount(l, op, n) {
				result.Passed = false
			}
		}
		result.Message = fmt.Sprintf("JSON path %q length %s (expected %s%d)", rule.Target, strings.Join(lengths, ", "), op, n)
	}
}

func every(values []any, pred func(any) bool) bool {
	for _, v := range values {
		if !pred(v) {
			return false
		}
	}
	return true
}

func some(values []any, pred func(any) bool) bool {
	for _, v := range values {
		if pred(v) {
			return true
		}
	}
	return false
}

// describe renders matched values for messages: the value itself, or a list
// for wildcard matches.
func describe(matches []any) string {
	if len(matches) == 1 {
		return stringify(matches[0])
	}
	parts := make([]string, len(matches))
	for i, v := range matches {
		parts[i] = stringify(v)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func describeTypes(matches []any) string {
	types := make([]string, len(matches))
	for i, v := range matches {
		types[i] = jsonType(v)
	}
	return strings.Join(types, ", ")
}

// lengthOf returns the length of an array, object (member count) or string
// (characters).
func lengthOf(v any) (int, bool) {
	switch t := v.(type) {
	case []any:
		return len(t), true
	case map[string]any:
		return len(t), true
	case string:
		return utf8.RuneCountInString(t), true
	}
	return 0, false
}

// parseCountExpr parses "N", ">N", "<N", ">=N" or "<=N" ("=N" and "==N" are
// accepted as aliases of "N"). The returned operator is one of = > < >= <=.
func parseCountExpr(raw string) (string, int, error) {
	expr := strings.TrimSpace(raw)
	op := "="
	for _, candidate := range []string{">=", "<=", "==", ">", "<", "="} {
		if rest, ok := strings.CutPrefix(expr, candidate); ok {
			op, expr = candidate, strings.TrimSpace(rest)
			break
		}
	}
	if op == "==" {
		op = "="
	}
	n, err := strconv.Atoi(expr)
	if err != nil || n < 0 {
		return "", 0, fmt.Errorf("invalid length expression %q (use N, >N, <N, >=N or <=N)", raw)
	}
	return op, n, nil
}

func compareCount(got int, op string, want int) bool {
	switch op {
	case ">":
		return got > want
	case "<":
		return got < want
	case ">=":
		return got >= want
	case "<=":
		return got <= want
	}
	return got == want
}

func passWord(passed bool) string {
	if passed {
		return "does"
	}
	return "does not"
}

// statusInRange checks a status code against "200-299", "2xx", or "200" style
// expressions. The first form is a closed range, "xx" matches any code
// starting with the given digit, and a bare number matches exactly.
func statusInRange(status int, expr string) (bool, string) {
	if i := strings.Index(expr, "-"); i > 0 {
		lo, err1 := strconv.Atoi(strings.TrimSpace(expr[:i]))
		hi, err2 := strconv.Atoi(strings.TrimSpace(expr[i+1:]))
		if err1 != nil || err2 != nil {
			return false, fmt.Sprintf("invalid status range %q", expr)
		}
		ok := status >= lo && status <= hi
		return ok, fmt.Sprintf("status %d %s in %d-%d", status, passWord(ok), lo, hi)
	}
	if strings.HasSuffix(expr, "xx") {
		digit := strings.TrimSuffix(expr, "xx")
		if len(digit) != 1 || digit < "0" || digit > "9" {
			return false, fmt.Sprintf("invalid status pattern %q", expr)
		}
		ok := strings.HasPrefix(strconv.Itoa(status), digit)
		return ok, fmt.Sprintf("status %d %s match %s", status, passWord(ok), expr)
	}
	want, err := strconv.Atoi(expr)
	if err != nil {
		return false, fmt.Sprintf("invalid status expression %q", expr)
	}
	ok := status == want
	return ok, fmt.Sprintf("status %d %s %d", status, passWord(ok), want)
}
