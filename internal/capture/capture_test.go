package capture

import (
	"strings"
	"testing"
)

func input() Input {
	return Input{
		StatusCode: 201,
		Headers: []Header{
			{Name: "Content-Type", Value: "application/json"},
			{Name: "ETag", Value: `"abc123"`},
			{Name: "Set-Cookie", Value: "a=1"},
			{Name: "Set-Cookie", Value: "b=2"},
		},
		Body: []byte(`{
			"access_token": "tok-xyz",
			"id": 12345678901234567890,
			"price": 1.50,
			"ok": true,
			"none": null,
			"user": {"name": "ann", "tags": ["a", "b"]},
			"items": [{"id": 7}, {"id": 8}],
			"a.b": "dotted",
			"text": "order id=42 shipped, ref=A-9"
		}`),
	}
}

func TestExtract(t *testing.T) {
	tests := []struct {
		name   string
		rule   Rule
		wantOK bool
		want   string
	}{
		// json_path: exact literals
		{"string is unquoted", Rule{"V", SourceJSONPath, "access_token"}, true, "tok-xyz"},
		{"big integer stays exact", Rule{"V", SourceJSONPath, "id"}, true, "12345678901234567890"},
		{"decimal keeps its literal", Rule{"V", SourceJSONPath, "price"}, true, "1.50"},
		{"boolean", Rule{"V", SourceJSONPath, "ok"}, true, "true"},
		{"null", Rule{"V", SourceJSONPath, "none"}, true, "null"},
		{"object is compact json", Rule{"V", SourceJSONPath, "user"}, true, `{"name":"ann","tags":["a","b"]}`},
		{"array is compact json", Rule{"V", SourceJSONPath, "user.tags"}, true, `["a","b"]`},
		{"nested and index", Rule{"V", SourceJSONPath, "items[1].id"}, true, "8"},
		{"negative index", Rule{"V", SourceJSONPath, "items[-1].id"}, true, "8"},
		{"quoted key", Rule{"V", SourceJSONPath, `["a.b"]`}, true, "dotted"},
		{"wildcard takes the first match", Rule{"V", SourceJSONPath, "items[*].id"}, true, "7"},
		{"root", Rule{"V", SourceJSONPath, "$.user.name"}, true, "ann"},
		{"missing path", Rule{"V", SourceJSONPath, "nope"}, false, ""},
		{"malformed path", Rule{"V", SourceJSONPath, "items[0"}, false, ""},
		// header
		{"header is case-insensitive", Rule{"V", SourceHeader, "etag"}, true, `"abc123"`},
		{"first value of a repeated header", Rule{"V", SourceHeader, "Set-Cookie"}, true, "a=1"},
		{"missing header", Rule{"V", SourceHeader, "X-Nope"}, false, ""},
		// status
		{"status", Rule{"V", SourceStatus, ""}, true, "201"},
		{"status ignores the expression", Rule{"V", SourceStatus, "whatever"}, true, "201"},
		// body_regex
		{"first group", Rule{"V", SourceBodyRegex, `id=(\d+)`}, true, "42"},
		{"whole match without group", Rule{"V", SourceBodyRegex, `ref=[A-Z]-\d`}, true, "ref=A-9"},
		{"only the first group counts", Rule{"V", SourceBodyRegex, `id=(\d+) (\w+)`}, true, "42"},
		{"no match", Rule{"V", SourceBodyRegex, `zzz(\d+)`}, false, ""},
		{"group that did not participate", Rule{"V", SourceBodyRegex, `(zzz)?order`}, false, ""},
		{"invalid regexp", Rule{"V", SourceBodyRegex, `([`}, false, ""},
		// rule validation
		{"invalid variable name", Rule{"1bad", SourceStatus, ""}, false, ""},
		{"name with a dash", Rule{"a-b", SourceStatus, ""}, false, ""},
		{"unknown source", Rule{"V", "cookie", "x"}, false, ""},
		{"header without a name", Rule{"V", SourceHeader, ""}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, results := Extract(input(), []Rule{tt.rule})
			if len(results) != 1 {
				t.Fatalf("results = %+v", results)
			}
			r := results[0]
			if r.OK != tt.wantOK || r.Value != tt.want || r.Variable != tt.rule.Variable {
				t.Errorf("result = %+v, want OK=%v Value=%q", r, tt.wantOK, tt.want)
			}
			if r.Message == "" {
				t.Error("every result explains itself")
			}
			if tt.wantOK {
				if values[tt.rule.Variable] != tt.want {
					t.Errorf("values = %v", values)
				}
			} else if len(values) != 0 {
				t.Errorf("a failed rule must not produce a value: %v", values)
			}
		})
	}
}

func TestExtract_ManyRulesIndependentAndOrdered(t *testing.T) {
	rules := []Rule{
		{"TOKEN", SourceJSONPath, "access_token"},
		{"MISSING", SourceJSONPath, "nope"},
		{"ETAG", SourceHeader, "ETag"},
		{"TOKEN", SourceStatus, ""}, // a later rule for the same variable wins
	}
	values, results := Extract(input(), rules)
	if len(results) != 4 || !results[0].OK || results[1].OK || !results[2].OK || !results[3].OK {
		t.Fatalf("results = %+v", results)
	}
	if values["TOKEN"] != "201" || values["ETAG"] != `"abc123"` || len(values) != 2 {
		t.Errorf("values = %v", values)
	}
}

func TestExtract_NonJSONBodyOnlyFailsJSONRules(t *testing.T) {
	in := Input{StatusCode: 200, Body: []byte("plain id=5")}
	values, results := Extract(in, []Rule{
		{"A", SourceJSONPath, "x"},
		{"B", SourceBodyRegex, `id=(\d)`},
	})
	if results[0].OK || !strings.Contains(results[0].Message, "not valid JSON") {
		t.Errorf("json rule = %+v", results[0])
	}
	if !results[1].OK || values["B"] != "5" {
		t.Errorf("regex rule = %+v, values %v", results[1], values)
	}
}

func TestExtract_NoRulesAndEmptyBody(t *testing.T) {
	values, results := Extract(Input{}, nil)
	if len(values) != 0 || len(results) != 0 {
		t.Errorf("got %v, %v", values, results)
	}
	_, results = Extract(Input{}, []Rule{{"A", SourceJSONPath, "x"}})
	if results[0].OK {
		t.Errorf("empty body: %+v", results[0])
	}
}

func TestParseSpec(t *testing.T) {
	tests := []struct {
		spec string
		want Rule
	}{
		{"TOKEN=json:access_token", Rule{"TOKEN", SourceJSONPath, "access_token"}},
		{"TOKEN=json_path:data.items[0].id", Rule{"TOKEN", SourceJSONPath, "data.items[0].id"}},
		{"ETAG=header:ETag", Rule{"ETAG", SourceHeader, "ETag"}},
		{"CODE=status", Rule{"CODE", SourceStatus, ""}},
		{"CODE=STATUS:ignored", Rule{"CODE", SourceStatus, "ignored"}},
		{`ID=regex:id=(\d+)`, Rule{"ID", SourceBodyRegex, `id=(\d+)`}},
		{`T=body_regex:a:b=c`, Rule{"T", SourceBodyRegex, `a:b=c`}},
		{"ROOT=json:", Rule{"ROOT", SourceJSONPath, ""}},
	}
	for _, tt := range tests {
		got, err := ParseSpec(tt.spec)
		if err != nil || got != tt.want {
			t.Errorf("ParseSpec(%q) = %+v, %v; want %+v", tt.spec, got, err, tt.want)
		}
	}
	for _, bad := range []string{"", "TOKEN", "=json:x", "TOKEN=", "TOKEN=nope:x", "1X=json:a", "A-B=json:a", "H=header:", `R=regex:([`} {
		if _, err := ParseSpec(bad); err == nil {
			t.Errorf("ParseSpec(%q) should fail", bad)
		}
	}
}

func TestSources(t *testing.T) {
	seen := map[Source]bool{}
	for _, info := range Sources() {
		seen[info.Source] = true
		if info.Label == "" || info.Description == "" || info.CLIName == "" {
			t.Errorf("incomplete source info: %+v", info)
		}
		if info.UsesExpression != (info.ExpressionHint != "") {
			t.Errorf("%s: UsesExpression and ExpressionHint disagree: %+v", info.Source, info)
		}
		// Every advertised source works: its CLI name parses back to it.
		spec := "X=" + info.CLIName
		if info.UsesExpression {
			spec += ":" + info.ExpressionHint
		}
		if rule, err := ParseSpec(spec); err != nil || rule.Source != info.Source {
			t.Errorf("ParseSpec(%q) = %+v, %v", spec, rule, err)
		}
	}
	for _, want := range []Source{SourceJSONPath, SourceHeader, SourceStatus, SourceBodyRegex} {
		if !seen[want] {
			t.Errorf("Sources() is missing %q", want)
		}
	}
}
