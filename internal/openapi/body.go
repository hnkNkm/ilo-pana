package openapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// mediaKind classifies a media type by how an example body for it is
// produced.
type mediaKind int

const (
	mediaOther mediaKind = iota // text, xml, binary, multipart: only literal string examples
	mediaJSON                   // application/json, +json (and wildcard ranges, sent as JSON)
	mediaForm                   // application/x-www-form-urlencoded
)

// mediaBase returns the lowercase type/subtype of a media type, without
// parameters.
func mediaBase(mediaType string) string {
	base, _, _ := strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(base))
}

func isWildcardMedia(mediaType string) bool {
	return strings.Contains(mediaType, "*")
}

func kindOf(mediaType string) mediaKind {
	base := mediaBase(mediaType)
	switch {
	case base == "application/json", base == "text/json", strings.HasSuffix(base, "+json"):
		return mediaJSON
	case isWildcardMedia(base):
		// A wildcard range such as */* cannot be a Content-Type; the GUI's
		// default is JSON, so JSON is generated and declared.
		return mediaJSON
	case base == "application/x-www-form-urlencoded":
		return mediaForm
	}
	return mediaOther
}

// chooseMedia picks one media type deterministically: application/json
// first, then any +json type, then the first in sorted order.
func chooseMedia(mediaTypes []string) string {
	sorted := slices.Sorted(slices.Values(mediaTypes))
	for _, mt := range sorted {
		if mediaBase(mt) == "application/json" {
			return mt
		}
	}
	for _, mt := range sorted {
		if strings.HasSuffix(mediaBase(mt), "+json") {
			return mt
		}
	}
	if len(sorted) > 0 {
		return sorted[0]
	}
	return ""
}

// requestBody returns an example request body and the Content-Type to send
// it with, or "" when the operation has no usable body.
func (p *parser) requestBody(op map[string]any) (body, contentType string) {
	var mediaType string
	var media map[string]any

	if p.isV2 {
		schema := p.bodyParamSchema(op)
		if schema == nil {
			return "", ""
		}
		mediaType = chooseMedia(p.consumes(op))
		media = map[string]any{"schema": schema}
	} else {
		rb, ok := p.deref(op["requestBody"])
		if !ok {
			return "", ""
		}
		content, ok := rb["content"].(map[string]any)
		if !ok {
			return "", ""
		}
		mediaType = chooseMedia(slices.Collect(maps.Keys(content)))
		if media, ok = content[mediaType].(map[string]any); !ok {
			return "", ""
		}
	}
	if mediaType == "" {
		return "", ""
	}

	body = p.bodyFor(mediaType, media)
	if body == "" {
		return "", ""
	}
	if isWildcardMedia(mediaType) {
		mediaType = "application/json"
	}
	return body, mediaType
}

// bodyParamSchema returns the schema of a Swagger 2 `in: body` parameter.
func (p *parser) bodyParamSchema(op map[string]any) map[string]any {
	for _, prm := range p.paramList(op["parameters"]) {
		if str(prm["in"]) == "body" {
			if s, ok := prm["schema"].(map[string]any); ok {
				return s
			}
		}
	}
	return nil
}

// consumes lists the media types a Swagger 2 operation accepts (operation
// level overrides the document level; the default is JSON).
func (p *parser) consumes(op map[string]any) []string {
	for _, src := range []any{op["consumes"], p.root["consumes"]} {
		if list, ok := src.([]any); ok && len(list) > 0 {
			var out []string
			for _, item := range list {
				if s := str(item); s != "" {
					out = append(out, s)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return []string{"application/json"}
}

// bodyFor renders the example body for one media type object. An explicit
// media-level example (example/examples) wins over a schema-generated one.
// Examples are only generated and serialized for JSON and form media; for
// any other type only a literal string example is used, never a
// JSON-marshaled structure.
func (p *parser) bodyFor(mediaType string, media map[string]any) string {
	kind := kindOf(mediaType)

	example, ok := media["example"]
	if !ok || example == nil {
		example, ok = p.firstExample(media["examples"])
	}
	if !ok && kind != mediaOther {
		if schema, found := p.deref(media["schema"]); found {
			example = p.example(schema, 0)
			ok = example != nil
		}
	}
	if !ok {
		return ""
	}

	switch kind {
	case mediaJSON:
		return jsonBody(example)
	case mediaForm:
		return formBody(example)
	}
	if s, isString := example.(string); isString {
		return s
	}
	return ""
}

// jsonBody serializes an example as pretty-printed JSON. A string that is
// itself a JSON object or array (a common way to write examples) is used as
// the document instead of being quoted a second time.
func jsonBody(example any) string {
	if s, ok := example.(string); ok {
		trimmed := strings.TrimSpace(s)
		if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && json.Valid([]byte(trimmed)) {
			var buf bytes.Buffer
			if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
				return buf.String()
			}
		}
	}
	b, err := json.MarshalIndent(example, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}

// formBody encodes an object example as application/x-www-form-urlencoded;
// a string example is taken literally.
func formBody(example any) string {
	switch t := example.(type) {
	case string:
		return t
	case map[string]any:
		values := url.Values{}
		for _, k := range slices.Sorted(maps.Keys(t)) {
			if arr, ok := t[k].([]any); ok {
				for _, item := range arr {
					values.Add(k, scalarString(item))
				}
				continue
			}
			values.Set(k, scalarString(t[k]))
		}
		return values.Encode()
	}
	return ""
}
