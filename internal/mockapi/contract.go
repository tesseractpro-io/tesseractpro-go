// Package mockapi serves the REST API and the realtime WebSocket from the
// pinned contract in spec/, for tests and examples. Requests are validated
// against the OpenAPI document and responses against their schemas, so a
// client that drifts from the contract fails its tests.
package mockapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/tesseractpro-io/tesseractpro-go/spec"
)

// Locations the two documents are registered under. They mirror the
// monorepo layout so that AsyncAPI's "../openapi/v1.yaml" references
// resolve.
const (
	OpenAPIURL  = "file:///spec/openapi/v1.yaml"
	AsyncAPIURL = "file:///spec/asyncapi/v1.yaml"
)

// Contract is the parsed API contract with compiled schemas.
type Contract struct {
	OpenAPI  map[string]any
	AsyncAPI map[string]any
	// Operations lists every REST operation, sorted by operationId.
	Operations []*Operation

	mu       sync.Mutex
	compiler *jsonschema.Compiler
	schemas  map[string]*jsonschema.Schema
}

// Operation is one REST operation of the OpenAPI document.
type Operation struct {
	ID     string
	Method string
	Path   string // template, such as /markets/{market}/candles
	Params []Param
	// Body is the schema location of the JSON request body; empty when
	// the operation takes none.
	Body         string
	BodyRequired bool
	// Responses maps status codes to their declared response.
	Responses map[string]ResponseSpec

	re        *regexp.Regexp
	pathNames []string
}

// Param is one parameter of an operation.
type Param struct {
	Name     string
	In       string // path, query or header
	Required bool
	Schema   string // schema location
	Type     string // JSON type of the schema: string, integer, array
	Explode  bool   // for arrays in the query: repeated (true) or comma-separated
}

// ResponseSpec is a declared response.
type ResponseSpec struct {
	ContentType string // empty for responses without a body
	Schema      string // schema location of the body
	Headers     []string
}

var (
	contractOnce sync.Once
	contract     *Contract
	contractErr  error
)

// LoadContract parses the pinned documents once.
func LoadContract() (*Contract, error) {
	contractOnce.Do(func() { contract, contractErr = loadContract() })
	return contract, contractErr
}

func loadContract() (*Contract, error) {
	c := &Contract{schemas: map[string]*jsonschema.Schema{}}
	var oaJSON, aaJSON []byte
	var err error
	if c.OpenAPI, oaJSON, err = yamlToJSON(spec.OpenAPI); err != nil {
		return nil, fmt.Errorf("openapi: %w", err)
	}
	if c.AsyncAPI, aaJSON, err = yamlToJSON(spec.AsyncAPI); err != nil {
		return nil, fmt.Errorf("asyncapi: %w", err)
	}
	c.compiler = jsonschema.NewCompiler()
	c.compiler.AssertFormat()
	for url, raw := range map[string][]byte{OpenAPIURL: oaJSON, AsyncAPIURL: aaJSON} {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		if err := c.compiler.AddResource(url, doc); err != nil {
			return nil, err
		}
	}
	if err := c.parseOperations(); err != nil {
		return nil, err
	}
	return c, nil
}

func yamlToJSON(src []byte) (map[string]any, []byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	// Round-trip so that the map holds JSON types only.
	doc = nil
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	return doc, raw, nil
}

// pointer escapes a JSON pointer token.
func pointer(tokens ...string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		b.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(t))
	}
	return b.String()
}

// resolve follows a local $ref of the OpenAPI document; it returns the node
// and its JSON pointer.
func (c *Contract) resolve(node map[string]any, ptr string) (map[string]any, string) {
	for {
		ref, ok := node["$ref"].(string)
		if !ok || !strings.HasPrefix(ref, "#/") {
			return node, ptr
		}
		ptr = ref[1:]
		var cur any = c.OpenAPI
		for _, tok := range strings.Split(ref[2:], "/") {
			tok = strings.NewReplacer("~1", "/", "~0", "~").Replace(tok)
			cur = cur.(map[string]any)[tok]
		}
		node = cur.(map[string]any)
	}
}

var methods = []string{"get", "put", "post", "patch", "delete"}

func (c *Contract) parseOperations() error {
	paths, _ := c.OpenAPI["paths"].(map[string]any)
	for p, item := range paths {
		for _, m := range methods {
			raw, ok := item.(map[string]any)[m].(map[string]any)
			if !ok {
				continue
			}
			op := &Operation{ID: raw["operationId"].(string), Method: strings.ToUpper(m), Path: p, Responses: map[string]ResponseSpec{}}
			base := pointer("paths", p, m)
			params, _ := raw["parameters"].([]any)
			for i, rp := range params {
				node, ptr := c.resolve(rp.(map[string]any), base+pointer("parameters", fmt.Sprint(i)))
				schema, _ := c.resolve(node["schema"].(map[string]any), ptr+"/schema")
				prm := Param{
					Name:   node["name"].(string),
					In:     node["in"].(string),
					Schema: OpenAPIURL + "#" + ptr + "/schema",
				}
				prm.Required, _ = node["required"].(bool)
				prm.Type, _ = schema["type"].(string)
				if ex, ok := node["explode"].(bool); ok {
					prm.Explode = ex
				} else {
					prm.Explode = true
				}
				op.Params = append(op.Params, prm)
			}
			if rb, ok := raw["requestBody"].(map[string]any); ok {
				op.Body = OpenAPIURL + "#" + base + pointer("requestBody", "content", "application/json", "schema")
				op.BodyRequired, _ = rb["required"].(bool)
			}
			for status, rr := range raw["responses"].(map[string]any) {
				node, ptr := c.resolve(rr.(map[string]any), base+pointer("responses", status))
				var rs ResponseSpec
				if content, ok := node["content"].(map[string]any); ok {
					for ct := range content {
						rs.ContentType = ct
						rs.Schema = OpenAPIURL + "#" + ptr + pointer("content", ct, "schema")
					}
				}
				if hs, ok := node["headers"].(map[string]any); ok {
					for h := range hs {
						rs.Headers = append(rs.Headers, h)
					}
					sort.Strings(rs.Headers)
				}
				op.Responses[status] = rs
			}
			segs := strings.Split(p, "/")
			for i, seg := range segs {
				if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
					op.pathNames = append(op.pathNames, seg[1:len(seg)-1])
					segs[i] = `([^/]+)`
				} else {
					segs[i] = regexp.QuoteMeta(seg)
				}
			}
			op.re = regexp.MustCompile("^" + strings.Join(segs, "/") + "$")
			c.Operations = append(c.Operations, op)
		}
	}
	sort.Slice(c.Operations, func(i, j int) bool { return c.Operations[i].ID < c.Operations[j].ID })
	return nil
}

// Operation returns the operation with the given operationId.
func (c *Contract) Operation(id string) *Operation {
	for _, op := range c.Operations {
		if op.ID == id {
			return op
		}
	}
	return nil
}

// match finds the operation serving method and path (relative to the base
// URL) and returns its path parameters.
func (c *Contract) match(method, p string) (*Operation, map[string]string) {
	for _, op := range c.Operations {
		if op.Method != method {
			continue
		}
		m := op.re.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		vals := map[string]string{}
		for i, name := range op.pathNames {
			v, err := url.PathUnescape(m[i+1])
			if err != nil {
				v = m[i+1]
			}
			vals[name] = v
		}
		return op, vals
	}
	return nil, nil
}

// Schema compiles the schema at loc (a document URL and a JSON pointer).
func (c *Contract) Schema(loc string) (*jsonschema.Schema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.schemas[loc]; ok {
		return s, nil
	}
	s, err := c.compiler.Compile(loc)
	if err != nil {
		return nil, err
	}
	c.schemas[loc] = s
	return s, nil
}

// Validate checks a JSON document against the schema at loc.
func (c *Contract) Validate(loc string, raw []byte) error {
	s, err := c.Schema(loc)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	return s.Validate(inst)
}

// ValidateValue checks an already decoded JSON value against the schema at
// loc.
func (c *Contract) ValidateValue(loc string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.Validate(loc, raw)
}

// SchemaNames returns the component schema names of a document (OpenAPIURL
// or AsyncAPIURL), sorted.
func (c *Contract) SchemaNames(docURL string) []string {
	doc := c.OpenAPI
	if docURL == AsyncAPIURL {
		doc = c.AsyncAPI
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	names := make([]string, 0, len(schemas))
	for n := range schemas {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// SchemaURL returns the location of a component schema.
func SchemaURL(docURL, name string) string {
	return docURL + "#" + pointer("components", "schemas", name)
}

// Fixture returns the raw fixture spec/fixtures/<name>.json.
func Fixture(name string) ([]byte, error) {
	return fs.ReadFile(spec.Fixtures, path.Join("fixtures", name+".json"))
}

// Fixtures returns the fixtures of a schema: <name>.json and every
// <name>.<variant>.json, keyed by file name.
func Fixtures(name string) (map[string][]byte, error) {
	entries, err := fs.ReadDir(spec.Fixtures, "fixtures")
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, e := range entries {
		n := e.Name()
		if n != name+".json" && (!strings.HasPrefix(n, name+".") || strings.Count(n, ".") != 2) {
			continue
		}
		raw, err := fs.ReadFile(spec.Fixtures, path.Join("fixtures", n))
		if err != nil {
			return nil, err
		}
		out[n] = raw
	}
	return out, nil
}
