// Package curl generates and parses curl command lines.
package curl

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ilo-pana/internal/config"
)

// Request is a request representation that maps to/from a curl command.
type Request struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	// Body is the raw body (BodyFormat "" or raw).
	Body string `json:"body,omitempty"`
	// BodyFormat is "" (raw), multipart or urlencoded; the latter two carry
	// their data in FormFields instead of Body.
	BodyFormat config.BodyFormat  `json:"bodyFormat,omitempty"`
	FormFields []config.FormField `json:"formFields,omitempty"`
	// Warnings lists options Parse ignored or could not honor (for example
	// "@file" references, whose contents cannot be read from a command line).
	Warnings []string `json:"warnings,omitempty"`
}

// Generate renders a request as a multi-line curl command.
//
// The command reproduces what the request would send: a GET with a body gets
// an explicit "-X GET" (curl would otherwise switch to POST), HEAD uses -I
// (curl hangs waiting for a body after "-X HEAD"), multipart bodies use -F and
// urlencoded bodies --data-urlencode.
func Generate(req Request) (string, error) {
	if req.URL == "" {
		return "", errors.New("URL is required")
	}
	method := strings.ToUpper(req.Method)
	if method == "" {
		method = "GET"
	}

	body := bodyArgs(req)
	if method == "HEAD" {
		body = nil
	}

	parts := []string{"curl"}
	switch method {
	case "HEAD":
		parts = append(parts, "-I")
	case "GET":
		if len(body) > 0 {
			parts = append(parts, "-X GET")
		}
	default:
		parts = append(parts, "-X "+quote(method))
	}
	parts = append(parts, quote(req.URL))

	keys := make([]string, 0, len(req.Headers))
	for k := range req.Headers {
		// curl generates the multipart Content-Type itself (with the boundary).
		if req.BodyFormat == config.BodyFormatMultipart && len(body) > 0 && strings.EqualFold(k, "Content-Type") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, "-H "+quote(k+": "+req.Headers[k]))
	}
	parts = append(parts, body...)

	return strings.Join(parts, " \\\n  "), nil
}

// bodyArgs renders the body options (each one flag plus its quoted value)
// for the request's body format.
func bodyArgs(req Request) []string {
	var args []string
	switch req.BodyFormat {
	case config.BodyFormatMultipart:
		for _, f := range req.FormFields {
			if f.Key == "" {
				continue
			}
			switch {
			case f.IsFile:
				spec := f.Key + "=@" + f.FileName
				if f.ContentType != "" {
					spec += ";type=" + f.ContentType
				}
				args = append(args, "-F "+quote(spec))
			case plainFormValue(f.Value):
				args = append(args, "-F "+quote(f.Key+"="+f.Value))
			default:
				// -F would interpret a leading @ or <, quotes and ';' in the value.
				args = append(args, "--form-string "+quote(f.Key+"="+f.Value))
			}
		}
	case config.BodyFormatURLEncoded:
		for _, f := range req.FormFields {
			if f.Key == "" {
				continue
			}
			args = append(args, "--data-urlencode "+quote(f.Key+"="+f.Value))
		}
	default:
		if req.Body != "" {
			args = append(args, "--data-raw "+quote(req.Body))
		}
	}
	return args
}

// plainFormValue reports whether -F would take the value literally.
func plainFormValue(v string) bool {
	return !strings.ContainsAny(v, "@<;\"\n\r")
}

// quote wraps s in single quotes, escaping embedded single quotes the way
// POSIX shells expect ("'\”").
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ---- Parsing ---------------------------------------------------------------

// shortOptions maps single-letter options to their long names; shortWithValue
// lists those that take a value.
var shortOptions = map[byte]string{
	'X': "request", 'H': "header", 'd': "data", 'u': "user", 'b': "cookie",
	'A': "user-agent", 'e': "referer", 'F': "form", 'G': "get", 'I': "head",
	'L': "location", 'k': "insecure", 's': "silent", 'S': "show-error",
	'v': "verbose", 'i': "include", 'f': "fail", 'o': "output", 'O': "remote-name",
	'D': "dump-header", 'w': "write-out", 'x': "proxy", 'E': "cert", 'm': "max-time",
	'r': "range", 'T': "upload-file", 'K': "config", 'c': "cookie-jar",
	'C': "continue-at", 'g': "globoff", 'N': "no-buffer", 'q': "disable",
	'n': "netrc", '#': "progress-bar", '4': "ipv4", '6': "ipv6", '0': "http1.0",
	'J': "remote-header-name", 'R': "remote-time", 'U': "proxy-user",
	't': "telnet-option", 'y': "speed-time", 'Y': "speed-limit", 'z': "time-cond",
	'Q': "quote", 'P': "ftp-port", 'a': "append", 'l': "list-only", 'p': "proxytunnel",
	'B': "use-ascii", 'j': "junk-session-cookies", 'Z': "parallel", 'V': "version", 'h': "help",
}

var shortWithValue = map[byte]bool{
	'X': true, 'H': true, 'd': true, 'u': true, 'b': true, 'A': true, 'e': true,
	'F': true, 'o': true, 'D': true, 'w': true, 'x': true, 'E': true, 'm': true,
	'r': true, 'T': true, 'K': true, 'c': true, 'C': true, 'U': true, 't': true,
	'y': true, 'Y': true, 'z': true, 'Q': true, 'P': true,
}

// longWithValue lists long options that take a separate value argument.
var longWithValue = map[string]bool{
	"request": true, "header": true, "data": true, "data-raw": true, "data-ascii": true,
	"data-binary": true, "data-urlencode": true, "json": true, "form": true,
	"form-string": true, "user": true, "cookie": true, "user-agent": true,
	"referer": true, "oauth2-bearer": true, "url": true,
	"output": true, "dump-header": true, "write-out": true, "proxy": true, "cert": true,
	"key": true, "cacert": true, "capath": true, "resolve": true, "connect-timeout": true,
	"max-time": true, "retry": true, "interface": true, "trace": true, "trace-ascii": true,
	"cert-type": true, "key-type": true, "pinnedpubkey": true, "proxy-user": true,
	"proxy-header": true, "range": true, "max-filesize": true, "limit-rate": true,
	"cookie-jar": true, "upload-file": true, "config": true, "continue-at": true,
	"telnet-option": true, "speed-time": true, "speed-limit": true, "time-cond": true,
	"quote": true, "ftp-port": true, "retry-delay": true, "retry-max-time": true,
	"keepalive-time": true, "happy-eyeballs-timeout-ms": true, "local-port": true,
	"dns-servers": true, "proxy-cacert": true, "proxy-cert": true, "proxy-key": true,
	"unix-socket": true, "expect100-timeout": true, "aws-sigv4": true, "doh-url": true,
	"user-agent-extra": true, "hostpubmd5": true, "pass": true, "ciphers": true,
	"tls-max": true, "url-query": true, "variable": true,
}

// silentLong lists options that only affect output/transport details and are
// ignored without a warning.
var silentLong = map[string]bool{
	"location": true, "insecure": true, "silent": true, "show-error": true,
	"verbose": true, "include": true, "compressed": true, "fail": true,
	"globoff": true, "no-progress-meter": true, "progress-bar": true,
	"remote-name": true, "remote-header-name": true, "remote-time": true,
	"output": true, "dump-header": true, "write-out": true, "no-buffer": true,
	"http1.0": true, "http1.1": true, "http2": true, "http2-prior-knowledge": true,
	"ipv4": true, "ipv6": true, "tcp-nodelay": true, "no-keepalive": true,
	"disable": true, "location-trusted": true, "fail-early": true, "fail-with-body": true,
	"trace": true, "trace-ascii": true, "trace-time": true, "parallel": true,
	"tr-encoding": true, "no-sessionid": true, "show-headers": true, "styled-output": true,
}

// parser accumulates the effect of every option before the request is built,
// because several options (-G, -X, -d, -F) interact regardless of order.
type parser struct {
	req            Request
	explicitMethod bool
	hasData        bool
	data           []string
	forms          []config.FormField
	hasForm        bool
	get            bool
	head           bool
	json           bool
	userAgent      string
	referer        string
	removed        map[string]bool // lowercase header names removed with "-H 'Name:'"
	urlSet         bool
	warnings       []string
}

func (p *parser) warn(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

// setHeader sets a header, replacing any existing one of the same name
// regardless of case.
func (p *parser) setHeader(name, value string) {
	p.removeHeader(name)
	delete(p.removed, strings.ToLower(name))
	p.req.Headers[name] = value
}

func (p *parser) removeHeader(name string) {
	for k := range p.req.Headers {
		if strings.EqualFold(k, name) {
			delete(p.req.Headers, k)
		}
	}
}

func (p *parser) hasHeader(name string) bool {
	for k := range p.req.Headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// setDefaultHeader sets name unless the command set or removed it explicitly.
func (p *parser) setDefaultHeader(name, value string) {
	if !p.hasHeader(name) && !p.removed[strings.ToLower(name)] {
		p.req.Headers[name] = value
	}
}

// Parse parses a curl command line into a Request. It understands the options
// that shape a request (-X/--request, -H, -d/--data*/--data-urlencode/--json,
// -F/--form*, -u, -b, -A, -e, --oauth2-bearer, -G, -I, --url) including the
// attached forms "-XPOST" and "--request=POST" and bash $'…' quoting. Options
// that only affect output or transport (-L, -k, -s, -v, -i, --compressed, …)
// are ignored; others are ignored with an entry in Request.Warnings, as are
// "@file" references (their contents cannot be read from a command line).
func Parse(command string) (Request, error) {
	p := &parser{
		req:     Request{Method: "GET", Headers: map[string]string{}},
		removed: map[string]bool{},
	}

	tokens, err := tokenize(command)
	if err != nil {
		return p.req, err
	}

	positional := false
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]

		// next consumes the value argument of an option.
		next := func(name string) (string, error) {
			if i+1 >= len(tokens) {
				return "", fmt.Errorf("%s requires a value", name)
			}
			i++
			return tokens[i], nil
		}

		switch {
		case positional || t == "-" || !strings.HasPrefix(t, "-"):
			if i == 0 && (t == "curl" || strings.HasSuffix(t, "/curl")) {
				continue
			}
			if err := p.setURL(t); err != nil {
				return p.req, err
			}
		case t == "--":
			positional = true
		case strings.HasPrefix(t, "--"):
			name, value, hasValue := strings.Cut(t[2:], "=")
			if !hasValue && longWithValue[name] {
				v, err := next("--" + name)
				if err != nil {
					return p.req, err
				}
				value, hasValue = v, true
			}
			if err := p.apply(name, value, hasValue); err != nil {
				return p.req, err
			}
		default:
			// A cluster of short options, the last of which may take the
			// rest of the token (-XPOST, -H'A: b') or the next token as value.
			for j := 1; j < len(t); j++ {
				c := t[j]
				name, ok := shortOptions[c]
				if !ok {
					p.warn("ignored option -%c", c)
					continue
				}
				if !shortWithValue[c] {
					if err := p.apply(name, "", false); err != nil {
						return p.req, err
					}
					continue
				}
				value := t[j+1:]
				if value == "" {
					v, err := next("-" + string(c))
					if err != nil {
						return p.req, err
					}
					value = v
				}
				if err := p.apply(name, value, true); err != nil {
					return p.req, err
				}
				break
			}
		}
	}

	return p.finish()
}

func (p *parser) setURL(u string) error {
	if p.urlSet {
		return fmt.Errorf("unexpected argument %q", u)
	}
	p.req.URL = u
	p.urlSet = true
	return nil
}

// apply handles one option by its long name.
func (p *parser) apply(name, value string, hasValue bool) error {
	switch name {
	case "request":
		p.req.Method = strings.ToUpper(value)
		p.explicitMethod = true
	case "header":
		return p.header(value)
	case "data", "data-ascii":
		p.addData(value, true)
	case "data-raw":
		p.addData(value, false)
	case "data-binary":
		p.addData(value, true)
	case "data-urlencode":
		p.addDataURLEncode(value)
	case "json":
		p.json = true
		p.addData(value, true)
	case "form":
		return p.addForm(value, true)
	case "form-string":
		return p.addForm(value, false)
	case "user":
		p.user(value)
	case "cookie":
		if strings.Contains(value, "=") {
			p.setHeader("Cookie", value)
		} else if value != "" {
			p.warn("ignored cookie file %q (only cookie strings are imported)", value)
		}
	case "user-agent":
		p.userAgent = value
	case "referer":
		p.referer = value
	case "oauth2-bearer":
		p.setHeader("Authorization", "Bearer "+value)
	case "url":
		return p.setURL(value)
	case "get":
		p.get = true
	case "head":
		p.head = true
	default:
		if !silentLong[name] && !strings.HasPrefix(name, "no-") {
			p.warn("ignored option --%s", name)
		}
	}
	return nil
}

func (p *parser) header(h string) error {
	if strings.HasPrefix(h, "@") {
		p.warn("ignored header file %q", h)
		return nil
	}
	name, value, ok := splitHeader(h)
	if !ok {
		return fmt.Errorf("invalid header %q", h)
	}
	if value == "" {
		p.removeHeader(name)
		p.removed[strings.ToLower(name)] = true
		return nil
	}
	p.setHeader(name, value)
	return nil
}

func (p *parser) user(v string) {
	if v == "" {
		return
	}
	if !strings.Contains(v, ":") {
		p.warn("-u %q has no password; sent with an empty password", v)
		v += ":"
	}
	p.setHeader("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(v)))
}

// addData records a -d style value. When atFiles is set, "@file" values are
// file references: they cannot be read here, so they are reported and skipped.
func (p *parser) addData(v string, atFiles bool) {
	p.hasData = true
	if atFiles && strings.HasPrefix(v, "@") {
		p.warn("body from file %q was not imported; paste its contents into the Body tab", v[1:])
		return
	}
	p.data = append(p.data, v)
}

// addDataURLEncode implements --data-urlencode's content, =content,
// name=content and (unsupported) @file / name@file forms.
func (p *parser) addDataURLEncode(v string) {
	p.hasData = true
	idx := strings.IndexByte(v, '=')
	if idx < 0 {
		idx = strings.IndexByte(v, '@')
	}
	if idx < 0 {
		p.data = append(p.data, percentEncode(v))
		return
	}
	name, content := v[:idx], v[idx+1:]
	if v[idx] == '@' {
		p.warn("--data-urlencode file %q was not imported", content)
		return
	}
	if name == "" {
		p.data = append(p.data, percentEncode(content))
		return
	}
	p.data = append(p.data, name+"="+percentEncode(content))
}

// percentEncode escapes like curl's URL encoder: only unreserved characters
// (A-Z a-z 0-9 - . _ ~) are kept.
func percentEncode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// addForm parses one -F/--form (parse=true) or --form-string value.
func (p *parser) addForm(v string, parse bool) error {
	name, rest, ok := strings.Cut(v, "=")
	if !ok || name == "" {
		return fmt.Errorf("invalid form field %q (expected name=value)", v)
	}
	p.hasForm = true
	if !parse {
		p.forms = append(p.forms, config.FormField{Key: name, Value: rest})
		return nil
	}

	content, params := splitFormContent(rest)
	field := config.FormField{Key: name}
	for _, param := range params {
		k, val, _ := strings.Cut(param, "=")
		val = unquoteFormValue(val)
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "type":
			field.ContentType = val
		case "filename":
			field.FileName = val
		case "headers", "encoder":
			p.warn("form field %q: ignored %s=", name, strings.TrimSpace(k))
		}
	}

	switch {
	case strings.HasPrefix(content, "@"):
		path := content[1:]
		field.IsFile = true
		if field.FileName == "" {
			field.FileName = baseName(path)
		}
		p.warn("form field %q: choose %q again (file contents are not imported)", name, field.FileName)
	case strings.HasPrefix(content, "<"):
		p.warn("form field %q: value from file %q was not imported", name, content[1:])
	default:
		field.Value = content
	}
	p.forms = append(p.forms, field)
	return nil
}

// splitFormContent separates the content of a -F value from its ";key=value"
// parameters. Content may be double-quoted to contain ';'.
func splitFormContent(s string) (string, []string) {
	var content string
	var rest string
	if strings.HasPrefix(s, `"`) {
		var b strings.Builder
		i := 1
		for ; i < len(s); i++ {
			if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				b.WriteByte(s[i+1])
				i++
				continue
			}
			if s[i] == '"' {
				i++
				break
			}
			b.WriteByte(s[i])
		}
		content = b.String()
		rest = s[min(i, len(s)):]
	} else {
		content, rest, _ = strings.Cut(s, ";")
		rest = ";" + rest
		if !strings.Contains(s, ";") {
			rest = ""
		}
	}
	var params []string
	for _, part := range strings.Split(rest, ";") {
		if strings.TrimSpace(part) != "" {
			params = append(params, strings.TrimSpace(part))
		}
	}
	return content, params
}

func unquoteFormValue(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return v[1 : len(v)-1]
	}
	return v
}

func baseName(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// finish resolves the interacting options into the final request.
func (p *parser) finish() (Request, error) {
	req := p.req
	if req.URL == "" {
		return req, errors.New("no URL found in curl command")
	}
	body := strings.Join(p.data, "&")

	hasBody := p.hasData || p.hasForm
	switch {
	case p.hasForm:
		if p.hasData {
			p.warn("--data options were ignored because the command also uses --form")
		}
		req.BodyFormat = config.BodyFormatMultipart
		req.FormFields = p.forms
		body = ""
		if p.hasHeader("Content-Type") {
			p.warn("Content-Type header dropped: the multipart boundary is generated automatically")
			p.removeHeader("Content-Type")
		}
	case p.get && p.hasData:
		// -G turns the data into the query string of a GET.
		if body != "" {
			sep := "?"
			if strings.Contains(req.URL, "?") {
				sep = "&"
			}
			if strings.HasSuffix(req.URL, "?") || strings.HasSuffix(req.URL, "&") {
				sep = ""
			}
			req.URL += sep + body
		}
		body = ""
		hasBody = false
	}
	req.Body = body

	if !p.explicitMethod {
		switch {
		case p.head:
			req.Method = "HEAD"
		case hasBody:
			req.Method = "POST"
		}
	}

	if p.json {
		p.setDefaultHeader("Content-Type", "application/json")
		p.setDefaultHeader("Accept", "application/json")
	} else if p.hasData && !p.hasForm && !p.get {
		p.setDefaultHeader("Content-Type", "application/x-www-form-urlencoded")
	}
	if p.userAgent != "" {
		p.setDefaultHeader("User-Agent", p.userAgent)
	}
	if p.referer != "" {
		p.setDefaultHeader("Referer", p.referer)
	}

	req.Warnings = p.warnings
	return req, nil
}

// splitHeader splits "Name: value" into name and value.
func splitHeader(h string) (name, value string, ok bool) {
	colon := strings.Index(h, ":")
	if colon < 0 {
		return "", "", false
	}
	name = strings.TrimSpace(h[:colon])
	value = strings.TrimSpace(h[colon+1:])
	return name, value, name != ""
}

// ---- Tokenizer -------------------------------------------------------------

// tokenize splits a command line into tokens like a POSIX shell: single and
// double quotes, backslash escapes, line continuations and bash's $'…'
// ANSI-C quoting (what Chrome's "Copy as cURL (bash)" emits).
func tokenize(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	started := false // a token is in progress (an empty '' still counts)
	var inSingle, inDouble bool

	flush := func() {
		if started {
			tokens = append(tokens, cur.String())
			cur.Reset()
			started = false
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
		case inDouble:
			if c == '"' {
				inDouble = false
				continue
			}
			if c == '\\' && i+1 < len(s) {
				next := s[i+1]
				switch {
				case next == '"' || next == '\\' || next == '$' || next == '`':
					cur.WriteByte(next)
					i++
					continue
				case next == '\n':
					i++
					continue
				}
			}
			cur.WriteByte(c)
		case c == '$' && i+1 < len(s) && s[i+1] == '\'':
			value, end, err := readANSIC(s, i+2)
			if err != nil {
				return nil, err
			}
			cur.WriteString(value)
			started = true
			i = end
		case c == '$' && i+1 < len(s) && s[i+1] == '"':
			// $"…" is a locale-translated double-quoted string.
			inDouble = true
			started = true
			i++
		case c == '\'':
			inSingle = true
			started = true
		case c == '"':
			inDouble = true
			started = true
		case c == '\\':
			if i+1 < len(s) && s[i+1] == '\n' {
				// line continuation: backslash-newline is removed
				i++
			} else if i+2 < len(s) && s[i+1] == '\r' && s[i+2] == '\n' {
				i += 2
			} else if i+1 < len(s) {
				cur.WriteByte(s[i+1])
				started = true
				i++
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		default:
			cur.WriteByte(c)
			started = true
		}
	}

	if inSingle || inDouble {
		return nil, errors.New("unterminated quote in curl command")
	}
	flush()
	return tokens, nil
}

// readANSIC decodes a bash $'…' string whose body starts at s[start]. It
// returns the value and the index of the closing quote.
func readANSIC(s string, start int) (string, int, error) {
	var b []byte
	for i := start; i < len(s); i++ {
		c := s[i]
		if c == '\'' {
			return string(b), i, nil
		}
		if c != '\\' || i+1 >= len(s) {
			b = append(b, c)
			continue
		}
		i++
		switch e := s[i]; e {
		case 'a':
			b = append(b, '\a')
		case 'b':
			b = append(b, '\b')
		case 'e', 'E':
			b = append(b, 0x1b)
		case 'f':
			b = append(b, '\f')
		case 'n':
			b = append(b, '\n')
		case 'r':
			b = append(b, '\r')
		case 't':
			b = append(b, '\t')
		case 'v':
			b = append(b, '\v')
		case '\\', '\'', '"', '?':
			b = append(b, e)
		case '0', '1', '2', '3', '4', '5', '6', '7':
			n, used := 0, 0
			for used < 3 && i+used < len(s) && s[i+used] >= '0' && s[i+used] <= '7' {
				n = n*8 + int(s[i+used]-'0')
				used++
			}
			b = append(b, byte(n))
			i += used - 1
		case 'x':
			n, used := hexRun(s[i+1:], 2)
			if used == 0 {
				b = append(b, '\\', 'x')
				break
			}
			b = append(b, byte(n))
			i += used
		case 'u', 'U':
			digits := 4
			if e == 'U' {
				digits = 8
			}
			n, used := hexRun(s[i+1:], digits)
			if used == 0 {
				b = append(b, '\\', e)
				break
			}
			b = utf8.AppendRune(b, rune(n))
			i += used
		case 'c':
			if i+1 < len(s) {
				i++
				b = append(b, s[i]&0x1f)
			}
		default:
			b = append(b, '\\', e)
		}
	}
	return "", 0, errors.New("unterminated quote in curl command")
}

// hexRun reads up to digits hex digits from the start of s.
func hexRun(s string, digits int) (n, used int) {
	for used < digits && used < len(s) {
		d := hexDigit(s[used])
		if d < 0 {
			break
		}
		n = n*16 + d
		used++
	}
	return n, used
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}
