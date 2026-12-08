// Package openapi parses OpenAPI 3.x / Swagger 2.0 specifications
// and converts operations into importable request endpoints.
package openapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// baseURLVariable is the variable that prefixes request URLs when the spec
// only provides a relative (or no) server URL.
const baseURLVariable = "baseUrl"

// Endpoint is a single operation converted from a spec.
type Endpoint struct {
	Name        string
	Method      string
	URL         string
	Headers     map[string]string
	QueryParams map[string]string
	Variables   map[string]string
	Body        string
}

// Document is a parsed OpenAPI specification.
type Document struct {
	Title     string
	Endpoints []Endpoint
	// Warnings are notes about how the spec was converted that the user
	// should know about (for example that URLs are prefixed with {{baseUrl}}
	// because the spec has no absolute server URL).
	Warnings []string
}

var pathVarPattern = regexp.MustCompile(`\{([^}]+)\}`)

var methodKeys = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

// ignoredHeaderParams are header parameter names the OpenAPI spec says must
// be ignored (they are driven by the body, security schemes or content
// negotiation instead).
var ignoredHeaderParams = []string{"accept", "content-type", "authorization"}

// parser holds the state of one Parse call.
type parser struct {
	root     map[string]any
	isV2     bool
	usedName map[string]int
}

// Parse parses an OpenAPI 3.x or Swagger 2.0 spec (YAML or JSON).
func Parse(data []byte) (*Document, error) {
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("failed to parse spec: %w", err)
	}
	if raw == nil {
		return nil, errors.New("spec is empty")
	}

	version := str(raw["openapi"])
	isV2 := str(raw["swagger"]) == "2.0"
	if version == "" && !isV2 {
		return nil, errors.New("not an OpenAPI spec (missing openapi or swagger version)")
	}

	p := newParser(raw, isV2)
	doc := &Document{}
	if info, ok := raw["info"].(map[string]any); ok {
		doc.Title = str(info["title"])
	}

	base, baseVars, warning := p.serverBase()
	if warning != "" {
		doc.Warnings = append(doc.Warnings, warning)
	}

	if paths, ok := raw["paths"].(map[string]any); ok {
		doc.Endpoints = p.parsePaths(paths, base, baseVars)
	}

	if doc.Title == "" {
		doc.Title = "imported"
	}
	return doc, nil
}

func newParser(root map[string]any, isV2 bool) *parser {
	return &parser{root: root, isV2: isV2, usedName: map[string]int{}}
}

func (p *parser) parsePaths(paths map[string]any, base string, baseVars map[string]string) []Endpoint {
	var endpoints []Endpoint
	// Iterate in sorted key order so duplicate operation names get stable
	// "(2)"/"(3)" suffixes regardless of map iteration order.
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		pathItem, ok := p.deref(paths[path])
		if !ok {
			continue
		}
		pathParams := p.paramList(pathItem["parameters"])
		for _, method := range methodKeys {
			op, ok := pathItem[method].(map[string]any)
			if !ok {
				continue
			}
			endpoints = append(endpoints, p.parseOperation(path, method, op, base, baseVars, pathParams))
		}
	}
	return endpoints
}

func (p *parser) parseOperation(path, method string, op map[string]any, base string, baseVars map[string]string, pathParams []map[string]any) Endpoint {
	ep := Endpoint{
		Method:      strings.ToUpper(method),
		Headers:     map[string]string{},
		QueryParams: map[string]string{},
		Variables:   map[string]string{},
	}
	maps.Copy(ep.Variables, baseVars)

	// Path templates {id} become {{id}}; the base URL has already been
	// converted (server variables substituted or turned into {{var}}).
	pathPart := pathVarPattern.ReplaceAllString(path, "{{$1}}")
	for _, match := range pathVarPattern.FindAllStringSubmatch(path, -1) {
		ep.Variables[match[1]] = ""
	}
	if base != "" {
		ep.URL = strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(pathPart, "/")
	} else {
		ep.URL = pathPart
	}

	for _, prm := range p.mergeParams(pathParams, p.paramList(op["parameters"])) {
		name := str(prm["name"])
		if name == "" {
			continue
		}
		value, hasValue := p.paramValue(prm)
		switch str(prm["in"]) {
		case "path":
			ep.Variables[name] = value
		case "query":
			// Optional parameters without an example or default would only
			// add empty noise, so they are left out.
			if hasValue || prm["required"] == true {
				ep.QueryParams[name] = value
			}
		case "header":
			if isIgnoredHeaderParam(name) {
				continue
			}
			if hasValue || prm["required"] == true {
				ep.Headers[name] = value
			}
		}
	}

	// Query params are appended to the URL so the GUI's Params tab
	// picks them up when the request is loaded. Sorted for determinism.
	if len(ep.QueryParams) > 0 {
		sep := "?"
		for _, k := range slices.Sorted(maps.Keys(ep.QueryParams)) {
			ep.URL += sep + k + "=" + escapeQueryValue(ep.QueryParams[k])
			sep = "&"
		}
	}

	if body, contentType := p.requestBody(op); body != "" {
		ep.Body = body
		ep.Headers["Content-Type"] = contentType
	}

	ep.Name = uniqueName(operationName(op, method, path), p.usedName)
	return ep
}

func isIgnoredHeaderParam(name string) bool {
	return slices.Contains(ignoredHeaderParams, strings.ToLower(name))
}

func operationName(op map[string]any, method, path string) string {
	if id := str(op["operationId"]); id != "" {
		return id
	}
	if summary := str(op["summary"]); summary != "" {
		return summary
	}
	return strings.ToUpper(method) + " " + path
}

func uniqueName(base string, used map[string]int) string {
	n := used[base]
	used[base] = n + 1
	if n == 0 {
		return base
	}
	return fmt.Sprintf("%s (%d)", base, n+1)
}

// serverBase returns the URL prefix for all operations, the variables that
// prefix refers to, and a warning when the prefix had to be synthesized.
//
// Server variables ({region} in https://{region}.api.example.com) are
// replaced by their default. A server URL that is not absolute (or a spec
// without any server) is kept as a path behind {{baseUrl}}.
func (p *parser) serverBase() (string, map[string]string, string) {
	vars := map[string]string{}
	var base string

	if p.isV2 {
		host := str(p.root["host"])
		basePath := str(p.root["basePath"])
		if host == "" {
			base = basePath
		} else {
			scheme := "http"
			if schemes, ok := p.root["schemes"].([]any); ok && len(schemes) > 0 {
				scheme = str(schemes[0])
			}
			base = scheme + "://" + host + basePath
		}
	} else if servers, ok := p.root["servers"].([]any); ok && len(servers) > 0 {
		if first, ok := servers[0].(map[string]any); ok {
			base = substituteServerVariables(str(first["url"]), first["variables"], vars)
		}
	}

	if strings.Contains(base, "://") {
		return base, vars, ""
	}

	vars[baseURLVariable] = ""
	warning := fmt.Sprintf("the spec has no absolute server URL (found %q): request URLs are prefixed with {{%s}}, set that variable to the API's base URL", base, baseURLVariable)
	if base == "" {
		warning = fmt.Sprintf("the spec defines no server URL: request URLs are prefixed with {{%s}}, set that variable to the API's base URL", baseURLVariable)
	}
	return "{{" + baseURLVariable + "}}" + base, vars, warning
}

// substituteServerVariables replaces {name} in a server URL by the
// variable's default. Variables without a default become {{name}} and are
// registered in vars.
func substituteServerVariables(serverURL string, declared any, vars map[string]string) string {
	decl, _ := declared.(map[string]any)
	return pathVarPattern.ReplaceAllStringFunc(serverURL, func(match string) string {
		name := match[1 : len(match)-1]
		if v, ok := decl[name].(map[string]any); ok {
			if def, ok := v["default"]; ok && def != nil {
				return scalarString(def)
			}
		}
		vars[name] = ""
		return "{{" + name + "}}"
	})
}

// paramList returns the parameter objects of a parameters array, resolving
// $refs (#/components/parameters/..., #/parameters/...).
func (p *parser) paramList(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []map[string]any
	for _, item := range list {
		if m, ok := p.deref(item); ok {
			out = append(out, m)
		}
	}
	return out
}

// mergeParams combines path-level and operation-level parameters; an
// operation parameter replaces a path-level one with the same name and
// location. The result is sorted for determinism.
func (p *parser) mergeParams(pathLevel, opLevel []map[string]any) []map[string]any {
	type key struct{ in, name string }
	merged := map[key]map[string]any{}
	for _, list := range [][]map[string]any{pathLevel, opLevel} {
		for _, prm := range list {
			merged[key{str(prm["in"]), str(prm["name"])}] = prm
		}
	}
	keys := slices.SortedFunc(maps.Keys(merged), func(a, b key) int {
		if c := strings.Compare(a.in, b.in); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, merged[k])
	}
	return out
}

// paramValue extracts an example value for a parameter from
// example/examples/default/const/enum, on the parameter or its schema.
func (p *parser) paramValue(prm map[string]any) (string, bool) {
	if v, ok := p.valueHint(prm); ok {
		return scalarString(v), true
	}
	if schema, ok := p.deref(prm["schema"]); ok {
		if v, ok := p.valueHint(schema); ok {
			return scalarString(v), true
		}
	}
	return "", false
}

// valueHint returns the first explicit example-like value of a parameter or
// schema object.
func (p *parser) valueHint(node map[string]any) (any, bool) {
	for _, key := range []string{"example", "x-example"} {
		if v, ok := node[key]; ok && v != nil {
			return v, true
		}
	}
	if v, ok := p.firstExample(node["examples"]); ok {
		return v, true
	}
	for _, key := range []string{"default", "const"} {
		if v, ok := node[key]; ok && v != nil {
			return v, true
		}
	}
	if enum, ok := node["enum"].([]any); ok && len(enum) > 0 {
		return enum[0], true
	}
	return nil, false
}

// firstExample picks an example from an `examples` field: either the
// OpenAPI 3 map of Example Objects (first key in sorted order, its `value`)
// or the JSON Schema 2020-12 array of plain values.
func (p *parser) firstExample(examples any) (any, bool) {
	switch ex := examples.(type) {
	case []any:
		if len(ex) > 0 && ex[0] != nil {
			return ex[0], true
		}
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(ex)) {
			obj, ok := p.deref(ex[name])
			if !ok {
				continue
			}
			if v, ok := obj["value"]; ok && v != nil {
				return v, true
			}
		}
	}
	return nil, false
}

// escapeQueryValue percent-encodes a query value so it survives the GUI's
// decodeURIComponent round-trip. url.QueryEscape encodes space as '+', which
// decodeURIComponent does not decode, so '%20' is restored manually.
func escapeQueryValue(v string) string {
	return strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
}

// scalarString renders a parameter example as text. Strings stay as they
// are, arrays of scalars become comma-separated, everything else is JSON.
func scalarString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, len(t))
		for i, item := range t {
			parts[i] = scalarString(item)
		}
		return strings.Join(parts, ",")
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
