package assertion

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"ilo-pana/internal/response"
)

func run(t *testing.T, data *response.ResponseData, rule Rule) Result {
	t.Helper()
	results := Evaluate(data, []Rule{rule})
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	return results[0]
}

func expect(t *testing.T, data *response.ResponseData, rule Rule, passed bool) Result {
	t.Helper()
	r := run(t, data, rule)
	if r.Passed != passed {
		t.Errorf("%s target=%q expected=%q: passed = %v, want %v (message: %s)", rule.Kind, rule.Target, rule.Expected, r.Passed, passed, r.Message)
	}
	return r
}

func jsonData(body string) *response.ResponseData {
	return &response.ResponseData{StatusCode: 200, Body: body}
}

func TestJSONPathNumbersAreExact(t *testing.T) {
	data := jsonData(`{"id": 12345678901234567890, "price": 1.50, "exp": 1e2, "neg": -0.0, "huge": 1e999999999, "s": "12"}`)
	tests := []struct {
		target, expected string
		passed           bool
	}{
		{"id", "12345678901234567890", true},
		{"id", "12345678901234567000", false}, // what float64 rounding used to produce
		{"price", "1.5", true},
		{"price", "1.50", true},
		{"price", "1.51", false},
		{"exp", "100", true},
		{"neg", "0", true},
		{"huge", "1", false}, // must neither hang nor match
		{"s", "12", true},
		{"s", "12.0", false}, // strings compare as strings
	}
	for _, tt := range tests {
		expect(t, data, Rule{Kind: KindJSONPathEquals, Target: tt.target, Expected: tt.expected}, tt.passed)
	}
	// contains sees the number as written in the body.
	expect(t, data, Rule{Kind: KindJSONPathContains, Target: "id", Expected: "7890"}, true)
	expect(t, data, Rule{Kind: KindJSONPathContains, Target: "price", Expected: "1.50"}, true)
}

func TestBodyIsParsedOnce(t *testing.T) {
	ev := &evaluator{data: jsonData(`{"a": 1}`)}
	first, err := ev.json()
	if err != nil {
		t.Fatal(err)
	}
	second, _ := ev.json()
	if reflect.ValueOf(first).Pointer() != reflect.ValueOf(second).Pointer() {
		t.Error("json() re-parsed the body instead of reusing the document")
	}

	// The cache also holds failures.
	bad := &evaluator{data: jsonData(`nope`)}
	if _, err := bad.json(); err == nil {
		t.Fatal("expected a parse error")
	}
	if !bad.parsed {
		t.Error("a failed parse must be cached too")
	}
}

func TestJSONPathSyntax(t *testing.T) {
	data := jsonData(`{
		"a.b": "dotted", "x y": "spaced", "it's": "quote",
		"list": [10, 20, 30],
		"users": [{"name": "ann", "age": 30}, {"name": "bob", "age": 30}, {"name": "cy", "age": 31}],
		"empty": []
	}`)

	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `["a.b"]`, Expected: "dotted"}, true)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `$['x y']`, Expected: "spaced"}, true)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `["it's"]`, Expected: "quote"}, true)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `list[-1]`, Expected: "30"}, true)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `list[-3]`, Expected: "10"}, true)
	expect(t, data, Rule{Kind: KindJSONPathExists, Target: `list[-4]`}, false)
	expect(t, data, Rule{Kind: KindJSONPathExists, Target: `list[3]`}, false)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `users[-1].name`, Expected: "cy"}, true)

	// Wildcards: exists/contains are "any", equals/length/type are "all".
	expect(t, data, Rule{Kind: KindJSONPathExists, Target: `users[*].name`}, true)
	expect(t, data, Rule{Kind: KindJSONPathExists, Target: `users[*].email`}, false)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `users[*].age`, Expected: "30"}, false)
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `users[0:2]`, Expected: "x"}, false)
	expect(t, data, Rule{Kind: KindJSONPathContains, Target: `users[*].name`, Expected: "ob"}, true)
	expect(t, data, Rule{Kind: KindJSONPathContains, Target: `users[*].name`, Expected: "zz"}, false)
	expect(t, data, Rule{Kind: KindJSONPathType, Target: `users[*].age`, Expected: "number"}, true)
	expect(t, data, Rule{Kind: KindJSONPathType, Target: `users[*].name`, Expected: "number"}, false)
	expect(t, data, Rule{Kind: KindJSONPathLength, Target: `users[*].name`, Expected: ">=2"}, true)
	expect(t, data, Rule{Kind: KindJSONPathLength, Target: `users[*].name`, Expected: ">2"}, false)
	// A wildcard over an empty array matches nothing: equals must not pass vacuously.
	expect(t, data, Rule{Kind: KindJSONPathEquals, Target: `empty[*]`, Expected: "x"}, false)
	expect(t, data, Rule{Kind: KindJSONPathNotExists, Target: `empty[*]`}, true)

	// Object wildcard visits member values.
	expect(t, jsonData(`{"m": {"p": 1, "q": 1}}`), Rule{Kind: KindJSONPathEquals, Target: `m.*`, Expected: "1"}, true)

	// A malformed path is a failed result with an explanation, not a panic.
	r := expect(t, data, Rule{Kind: KindJSONPathExists, Target: `list[0`}, false)
	if !strings.Contains(r.Message, "invalid JSON path") {
		t.Errorf("message = %q", r.Message)
	}
}

func TestJSONPathNotExists(t *testing.T) {
	data := jsonData(`{"a": {"b": null}}`)
	expect(t, data, Rule{Kind: KindJSONPathNotExists, Target: "a.c"}, true)
	expect(t, data, Rule{Kind: KindJSONPathNotExists, Target: "a.b"}, false) // null exists
	expect(t, data, Rule{Kind: KindJSONPathNotExists, Target: "a"}, false)
	expect(t, jsonData("not json"), Rule{Kind: KindJSONPathNotExists, Target: "a"}, true)
}

func TestJSONPathLength(t *testing.T) {
	data := jsonData(`{"arr": [1,2,3], "str": "héllo", "obj": {"a":1,"b":2}, "n": 5, "nul": null}`)
	tests := []struct {
		target, expected string
		passed           bool
	}{
		{"arr", "3", true}, {"arr", "2", false},
		{"arr", ">2", true}, {"arr", ">3", false},
		{"arr", "<4", true}, {"arr", "<3", false},
		{"arr", ">=3", true}, {"arr", ">=4", false},
		{"arr", "<=3", true}, {"arr", "<=2", false},
		{"arr", " >= 3 ", true},
		{"arr", "=3", true},
		{"str", "5", true}, // characters, not bytes
		{"obj", "2", true},
		{"n", "1", false},   // numbers have no length
		{"nul", "0", false}, // neither does null
		{"missing", "0", false},
		{"arr", "", false},
		{"arr", "abc", false},
		{"arr", ">-1", false},
	}
	for _, tt := range tests {
		expect(t, data, Rule{Kind: KindJSONPathLength, Target: tt.target, Expected: tt.expected}, tt.passed)
	}
	if r := run(t, data, Rule{Kind: KindJSONPathLength, Target: "arr", Expected: "abc"}); !strings.Contains(r.Message, "invalid length expression") {
		t.Errorf("message = %q", r.Message)
	}
	expect(t, data, Rule{Kind: KindJSONPathLength, Target: "$", Expected: "5"}, true) // root object has 5 members
}

func TestJSONPathType(t *testing.T) {
	data := jsonData(`{"s": "x", "n": 1.5, "i": 7, "t": true, "z": null, "a": [], "o": {}}`)
	for target, typ := range map[string]string{"s": "string", "n": "number", "i": "number", "t": "boolean", "z": "null", "a": "array", "o": "object"} {
		expect(t, data, Rule{Kind: KindJSONPathType, Target: target, Expected: typ}, true)
		expect(t, data, Rule{Kind: KindJSONPathType, Target: target, Expected: "NUMBER "}, typ == "number")
	}
	expect(t, data, Rule{Kind: KindJSONPathType, Target: "s", Expected: "integer"}, false)
	if r := run(t, data, Rule{Kind: KindJSONPathType, Target: "s", Expected: "integer"}); !strings.Contains(r.Message, "invalid type") {
		t.Errorf("message = %q", r.Message)
	}
	expect(t, data, Rule{Kind: KindJSONPathType, Target: "missing", Expected: "null"}, false)
}

func TestHeaderRules(t *testing.T) {
	data := &response.ResponseData{
		StatusCode: 200,
		Headers: []response.Header{
			{Name: "Content-Type", Value: "application/json; charset=utf-8"},
			{Name: "Set-Cookie", Value: "sessio***MASKED***"},
			{Name: "X-Empty", Value: ""},
			{Name: "X-Multi", Value: "a"},
			{Name: "x-multi", Value: "b"},
		},
	}
	expect(t, data, Rule{Kind: KindHeaderExists, Target: "content-type"}, true)
	expect(t, data, Rule{Kind: KindHeaderExists, Target: "CONTENT-TYPE"}, true)
	expect(t, data, Rule{Kind: KindHeaderExists, Target: "X-Empty"}, true)
	expect(t, data, Rule{Kind: KindHeaderExists, Target: "X-Missing"}, false)
	expect(t, data, Rule{Kind: KindHeaderEquals, Target: "content-type", Expected: "application/json; charset=utf-8"}, true)
	expect(t, data, Rule{Kind: KindHeaderEquals, Target: "content-type", Expected: "application/json"}, false)
	expect(t, data, Rule{Kind: KindHeaderEquals, Target: "x-empty", Expected: ""}, true)
	expect(t, data, Rule{Kind: KindHeaderContains, Target: "Content-Type", Expected: "json"}, true)
	expect(t, data, Rule{Kind: KindHeaderContains, Target: "Content-Type", Expected: "xml"}, false)
	expect(t, data, Rule{Kind: KindHeaderEquals, Target: "X-Missing", Expected: ""}, false)

	// A header sent twice is one list value, in received order.
	expect(t, data, Rule{Kind: KindHeaderEquals, Target: "X-Multi", Expected: "a, b"}, true)
	expect(t, data, Rule{Kind: KindHeaderContains, Target: "x-multi", Expected: "b"}, true)

	r := expect(t, data, Rule{Kind: KindHeaderEquals, Target: "set-cookie", Expected: "session=abc123"}, false)
	if !strings.Contains(r.Message, "masked") {
		t.Errorf("message should explain the masked value: %q", r.Message)
	}

	// No headers at all must not panic.
	expect(t, jsonData("{}"), Rule{Kind: KindHeaderExists, Target: "Content-Type"}, false)
}

func TestBodyMatches(t *testing.T) {
	data := jsonData(`{"id": "ab-1234", "name": "Pikachu"}`)
	expect(t, data, Rule{Kind: KindBodyMatches, Target: `"id":\s*"[a-z]{2}-\d+"`}, true)
	expect(t, data, Rule{Kind: KindBodyMatches, Target: `(?i)pikachu`}, true)
	expect(t, data, Rule{Kind: KindBodyMatches, Target: `^\{`}, true)
	expect(t, data, Rule{Kind: KindBodyMatches, Target: `raichu`}, false)
	r := expect(t, data, Rule{Kind: KindBodyMatches, Target: `([`}, false)
	if !strings.Contains(r.Message, "invalid regular expression") {
		t.Errorf("message = %q", r.Message)
	}
}

func TestResponseTimeBelow(t *testing.T) {
	data := &response.ResponseData{StatusCode: 200, ElapsedMs: 250}
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: "300"}, true)
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: " 251 "}, true)
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: "250"}, false) // strictly below
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: "100"}, false)
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: "fast"}, false)
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: "-5"}, false)
	expect(t, data, Rule{Kind: KindResponseTimeBelow, Target: ""}, false)
}

func TestKinds(t *testing.T) {
	kinds := Kinds()
	seen := map[Kind]bool{}
	for _, k := range kinds {
		if seen[k.Kind] {
			t.Errorf("duplicate kind %q", k.Kind)
		}
		seen[k.Kind] = true
		if k.Description == "" {
			t.Errorf("kind %q has no description", k.Kind)
		}
		// Every listed kind must be one Evaluate understands.
		r := run(t, jsonData("{}"), Rule{Kind: k.Kind})
		if strings.Contains(r.Message, "unknown assertion kind") {
			t.Errorf("kind %q listed but not evaluated", k.Kind)
		}
	}
	for _, want := range []Kind{
		KindStatusEquals, KindStatusRange, KindBodyContains, KindBodyNotContains, KindJSONPathExists, KindJSONPathEquals,
		KindJSONPathContains, KindJSONPathNotExists, KindJSONPathLength, KindJSONPathType, KindHeaderExists,
		KindHeaderEquals, KindHeaderContains, KindBodyMatches, KindResponseTimeBelow,
	} {
		if !seen[want] {
			t.Errorf("Kinds() is missing %q", want)
		}
	}

	byKind := map[Kind]KindInfo{}
	for _, k := range kinds {
		byKind[k.Kind] = k
	}
	if !byKind[KindJSONPathEquals].UsesExpected || byKind[KindJSONPathExists].UsesExpected || !byKind[KindHeaderExists].UsesTarget {
		t.Errorf("target/expected flags are wrong: %+v", byKind)
	}
}

func TestRuleAndResultJSONShapeIsStable(t *testing.T) {
	b, err := json.Marshal(Result{Rule: Rule{Name: "n", Kind: KindStatusEquals, Target: "200", Expected: "x"}, Passed: true, Message: "m"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rule":{"name":"n","kind":"status_equals","target":"200","expected":"x"},"passed":true,"message":"m"}`
	if string(b) != want {
		t.Errorf("JSON = %s, want %s", b, want)
	}
}

func TestParseSpec(t *testing.T) {
	tests := []struct {
		spec string
		want Rule
	}{
		{"status_equals:200", Rule{Name: "status_equals:200", Kind: KindStatusEquals, Target: "200"}},
		{"json_path_equals:data.id=42", Rule{Name: "json_path_equals:data.id=42", Kind: KindJSONPathEquals, Target: "data.id", Expected: "42"}},
		{"json_path_equals:a.b=x=y", Rule{Name: "json_path_equals:a.b=x=y", Kind: KindJSONPathEquals, Target: "a.b", Expected: "x=y"}}, // split at the first '='
		{`json_path_equals:["a\=b"]=1`, Rule{Name: `json_path_equals:["a\=b"]=1`, Kind: KindJSONPathEquals, Target: `["a=b"]`, Expected: "1"}},
		{"json_path_equals:a=", Rule{Name: "json_path_equals:a=", Kind: KindJSONPathEquals, Target: "a", Expected: ""}},
		{"header_exists:Content-Type", Rule{Name: "header_exists:Content-Type", Kind: KindHeaderExists, Target: "Content-Type"}},
		{"header_equals:X-Mode=a:b", Rule{Name: "header_equals:X-Mode=a:b", Kind: KindHeaderEquals, Target: "X-Mode", Expected: "a:b"}},
		{"response_time_below:500", Rule{Name: "response_time_below:500", Kind: KindResponseTimeBelow, Target: "500"}},
		// Kinds without an expected value keep '=' and backslashes in TARGET.
		{`body_contains:a=b\=c`, Rule{Name: `body_contains:a=b\=c`, Kind: KindBodyContains, Target: `a=b\=c`}},
		{`body_matches:^id=\d+$`, Rule{Name: `body_matches:^id=\d+$`, Kind: KindBodyMatches, Target: `^id=\d+$`}},
		{"json_path_exists:$", Rule{Name: "json_path_exists:$", Kind: KindJSONPathExists, Target: "$"}},
	}
	for _, tt := range tests {
		got, err := ParseSpec(tt.spec)
		if err != nil {
			t.Errorf("ParseSpec(%q) error = %v", tt.spec, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseSpec(%q) = %+v, want %+v", tt.spec, got, tt.want)
		}
	}

	for _, bad := range []string{"", "status_equals", "nonsense:1", "json_path_equals:data.id", "json_path_length:arr", ":x"} {
		if _, err := ParseSpec(bad); err == nil {
			t.Errorf("ParseSpec(%q) should fail", bad)
		}
	}
	if _, err := ParseSpec("nonsense:1"); err == nil || !strings.Contains(err.Error(), "known: status_equals") {
		t.Errorf("unknown-kind error should list the known kinds: %v", err)
	}
	if _, err := ParseSpec("json_path_equals:data.id"); err == nil || !strings.Contains(err.Error(), "json_path_equals:TARGET=EXPECTED") {
		t.Errorf("missing-expected error should show the syntax: %v", err)
	}
}

func TestKindSyntax(t *testing.T) {
	want := map[Kind]string{
		KindStatusEquals:      "status_equals:TARGET",
		KindJSONPathEquals:    "json_path_equals:TARGET=EXPECTED",
		KindHeaderContains:    "header_contains:TARGET=EXPECTED",
		KindResponseTimeBelow: "response_time_below:TARGET",
	}
	for _, k := range Kinds() {
		if w, ok := want[k.Kind]; ok && k.Syntax() != w {
			t.Errorf("%s syntax = %q, want %q", k.Kind, k.Syntax(), w)
		}
		// Every advertised syntax must parse back to its kind.
		spec := strings.NewReplacer("TARGET", "x", "EXPECTED", "y").Replace(k.Syntax())
		if r, err := ParseSpec(spec); err != nil || r.Kind != k.Kind {
			t.Errorf("ParseSpec(%q) = %+v, %v", spec, r, err)
		}
	}
}
