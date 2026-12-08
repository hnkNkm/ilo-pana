package openapi

import (
	"encoding/json"
	"strings"
	"testing"
)

func parseOne(t *testing.T, spec string) (Endpoint, *Document) {
	t.Helper()
	doc, err := Parse([]byte(spec))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(doc.Endpoints) != 1 {
		t.Fatalf("got %d endpoints, want 1: %+v", len(doc.Endpoints), doc.Endpoints)
	}
	return doc.Endpoints[0], doc
}

func jsonOf(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("body is not a JSON object: %v\n%s", err, s)
	}
	return m
}

func TestRefParameters(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /pets/{petId}:
    parameters:
      - $ref: '#/components/parameters/PetId'
    get:
      operationId: getPet
      parameters:
        - $ref: '#/components/parameters/Limit'
        - $ref: '#/components/parameters/TraceAlias'
components:
  parameters:
    PetId:
      name: petId
      in: path
      required: true
      schema: {type: string}
      example: rex
    Limit:
      name: limit
      in: query
      required: true
      schema: {type: integer, default: 10}
    Trace:
      name: X-Trace
      in: header
      required: true
      schema: {type: string}
      example: abc
    TraceAlias:
      $ref: '#/components/parameters/Trace'
`)
	if ep.URL != "https://api.test/pets/{{petId}}?limit=10" {
		t.Errorf("URL = %q", ep.URL)
	}
	if ep.Variables["petId"] != "rex" {
		t.Errorf("petId = %q, want example rex", ep.Variables["petId"])
	}
	if ep.Headers["X-Trace"] != "abc" {
		t.Errorf("chained $ref header missing: %v", ep.Headers)
	}
}

func TestRefParametersSwagger2(t *testing.T) {
	ep, _ := parseOne(t, `
swagger: '2.0'
info: {title: T}
host: h.test
schemes: [https]
parameters:
  Page:
    name: page
    in: query
    type: integer
    default: 2
paths:
  /items:
    get:
      operationId: items
      parameters:
        - $ref: '#/parameters/Page'
`)
	if ep.URL != "https://h.test/items?page=2" {
		t.Errorf("URL = %q", ep.URL)
	}
}

func TestOptionalParametersAreOnlyIncludedWithAValue(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    get:
      operationId: x
      parameters:
        - {name: needed, in: query, required: true, schema: {type: string}}
        - {name: opt, in: query, schema: {type: string}}
        - {name: withDefault, in: query, schema: {type: string, default: d}}
        - {name: withExamples, in: query, schema: {type: string}, examples: {b: {value: second}, a: {value: first}}}
        - {name: X-Required, in: header, required: true, schema: {type: string}}
        - {name: X-Optional, in: header, schema: {type: string}}
        - {name: X-Example, in: header, schema: {type: string}, example: e}
        - {name: Accept, in: header, required: true, schema: {type: string}}
        - {name: Content-Type, in: header, required: true, schema: {type: string}}
        - {name: Authorization, in: header, required: true, schema: {type: string}}
`)
	if ep.URL != "https://api.test/x?needed=&withDefault=d&withExamples=first" {
		t.Errorf("URL = %q", ep.URL)
	}
	want := map[string]string{"X-Required": "", "X-Example": "e"}
	if len(ep.Headers) != len(want) || ep.Headers["X-Required"] != "" || ep.Headers["X-Example"] != "e" {
		t.Errorf("Headers = %v, want %v (ignored header params must not appear)", ep.Headers, want)
	}
}

func TestRefRequestBodyAndSchema(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /pets:
    post:
      operationId: create
      requestBody:
        $ref: '#/components/requestBodies/PetBody'
components:
  requestBodies:
    PetBody:
      content:
        application/json:
          schema:
            $ref: '#/components/schemas/PetAlias'
  schemas:
    PetAlias:
      $ref: '#/components/schemas/Pet'
    Pet:
      type: object
      properties:
        name: {type: string, default: rex}
        owner:
          $ref: '#/components/schemas/Owner'
    Owner:
      type: object
      properties:
        id: {type: integer, example: 7}
`)
	body := jsonOf(t, ep.Body)
	if body["name"] != "rex" || body["owner"].(map[string]any)["id"] != float64(7) {
		t.Errorf("body = %s", ep.Body)
	}
	if ep.Headers["Content-Type"] != "application/json" {
		t.Errorf("Content-Type = %q", ep.Headers["Content-Type"])
	}
}

func TestJSONPointerEscapesInRefs(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/A~1B%20C'
components:
  schemas:
    "A/B C":
      type: object
      properties:
        ok: {type: boolean}
`)
	if !strings.Contains(ep.Body, `"ok": false`) {
		t.Errorf("escaped $ref not resolved: %q", ep.Body)
	}
}

func TestMediaExamplesBeatSchemaGeneration(t *testing.T) {
	spec := func(media string) string {
		return `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/json:
` + media + `
            schema:
              type: object
              properties:
                name: {type: string, default: from-schema}
`
	}
	cases := map[string]string{
		"example": `            example: {name: from-media}`,
		"examples": `            examples:
              b: {value: {name: second}}
              a: {value: {name: from-media}}`,
		"ref examples": `            examples:
              a: {$ref: '#/components/examples/Ex'}
components_marker: x`,
	}
	for name, media := range cases {
		t.Run(name, func(t *testing.T) {
			s := spec(media)
			if name == "ref examples" {
				s = strings.Replace(s, "components_marker: x", "", 1) + `
components:
  examples:
    Ex:
      value: {name: from-media}
`
			}
			ep, _ := parseOne(t, s)
			if got := jsonOf(t, ep.Body)["name"]; got != "from-media" {
				t.Errorf("name = %v, want media-level example (body %s)", got, ep.Body)
			}
		})
	}
}

func TestJSONStringExampleIsNotDoubleQuoted(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/json:
            example: '{"a":1}'
`)
	if jsonOf(t, ep.Body)["a"] != float64(1) {
		t.Errorf("body = %q, want the JSON document itself", ep.Body)
	}
}

func TestServerVariablesUseDefaults(t *testing.T) {
	ep, doc := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers:
  - url: "https://{region}.api.test:{port}/{basePath}"
    variables:
      region: {default: eu}
      port: {default: 8443}
      basePath: {default: v2}
paths:
  /pets/{id}:
    get: {operationId: get}
`)
	if ep.URL != "https://eu.api.test:8443/v2/pets/{{id}}" {
		t.Errorf("URL = %q", ep.URL)
	}
	for _, unwanted := range []string{"region", "port", "basePath"} {
		if _, ok := ep.Variables[unwanted]; ok {
			t.Errorf("server variable %q has a default and must not become a variable", unwanted)
		}
	}
	if len(doc.Warnings) != 0 {
		t.Errorf("Warnings = %v, want none for an absolute server", doc.Warnings)
	}
}

func TestServerVariableWithoutDefaultStaysATemplate(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers:
  - url: "https://{tenant}.api.test"
paths:
  /x:
    get: {operationId: x}
`)
	if ep.URL != "https://{{tenant}}.api.test/x" {
		t.Errorf("URL = %q", ep.URL)
	}
	if _, ok := ep.Variables["tenant"]; !ok {
		t.Errorf("tenant should be registered: %v", ep.Variables)
	}
}

func TestRelativeServerURLUsesBaseURLVariable(t *testing.T) {
	ep, doc := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: /api/v1/}]
paths:
  /pets:
    get: {operationId: list}
`)
	if ep.URL != "{{baseUrl}}/api/v1/pets" {
		t.Errorf("URL = %q", ep.URL)
	}
	if _, ok := ep.Variables["baseUrl"]; !ok {
		t.Errorf("baseUrl must be registered: %v", ep.Variables)
	}
	if len(doc.Warnings) != 1 || !strings.Contains(doc.Warnings[0], `"/api/v1/"`) || !strings.Contains(doc.Warnings[0], "{{baseUrl}}") {
		t.Errorf("Warnings = %v", doc.Warnings)
	}

	// Swagger 2 with only a basePath behaves the same.
	ep, doc = parseOne(t, `
swagger: '2.0'
info: {title: T}
basePath: /v2
paths:
  /pets:
    get: {operationId: list}
`)
	if ep.URL != "{{baseUrl}}/v2/pets" || len(doc.Warnings) != 1 {
		t.Errorf("v2 relative: URL = %q, warnings = %v", ep.URL, doc.Warnings)
	}
}

func TestMediaTypeChoiceIsDeterministic(t *testing.T) {
	bodyFor := func(mediaKeys ...string) Endpoint {
		var content strings.Builder
		for _, k := range mediaKeys {
			content.WriteString("          " + k + ":\n            schema: {type: object, properties: {n: {type: integer, example: 1}}}\n")
		}
		ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
`+content.String())
		return ep
	}

	tests := []struct {
		name     string
		media    []string
		wantType string
	}{
		{"application/json preferred", []string{"application/xml", "application/vnd.api+json", "application/json"}, "application/json"},
		{"+json before others", []string{"application/xml", "application/vnd.b+json", "application/vnd.a+json"}, "application/vnd.a+json"},
		{"json with charset", []string{"application/xml", `"application/json; charset=utf-8"`}, "application/json; charset=utf-8"},
		{"first sorted when no json", []string{"text/plain", "application/x-www-form-urlencoded"}, "application/x-www-form-urlencoded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for i := 0; i < 5; i++ { // map order must not matter
				ep := bodyFor(tt.media...)
				if ep.Headers["Content-Type"] != tt.wantType {
					t.Fatalf("Content-Type = %q, want %q (body %q)", ep.Headers["Content-Type"], tt.wantType, ep.Body)
				}
			}
		})
	}
}

func TestNonJSONMediaIsNeverJSONMarshaled(t *testing.T) {
	// XML with an object schema: nothing sensible to generate.
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/xml:
            schema: {type: object, properties: {a: {type: string}}}
`)
	if ep.Body != "" || ep.Headers["Content-Type"] != "" {
		t.Errorf("xml body = %q, Content-Type = %q; want neither", ep.Body, ep.Headers["Content-Type"])
	}

	// A structured example under a non-JSON type must not be marshaled either.
	ep, _ = parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/xml:
            example: {a: 1}
`)
	if ep.Body != "" {
		t.Errorf("structured example for xml was marshaled: %q", ep.Body)
	}

	// A literal string example is used as is, with its Content-Type.
	ep, _ = parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/xml:
            example: '<a>1</a>'
`)
	if ep.Body != "<a>1</a>" || ep.Headers["Content-Type"] != "application/xml" {
		t.Errorf("xml example: body %q, Content-Type %q", ep.Body, ep.Headers["Content-Type"])
	}
}

func TestFormURLEncodedBodyIsEncoded(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /login:
    post:
      operationId: login
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                user: {type: string, example: "a b"}
                scope: {type: string, default: read}
`)
	if ep.Body != "scope=read&user=a+b" || ep.Headers["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Errorf("body = %q, Content-Type = %q", ep.Body, ep.Headers["Content-Type"])
	}
}

func TestSwagger2ConsumesDecidesContentType(t *testing.T) {
	ep, _ := parseOne(t, `
swagger: '2.0'
info: {title: T}
host: h.test
schemes: [https]
consumes: [application/xml, application/json]
paths:
  /u:
    post:
      operationId: u
      parameters:
        - name: body
          in: body
          schema: {type: object, properties: {a: {type: integer}}}
`)
	if ep.Headers["Content-Type"] != "application/json" || !strings.Contains(ep.Body, `"a": 0`) {
		t.Errorf("Content-Type = %q, body = %q", ep.Headers["Content-Type"], ep.Body)
	}
}

func TestOpenAPI31NullableTypes(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.1.0
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                nick: {type: [string, "null"]}
                age: {type: ["null", integer]}
                gone: {type: "null"}
                tags: {type: [array, "null"], items: {type: [string, "null"], examples: [t1]}}
`)
	body := jsonOf(t, ep.Body)
	if body["nick"] != "string" || body["age"] != float64(0) {
		t.Errorf("type arrays not handled: %s", ep.Body)
	}
	if _, ok := body["gone"]; ok {
		t.Errorf("null-only property should be omitted: %s", ep.Body)
	}
	if tags, _ := body["tags"].([]any); len(tags) != 1 || tags[0] != "t1" {
		t.Errorf("tags = %v, want schema-level examples[0]", body["tags"])
	}
}

func TestReadOnlyPropertiesAreSkipped(t *testing.T) {
	ep, _ := parseOne(t, `
openapi: 3.0.3
info: {title: T}
servers: [{url: "https://api.test"}]
paths:
  /x:
    post:
      operationId: x
      requestBody:
        content:
          application/json:
            schema:
              allOf:
                - $ref: '#/components/schemas/Base'
                - type: object
                  properties:
                    name: {type: string, default: n}
                    created: {type: string, format: date-time, readOnly: true}
components:
  schemas:
    Base:
      type: object
      properties:
        id: {type: integer, readOnly: true}
        stamp: {$ref: '#/components/schemas/Stamp'}
        kind: {type: string, default: k}
    Stamp:
      type: string
      readOnly: true
`)
	body := jsonOf(t, ep.Body)
	if len(body) != 2 || body["name"] != "n" || body["kind"] != "k" {
		t.Errorf("body = %s, want only the writable name and kind", ep.Body)
	}
}
