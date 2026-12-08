package config

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

// partKind identifies which flag a body argument came from.
type partKind int

const (
	partData      partKind = iota // -d: @file / @- strip CR and LF
	partBinary                    // --data-binary: @file / @- verbatim
	partRaw                       // --data-raw: no @ handling
	partJSON                      // --json
	partForm                      // -F
	partURLEncode                 // --data-urlencode
)

type bodyPart struct {
	kind  partKind
	value string
}

// bodyFlag is a repeatable flag that appends to a shared, ordered list so
// the original order of -d, --data-binary and --data-raw is kept.
type bodyFlag struct {
	parts *[]bodyPart
	kind  partKind
}

func (f bodyFlag) String() string { return "" }

func (f bodyFlag) Set(value string) error {
	*f.parts = append(*f.parts, bodyPart{kind: f.kind, value: value})
	return nil
}

// bodyUsageError marks a problem with the combination of body flags; it is
// reported as a usage error (exit 2).
type bodyUsageError struct{ msg string }

func (e *bodyUsageError) Error() string { return e.msg }

// body is the request body described by the -d/--json/-F/--data-urlencode
// flags.
type body struct {
	Data   string
	Format BodyFormat
	Fields []FormField
	JSON   bool // --json: send JSON headers
	Set    bool // any body flag was given
}

// resolveBody turns the body flags into a request body, reading @files and
// stdin. Flags from different families cannot be combined.
func resolveBody(parts []bodyPart, stdin io.Reader) (*body, error) {
	if len(parts) == 0 {
		return &body{}, nil
	}

	families := map[string]bool{}
	for _, p := range parts {
		switch p.kind {
		case partData, partBinary, partRaw:
			families["-d/--data-binary/--data-raw"] = true
		case partJSON:
			families["--json"] = true
		case partForm:
			families["-F"] = true
		case partURLEncode:
			families["--data-urlencode"] = true
		}
	}
	if len(families) > 1 {
		return nil, &bodyUsageError{"conflicting body options: -d/--data-binary/--data-raw, --json, -F and --data-urlencode cannot be combined"}
	}

	stdinUsed := false
	readStdin := func() ([]byte, error) {
		if stdinUsed {
			return nil, &bodyUsageError{"standard input (@-) can only be used once"}
		}
		stdinUsed = true
		return io.ReadAll(stdin)
	}
	read := func(source string) ([]byte, error) {
		if source == "-" {
			return readStdin()
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", source, err)
		}
		return data, nil
	}

	b := &body{Set: true}
	switch parts[0].kind {
	case partData, partBinary, partRaw:
		var pieces []string
		for _, p := range parts {
			text := p.value
			if p.kind != partRaw {
				if source, ok := strings.CutPrefix(text, "@"); ok {
					data, err := read(source)
					if err != nil {
						return nil, err
					}
					text = string(data)
					if p.kind == partData {
						text = stripNewlines(text)
					}
				}
			}
			pieces = append(pieces, text)
		}
		b.Data = strings.Join(pieces, "&")

	case partJSON:
		if len(parts) > 1 {
			return nil, &bodyUsageError{"--json can only be given once"}
		}
		text := parts[0].value
		if source, ok := strings.CutPrefix(text, "@"); ok {
			data, err := read(source)
			if err != nil {
				return nil, err
			}
			text = string(data)
		}
		b.Data, b.JSON = text, true

	case partForm:
		b.Format = BodyFormatMultipart
		for _, p := range parts {
			field, err := parseFormField(p.value, read)
			if err != nil {
				return nil, err
			}
			b.Fields = append(b.Fields, field)
		}

	case partURLEncode:
		b.Format = BodyFormatURLEncoded
		for _, p := range parts {
			field, err := parseURLEncodeField(p.value, read)
			if err != nil {
				return nil, err
			}
			b.Fields = append(b.Fields, field)
		}
	}
	return b, nil
}

// stripNewlines removes every CR and LF, as curl does for -d @file.
func stripNewlines(s string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(s)
}

// parseFormField parses a -F argument: key=value, or key=@path with the
// optional ;type=MIME and ;filename=NAME parameters.
func parseFormField(arg string, read func(string) ([]byte, error)) (FormField, error) {
	key, value, ok := strings.Cut(arg, "=")
	if !ok || key == "" {
		return FormField{}, &bodyUsageError{fmt.Sprintf("invalid -F argument %q, expected key=value or key=@file", arg)}
	}
	source, isFile := strings.CutPrefix(value, "@")
	if !isFile {
		return FormField{Key: key, Value: value}, nil
	}

	segments := strings.Split(source, ";")
	path := segments[0]
	if path == "" || path == "-" {
		return FormField{}, &bodyUsageError{fmt.Sprintf("invalid -F argument %q: a file path is required after @", arg)}
	}
	field := FormField{Key: key, IsFile: true, FileName: filepath.Base(path)}
	for _, param := range segments[1:] {
		name, val, _ := strings.Cut(param, "=")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "type":
			field.ContentType = strings.TrimSpace(val)
		case "filename":
			field.FileName = strings.Trim(strings.TrimSpace(val), `"`)
		default:
			return FormField{}, &bodyUsageError{fmt.Sprintf("invalid -F argument %q: unknown parameter %q (use type= or filename=)", arg, param)}
		}
	}
	if field.ContentType == "" {
		field.ContentType = mime.TypeByExtension(filepath.Ext(path))
	}
	content, err := read(path)
	if err != nil {
		return FormField{}, err
	}
	field.FileContent = content
	return field, nil
}

// parseURLEncodeField parses a --data-urlencode argument: name=content (the
// content is encoded when the body is built) or name@file (the file's
// content is the value).
func parseURLEncodeField(arg string, read func(string) ([]byte, error)) (FormField, error) {
	if i := strings.IndexAny(arg, "=@"); i > 0 {
		key, rest := arg[:i], arg[i+1:]
		if arg[i] == '=' {
			return FormField{Key: key, Value: rest}, nil
		}
		content, err := read(rest)
		if err != nil {
			return FormField{}, err
		}
		return FormField{Key: key, Value: string(content)}, nil
	}
	return FormField{}, &bodyUsageError{fmt.Sprintf("invalid --data-urlencode argument %q, expected name=content or name@file", arg)}
}

// basicAuth encodes -u user[:password] as an Authorization header value.
func basicAuth(credentials string) string {
	user, pass, _ := strings.Cut(credentials, ":")
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

// expandFields expands variables in the text values of form fields; file
// content is never touched.
func expandFields(fields []FormField, expand func(string) string) []FormField {
	out := make([]FormField, len(fields))
	for i, f := range fields {
		f.Key = expand(f.Key)
		f.Value = expand(f.Value)
		f.FileName = expand(f.FileName)
		out[i] = f
	}
	return out
}
