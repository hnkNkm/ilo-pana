package curl

import (
	"reflect"
	"strings"
	"testing"

	"ilo-pana/internal/config"
)

func hdr(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func TestParse(t *testing.T) {
	const form = "application/x-www-form-urlencoded"

	tests := []struct {
		name         string
		command      string
		want         Request
		wantWarnings []string // substrings, each must appear in some warning
		wantErr      bool
	}{
		{
			name:    "simple get",
			command: "curl https://api.example.com/users",
			want:    Request{Method: "GET", URL: "https://api.example.com/users", Headers: hdr()},
		},
		{
			name:    "post with headers and body",
			command: `curl -X POST 'https://api.example.com/users' -H 'Content-Type: application/json' -d '{"name":"alice"}'`,
			want: Request{
				Method:  "POST",
				URL:     "https://api.example.com/users",
				Headers: hdr("Content-Type", "application/json"),
				Body:    `{"name":"alice"}`,
			},
		},
		{
			name:    "quoted values with spaces and escapes",
			command: `curl -X POST 'https://example.com' -d 'it'\''s here' -H 'X-Auth: a b'`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("X-Auth", "a b", "Content-Type", form),
				Body:    "it's here",
			},
		},
		{
			name:    "double quotes",
			command: `curl "https://example.com" -d "hello \"world\""`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: `hello "world"`},
		},
		{
			name:    "empty quoted argument is an argument",
			command: `curl -H 'X-A: 1' -d '' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("X-A", "1", "Content-Type", form)},
		},
		{
			name:    "multi-line command with continuations",
			command: "curl 'https://example.com' \\\n  -H 'A: 1' \\\n  -H 'B: 2'",
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("A", "1", "B", "2")},
		},

		// --- body options ---
		{
			name:    "data sets urlencoded content type",
			command: `curl -d 'a=1' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "a=1"},
		},
		{
			name:    "explicit content type wins over the -d default (any case)",
			command: `curl -H 'content-type: application/json' -d '{}' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("content-type", "application/json"), Body: "{}"},
		},
		{
			name:    "multiple data flags concatenate with &",
			command: `curl -d 'a=1' -d 'b=2' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "a=1&b=2"},
		},
		{
			name:    "data-raw and data-binary and data-ascii",
			command: `curl --data-raw 'x=@y' --data-binary 'b=2' --data-ascii 'c=3' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "x=@y&b=2&c=3"},
		},
		{
			name:    "data-raw keeps a leading @ literal",
			command: `curl --data-raw '@not-a-file' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "@not-a-file"},
		},
		{
			name:         "data @file is not imported as a literal body",
			command:      `curl -d @body.json https://example.com`,
			want:         Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form)},
			wantWarnings: []string{"body.json"},
		},
		{
			name:         "data-binary @file warns",
			command:      `curl --data-binary @payload.bin https://example.com`,
			want:         Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form)},
			wantWarnings: []string{"payload.bin"},
		},
		{
			name:    "data-urlencode forms",
			command: `curl --data-urlencode 'a=b c&d' --data-urlencode '=x y' --data-urlencode 'plain text' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "a=b%20c%26d&x%20y&plain%20text"},
		},
		{
			name:    "data-urlencode as the only option is not mistaken for the url",
			command: `curl --data-urlencode a=b https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "a=b"},
		},
		{
			name:    "data-urlencode keeps unreserved characters",
			command: `curl --data-urlencode 'q=a-b_c.d~e/é' https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "q=a-b_c.d~e%2F%C3%A9"},
		},
		{
			name:         "data-urlencode name@file warns",
			command:      `curl --data-urlencode 'q@in.txt' https://example.com`,
			want:         Request{Method: "POST", URL: "https://example.com", Headers: hdr("Content-Type", form)},
			wantWarnings: []string{"in.txt"},
		},
		{
			name:    "json flag sets body, content type and accept",
			command: `curl --json '{"a":1}' https://example.com`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("Content-Type", "application/json", "Accept", "application/json"),
				Body:    `{"a":1}`,
			},
		},
		{
			name:    "json flag keeps explicit headers",
			command: `curl --json '{"a":1}' -H 'Accept: text/plain' -H 'Content-Type: application/vnd.api+json' https://example.com`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("Content-Type", "application/vnd.api+json", "Accept", "text/plain"),
				Body:    `{"a":1}`,
			},
		},
		{
			name:    "json flag respects a removed Accept header",
			command: `curl --json '{"a":1}' -H 'Accept:' https://example.com`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("Content-Type", "application/json"),
				Body:    `{"a":1}`,
			},
		},
		{
			name:    "multiple json flags concatenate with &",
			command: `curl --json '{"a":1}' --json '{"b":2}' https://example.com`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("Content-Type", "application/json", "Accept", "application/json"),
				Body:    `{"a":1}&{"b":2}`,
			},
		},
		{
			name:    "-G turns data into the query string of a GET",
			command: `curl -G -d q=1 -d r=2 https://example.com/search`,
			want:    Request{Method: "GET", URL: "https://example.com/search?q=1&r=2", Headers: hdr()},
		},
		{
			name:    "-G appends to an existing query",
			command: `curl --get --data-urlencode 'q=a b' 'https://example.com/s?x=1'`,
			want:    Request{Method: "GET", URL: "https://example.com/s?x=1&q=a%20b", Headers: hdr()},
		},
		{
			name:    "-G with -I stays HEAD",
			command: `curl -G -I -d q=1 https://example.com/s`,
			want:    Request{Method: "HEAD", URL: "https://example.com/s?q=1", Headers: hdr()},
		},

		// --- forms ---
		{
			name:    "form text fields become multipart",
			command: `curl -F name=alice -F 'bio=hello world' https://example.com/up`,
			want: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    hdr(),
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{{Key: "name", Value: "alice"}, {Key: "bio", Value: "hello world"}},
			},
		},
		{
			name:    "form file part keeps filename and type but no content",
			command: `curl -F 'avatar=@/home/me/a.png;type=image/png' -F 'doc=@C:\docs\r.pdf;filename=report.pdf' https://example.com/up`,
			want: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    hdr(),
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{
					{Key: "avatar", IsFile: true, FileName: "a.png", ContentType: "image/png"},
					{Key: "doc", IsFile: true, FileName: "report.pdf"},
				},
			},
			wantWarnings: []string{`"avatar"`, `"doc"`},
		},
		{
			name:    "form quoted content may contain semicolons",
			command: `curl -F 'note="a;b";type=text/plain' https://example.com/up`,
			want: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    hdr(),
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{{Key: "note", Value: "a;b", ContentType: "text/plain"}},
			},
		},
		{
			name:    "form-string takes @ literally",
			command: `curl --form-string 'at=@user' https://example.com/up`,
			want: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    hdr(),
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{{Key: "at", Value: "@user"}},
			},
		},
		{
			name:         "form value from file (<) is not imported",
			command:      `curl -F 'text=<in.txt' https://example.com/up`,
			want:         Request{Method: "POST", URL: "https://example.com/up", Headers: hdr(), BodyFormat: config.BodyFormatMultipart, FormFields: []config.FormField{{Key: "text"}}},
			wantWarnings: []string{"in.txt"},
		},
		{
			name:    "form drops a multipart content type header",
			command: `curl -H 'Content-Type: multipart/form-data' -F a=1 https://example.com/up`,
			want: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    hdr(),
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{{Key: "a", Value: "1"}},
			},
			wantWarnings: []string{"multipart"},
		},
		{
			name:         "form together with data warns",
			command:      `curl -F a=1 -d b=2 https://example.com/up`,
			want:         Request{Method: "POST", URL: "https://example.com/up", Headers: hdr(), BodyFormat: config.BodyFormatMultipart, FormFields: []config.FormField{{Key: "a", Value: "1"}}},
			wantWarnings: []string{"--data"},
		},

		// --- methods ---
		{
			name:    "attached short value -XPOST",
			command: `curl -XPOST https://example.com`,
			want:    Request{Method: "POST", URL: "https://example.com", Headers: hdr()},
		},
		{
			name:    "long option with equals",
			command: `curl --request=PUT --header='A: 1' --url=https://example.com`,
			want:    Request{Method: "PUT", URL: "https://example.com", Headers: hdr("A", "1")},
		},
		{
			name:    "explicit method wins over body inference",
			command: `curl -X GET -d 'a=1' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("Content-Type", form), Body: "a=1"},
		},
		{
			name:    "explicit method wins over -I",
			command: `curl -I -X GET https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr()},
		},
		{
			name:    "head flag",
			command: `curl -I https://example.com`,
			want:    Request{Method: "HEAD", URL: "https://example.com", Headers: hdr()},
		},
		{
			name:    "bundled short flags",
			command: `curl -sSLk -XDELETE -H'A: 1' https://example.com`,
			want:    Request{Method: "DELETE", URL: "https://example.com", Headers: hdr("A", "1")},
		},

		// --- credentials and convenience headers ---
		{
			name:    "basic auth",
			command: `curl -u 'alice:secret' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("Authorization", "Basic YWxpY2U6c2VjcmV0")},
		},
		{
			name:         "basic auth without password uses an empty password",
			command:      `curl -u alice https://example.com`,
			want:         Request{Method: "GET", URL: "https://example.com", Headers: hdr("Authorization", "Basic YWxpY2U6")},
			wantWarnings: []string{"alice"},
		},
		{
			name:    "oauth2 bearer",
			command: `curl --oauth2-bearer tok123 https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("Authorization", "Bearer tok123")},
		},
		{
			name:    "user agent and referer",
			command: `curl -A 'my-agent/1.0' -e 'https://ref.example' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("User-Agent", "my-agent/1.0", "Referer", "https://ref.example")},
		},
		{
			name:    "explicit header wins over -A regardless of order",
			command: `curl -H 'user-agent: custom' -A 'ignored' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("user-agent", "custom")},
		},
		{
			name:    "cookie string",
			command: `curl -b 'session=abc; theme=dark' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("Cookie", "session=abc; theme=dark")},
		},
		{
			name:         "cookie file is reported",
			command:      `curl -b cookies.txt https://example.com`,
			want:         Request{Method: "GET", URL: "https://example.com", Headers: hdr()},
			wantWarnings: []string{"cookies.txt"},
		},
		{
			name:    "empty header value removes header",
			command: `curl -H 'Accept:' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr()},
		},
		{
			name:    "later header replaces an earlier one of different case",
			command: `curl -H 'accept: a' -H 'Accept: b' https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("Accept", "b")},
		},

		// --- ignored flags ---
		{
			name:    "ignores transport and output flags silently",
			command: `curl -sS -L -k -v -i --compressed -o out.json https://example.com -H 'A: 1'`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("A", "1")},
		},
		{
			name:         "reports ignored options that change the request",
			command:      `curl --proxy http://p:8080 --max-time 5 https://example.com`,
			want:         Request{Method: "GET", URL: "https://example.com", Headers: hdr()},
			wantWarnings: []string{"--proxy", "--max-time"},
		},
		{
			name:    "url flag",
			command: `curl --url 'https://example.com/x'`,
			want:    Request{Method: "GET", URL: "https://example.com/x", Headers: hdr()},
		},
		{
			name:    "double dash ends options",
			command: `curl -H 'A: 1' -- https://example.com`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("A", "1")},
		},

		// --- quoting ---
		{
			name:    "bash ANSI-C quoting decodes escapes",
			command: `curl 'https://example.com' -H 'content-type: application/json' --data-raw $'{"a":"x\ny","q":"it\'s","u":"\u00e9\x41\101\t"}'`,
			want: Request{
				Method:  "POST",
				URL:     "https://example.com",
				Headers: hdr("content-type", "application/json"),
				Body:    "{\"a\":\"x\ny\",\"q\":\"it's\",\"u\":\"éAA\t\"}",
			},
		},
		{
			name:    "ANSI-C quoting in a header and joined with plain text",
			command: `curl https://example.com -H $'X-Note: line1\\line2' -H "X-Q: $'plain'"`,
			want:    Request{Method: "GET", URL: "https://example.com", Headers: hdr("X-Note", `line1\line2`, "X-Q", "$'plain'")},
		},
		{
			name:    "dollar sign elsewhere stays literal",
			command: `curl 'https://example.com/a$b' -H 'X: $HOME'`,
			want:    Request{Method: "GET", URL: "https://example.com/a$b", Headers: hdr("X", "$HOME")},
		},

		// --- errors ---
		{name: "no url", command: `curl -X GET`, wantErr: true},
		{name: "unterminated quote", command: `curl 'https://example.com`, wantErr: true},
		{name: "unterminated ANSI-C quote", command: `curl $'https://example.com`, wantErr: true},
		{name: "invalid header", command: `curl -H 'not-a-header' https://example.com`, wantErr: true},
		{name: "multiple urls", command: `curl https://a.com https://b.com`, wantErr: true},
		{name: "flag missing value", command: `curl -X`, wantErr: true},
		{name: "long flag missing value", command: `curl https://example.com --header`, wantErr: true},
		{name: "invalid form field", command: `curl -F novalue https://example.com`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.command)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Parse() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			warnings := got.Warnings
			got.Warnings = nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse() =\n  %+v\nwant\n  %+v", got, tt.want)
			}
			for _, sub := range tt.wantWarnings {
				found := false
				for _, w := range warnings {
					if strings.Contains(w, sub) {
						found = true
					}
				}
				if !found {
					t.Errorf("warnings %q lack %q", warnings, sub)
				}
			}
			if len(tt.wantWarnings) == 0 && len(warnings) > 0 {
				t.Errorf("unexpected warnings: %q", warnings)
			}
		})
	}
}

func TestTokenizeANSIC(t *testing.T) {
	tests := []struct{ in, want string }{
		{`$'a\nb'`, "a\nb"},
		{`$'\x41\x4a'`, "AJ"},
		{`$'\u20ac'`, "€"},
		{`$'\U0001F600'`, "😀"},
		{`$'\e[0m'`, "\x1b[0m"},
		{`$'tab\there'`, "tab\there"},
		{`$'\\'`, `\`},
		{`$'\''`, `'`},
		{`$'\q'`, `\q`},
		{`$'\cA'`, "\x01"},
		{`$'a'b"c"`, "abc"},
	}
	for _, tt := range tests {
		got, err := tokenize(tt.in)
		if err != nil || len(got) != 1 || got[0] != tt.want {
			t.Errorf("tokenize(%s) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestGenerate(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		want string
	}{
		{
			name: "plain get has no -X",
			req:  Request{Method: "GET", URL: "https://example.com/a"},
			want: "curl \\\n  'https://example.com/a'",
		},
		{
			name: "empty method is GET",
			req:  Request{URL: "https://example.com"},
			want: "curl \\\n  'https://example.com'",
		},
		{
			name: "GET with a body keeps GET",
			req:  Request{Method: "GET", URL: "https://example.com", Body: `{"q":1}`},
			want: "curl \\\n  -X GET \\\n  'https://example.com' \\\n  --data-raw '{\"q\":1}'",
		},
		{
			name: "DELETE with a body",
			req:  Request{Method: "delete", URL: "https://example.com", Body: "x"},
			want: "curl \\\n  -X 'DELETE' \\\n  'https://example.com' \\\n  --data-raw 'x'",
		},
		{
			name: "HEAD uses -I and never sends a body",
			req:  Request{Method: "HEAD", URL: "https://example.com", Body: "ignored"},
			want: "curl \\\n  -I \\\n  'https://example.com'",
		},
		{
			name: "headers are sorted",
			req:  Request{Method: "POST", URL: "https://example.com", Headers: map[string]string{"B": "2", "A": "1"}},
			want: "curl \\\n  -X 'POST' \\\n  'https://example.com' \\\n  -H 'A: 1' \\\n  -H 'B: 2'",
		},
		{
			name: "multipart uses -F and drops the content type header",
			req: Request{
				Method:     "POST",
				URL:        "https://example.com/up",
				Headers:    map[string]string{"content-type": "multipart/form-data", "X-A": "1"},
				BodyFormat: config.BodyFormatMultipart,
				FormFields: []config.FormField{
					{Key: "name", Value: "alice"},
					{Key: "avatar", IsFile: true, FileName: "a.png", ContentType: "image/png"},
					{Key: "doc", IsFile: true, FileName: "r.pdf"},
					{Key: "at", Value: "@user"},
					{Key: "semi", Value: "a;b"},
					{Key: "", Value: "skipped"},
				},
			},
			want: "curl \\\n  -X 'POST' \\\n  'https://example.com/up' \\\n  -H 'X-A: 1' \\\n  -F 'name=alice' \\\n  -F 'avatar=@a.png;type=image/png' \\\n  -F 'doc=@r.pdf' \\\n  --form-string 'at=@user' \\\n  --form-string 'semi=a;b'",
		},
		{
			name: "urlencoded uses --data-urlencode",
			req: Request{
				Method:     "POST",
				URL:        "https://example.com/f",
				BodyFormat: config.BodyFormatURLEncoded,
				FormFields: []config.FormField{{Key: "a", Value: "b c"}, {Key: "d", Value: "é&"}},
			},
			want: "curl \\\n  -X 'POST' \\\n  'https://example.com/f' \\\n  --data-urlencode 'a=b c' \\\n  --data-urlencode 'd=é&'",
		},
		{
			name: "multipart without fields has no body and GET stays plain",
			req:  Request{Method: "GET", URL: "https://example.com", BodyFormat: config.BodyFormatMultipart},
			want: "curl \\\n  'https://example.com'",
		},
		{
			name: "quoting survives single quotes, dollars, backticks, newlines and unicode",
			req: Request{
				Method:  "POST",
				URL:     "https://example.com/it's?a=$HOME&b=`id`",
				Headers: map[string]string{"X-Q": "it's \"x\""},
				Body:    "line1\nline2 $(rm -rf) \\ 日本語 'q'",
			},
			want: "curl \\\n  -X 'POST' \\\n  'https://example.com/it'\\''s?a=$HOME&b=`id`' \\\n  -H 'X-Q: it'\\''s \"x\"' \\\n  --data-raw 'line1\nline2 $(rm -rf) \\ 日本語 '\\''q'\\'''",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Generate(tt.req)
			if err != nil {
				t.Fatalf("Generate() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Generate() =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}

	if _, err := Generate(Request{Method: "GET"}); err == nil {
		t.Error("Generate() without URL should fail")
	}
}

// Generated commands must parse back into an equivalent request.
func TestGenerateParseRoundTrip(t *testing.T) {
	reqs := []Request{
		{Method: "GET", URL: "https://e.com/a?x=1", Headers: hdr("A", "1")},
		{Method: "GET", URL: "https://e.com/a", Body: `{"q":"it's"}`, Headers: hdr("Content-Type", "application/json")},
		{Method: "POST", URL: "https://e.com/a", Body: "line1\nline2 $HOME `x` \\", Headers: hdr("Content-Type", "text/plain")},
		{Method: "HEAD", URL: "https://e.com/h", Headers: hdr()},
		{Method: "DELETE", URL: "https://e.com/d", Body: "x", Headers: hdr("Content-Type", "text/plain")},
		{
			Method: "POST", URL: "https://e.com/up", Headers: hdr(), BodyFormat: config.BodyFormatMultipart,
			FormFields: []config.FormField{
				{Key: "n", Value: "v"},
				{Key: "at", Value: "@user"},
				{Key: "f", IsFile: true, FileName: "a.png", ContentType: "image/png"},
			},
		},
	}
	for _, want := range reqs {
		cmd, err := Generate(want)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Parse(cmd)
		if err != nil {
			t.Fatalf("Parse(%q): %v", cmd, err)
		}
		got.Warnings = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("round trip of %q =\n  %+v\nwant\n  %+v", cmd, got, want)
		}
	}
}
