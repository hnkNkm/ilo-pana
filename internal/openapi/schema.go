package openapi

import (
	"net/url"
	"strings"
)

// maxRefDepth guards against infinite recursion on recursive $refs.
const maxRefDepth = 6

// maxRefHops bounds a chain of $refs that point at other $refs.
const maxRefHops = 10

// resolve follows a local $ref such as "#/components/schemas/Pet" through
// the document, decoding JSON Pointer escapes (~0, ~1) and percent
// encoding. Only local references are supported.
func (p *parser) resolve(ref string) (map[string]any, bool) {
	pointer, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return nil, false
	}
	var node any = p.root
	for _, part := range strings.Split(pointer, "/") {
		if decoded, err := url.PathUnescape(part); err == nil {
			part = decoded
		}
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		if node, ok = m[part]; !ok {
			return nil, false
		}
	}
	m, ok := node.(map[string]any)
	return m, ok
}

// deref returns v as an object, following $ref chains (a $ref whose target
// is itself a $ref). It reports false for non-objects and for references
// that cannot be resolved.
func (p *parser) deref(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	for hops := 0; ok; hops++ {
		ref := str(m["$ref"])
		if ref == "" {
			return m, true
		}
		if hops >= maxRefHops {
			return nil, false
		}
		m, ok = p.resolve(ref)
	}
	return nil, false
}

// schemaType returns the JSON Schema type of a schema. OpenAPI 3.1 allows a
// list such as ["string", "null"]; the first non-null entry wins.
func schemaType(schema map[string]any) string {
	switch t := schema["type"].(type) {
	case string:
		return t
	case []any:
		found := ""
		for _, item := range t {
			s := str(item)
			if s == "null" {
				found = "null"
				continue
			}
			if s != "" {
				return s
			}
		}
		return found
	}
	return ""
}

// example generates a representative request value from a JSON schema. It
// prefers explicit example/const/default/enum values and falls back to
// structural generation for objects and arrays. readOnly properties are left
// out, since a server ignores or rejects them in requests.
func (p *parser) example(schema map[string]any, depth int) any {
	if schema == nil {
		return nil
	}

	if ref := str(schema["$ref"]); ref != "" {
		if depth >= maxRefDepth {
			return nil
		}
		resolved, ok := p.resolve(ref)
		if !ok {
			return nil
		}
		return p.example(resolved, depth+1)
	}

	for _, key := range []string{"example", "const", "default"} {
		if v, ok := schema[key]; ok && v != nil {
			return v
		}
	}
	if examples, ok := schema["examples"].([]any); ok && len(examples) > 0 && examples[0] != nil {
		return examples[0]
	}
	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		return enum[0]
	}

	props, _ := schema["properties"].(map[string]any)
	if allOf, ok := schema["allOf"].([]any); ok && len(allOf) > 0 {
		merged := p.mergeAllOfProperties(allOf, depth)
		for name, propSchema := range props {
			merged[name] = propSchema
		}
		if len(merged) > 0 {
			return p.objectExample(merged, depth)
		}
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if subs, ok := schema[key].([]any); ok && len(subs) > 0 {
			if m, ok := subs[0].(map[string]any); ok {
				return p.example(m, depth)
			}
		}
	}

	if len(props) > 0 {
		return p.objectExample(props, depth)
	}

	if items, ok := schema["items"].(map[string]any); ok {
		if v := p.example(items, depth); v != nil {
			return []any{v}
		}
		return []any{}
	}

	switch schemaType(schema) {
	case "object":
		return map[string]any{}
	case "array":
		return []any{}
	case "integer", "number":
		return 0
	case "boolean":
		return false
	case "null":
		return nil
	case "string":
		switch str(schema["format"]) {
		case "date-time":
			return "2024-01-01T00:00:00Z"
		case "date":
			return "2024-01-01"
		case "email":
			return "user@example.com"
		case "uuid":
			return "00000000-0000-0000-0000-000000000000"
		case "uri", "url":
			return "https://example.com"
		default:
			return "string"
		}
	default:
		return nil
	}
}

// objectExample builds an object from a property map, skipping readOnly
// properties (also when the property is a $ref to a readOnly schema).
func (p *parser) objectExample(props map[string]any, depth int) map[string]any {
	obj := map[string]any{}
	for name, propSchema := range props {
		m, ok := propSchema.(map[string]any)
		if !ok {
			continue
		}
		if resolved, ok := p.deref(m); ok && resolved["readOnly"] == true {
			continue
		}
		if v := p.example(m, depth); v != nil {
			obj[name] = v
		}
	}
	return obj
}

// mergeAllOfProperties merges the properties of every allOf member, resolving
// $refs and nested allOf recursively, so the generated example contains the
// fields of all members instead of only the last one.
func (p *parser) mergeAllOfProperties(allOf []any, depth int) map[string]any {
	props := map[string]any{}
	for _, sub := range allOf {
		m, ok := sub.(map[string]any)
		if !ok {
			continue
		}
		if ref := str(m["$ref"]); ref != "" {
			if depth >= maxRefDepth {
				continue
			}
			if resolved, ok := p.resolve(ref); ok {
				m = resolved
			}
		}
		if nested, ok := m["allOf"].([]any); ok && len(nested) > 0 {
			for name, propSchema := range p.mergeAllOfProperties(nested, depth+1) {
				props[name] = propSchema
			}
		}
		if mProps, ok := m["properties"].(map[string]any); ok {
			for name, propSchema := range mProps {
				props[name] = propSchema
			}
		}
	}
	return props
}
