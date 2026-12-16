package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/invopop/jsonschema"
	"github.com/mark3labs/mcp-go/mcp"
	jsonschemav6 "github.com/santhosh-tekuri/jsonschema/v6"
)

// Output owns both halves of MCP's structured output contract for one tool:
// Schema() declares the outputSchema, Result() emits the matching
// structuredContent. Because one value drives both, they cannot drift.
//
// A field name wraps the payload, which is how array-returning tools satisfy
// MCP's object-root requirement:
//
//	var actionsOut = common.NewOutput[[]godo.Action]("actions")
//	mcp.NewTool("action-list", actionsOut.Schema(), ...)
//	return actionsOut.Result(actions) // {"actions": [...]}
type Output[T any] struct {
	field string // "" publishes T directly, with no envelope
	once  sync.Once
	raw   json.RawMessage

	schemaOnce sync.Once
	compiled   *jsonschemav6.Schema
}

// NewOutput publishes T under field ("droplet", "droplets", …).
func NewOutput[T any](field string) *Output[T] {
	return &Output[T]{field: field}
}

// NewObjectOutput publishes T as structuredContent as-is. Use it for result
// structs that already pair a collection with its metadata, where an envelope
// would add a redundant second key. T must be a struct or a pointer to one.
func NewObjectOutput[T any]() *Output[T] {
	return &Output[T]{}
}

// Field is the structuredContent key, or "" when T is published directly.
func (o *Output[T]) Field() string { return o.field }

// Schema declares this Output as the tool's outputSchema.
func (o *Output[T]) Schema() mcp.ToolOption {
	return mcp.WithRawOutputSchema(o.RawSchema())
}

// RawSchema is the generated schema, reflected once on first use. Exported so
// tests can assert that the schema and the emitted payload agree.
func (o *Output[T]) RawSchema() json.RawMessage {
	o.once.Do(func() {
		raw, err := buildSchema[T](o.field)
		if err != nil {
			// A tool without an output schema still works, so degrade instead
			// of failing the server; the registry guard test catches this.
			return
		}
		o.raw = raw
	})
	return o.raw
}

// Result pairs the text content tools returned before structured output
// existed with the equivalent structuredContent.
func (o *Output[T]) Result(payload T) (*mcp.CallToolResult, error) {
	text, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal error: %w", err)
	}

	return o.result(string(text), text), nil
}

// ResultWithText publishes payload as structuredContent while keeping text as
// the text content. Use it for tools whose text half is a rendering of the
// payload rather than its JSON, such as a markdown table the client is meant
// to display verbatim. Callers must derive text from the same payload, or the
// two halves will disagree.
func (o *Output[T]) ResultWithText(text string, payload T) (*mcp.CallToolResult, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal error: %w", err)
	}

	return o.result(text, encoded), nil
}

func (o *Output[T]) result(text string, encoded json.RawMessage) *mcp.CallToolResult {
	res := mcp.NewToolResultText(text)
	res.StructuredContent = o.structured(encoded)
	return res
}

// ResultRaw publishes already-encoded JSON as structuredContent, keeping text
// as given. Use it when the payload reaches the handler as bytes that must not
// be reshaped — an upstream API's response passed through verbatim — so that
// structuredContent stays byte-for-byte what the API said even where T models
// only the fields this server knows about. Decoding into T and re-encoding
// would silently drop the rest.
//
// This trades the compiler's guarantee that the payload matches T for that
// fidelity, which is sound only because the generated schema requires nothing
// and permits additional properties: a response carrying unknown fields still
// validates. A known field arriving with an unexpected type, or bytes that
// are not JSON at all, cannot. Those are omitted from structuredContent
// rather than published, so a client validating the schema does not fail a
// call whose text half is still the upstream body.
func (o *Output[T]) ResultRaw(text string, encoded json.RawMessage) *mcp.CallToolResult {
	res := mcp.NewToolResultText(text)
	if !json.Valid(encoded) {
		return res
	}
	structured := o.structured(encoded)
	if !o.accepts(structured) {
		return res
	}
	res.StructuredContent = structured
	return res
}

// accepts reports whether structured satisfies this Output's schema. A schema
// that was never generated or will not compile does not accept, so ResultRaw
// falls back to text instead of publishing content nothing can validate.
func (o *Output[T]) accepts(structured any) bool {
	compiled := o.compiledSchema()
	if compiled == nil {
		return false
	}
	encoded, err := json.Marshal(structured)
	if err != nil {
		return false
	}
	doc, err := jsonschemav6.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		return false
	}
	return compiled.Validate(doc) == nil
}

func (o *Output[T]) compiledSchema() *jsonschemav6.Schema {
	o.schemaOnce.Do(func() {
		raw := o.RawSchema()
		if len(raw) == 0 {
			return
		}
		doc, err := jsonschemav6.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return
		}
		c := jsonschemav6.NewCompiler()
		if err := c.AddResource("output-schema.json", doc); err != nil {
			return
		}
		o.compiled, _ = c.Compile("output-schema.json")
	})
	return o.compiled
}

// structured shapes the encoded payload for structuredContent, keeping it a
// JSON object even when the payload itself encodes to null.
func (o *Output[T]) structured(text json.RawMessage) any {
	if o.field != "" {
		return map[string]json.RawMessage{o.field: emptyForNull[T](text)}
	}
	if string(text) == "null" {
		return json.RawMessage("{}")
	}
	return text
}

// emptyForNull maps a null payload to [] or {} so that nil collections still
// satisfy an "array"/"object" schema.
func emptyForNull[T any](encoded json.RawMessage) json.RawMessage {
	if string(encoded) != "null" {
		return encoded
	}
	switch derefKind(reflect.TypeFor[T]()) {
	case reflect.Slice, reflect.Array:
		return json.RawMessage("[]")
	case reflect.Map:
		return json.RawMessage("{}")
	default:
		return encoded
	}
}

func derefKind(t reflect.Type) reflect.Kind {
	for t != nil && t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t == nil {
		return reflect.Invalid
	}
	return t.Kind()
}

// buildSchema reflects T, nesting it under field when one is given and
// inlining it at the root otherwise.
func buildSchema[T any](field string) (json.RawMessage, error) {
	t := reflect.TypeFor[T]()

	r := outputReflector()
	// Inlining keeps an envelope-less root an object rather than a bare $ref.
	r.ExpandedStruct = field == ""

	schema := r.ReflectFromType(t)
	if schema == nil {
		return nil, fmt.Errorf("output schema: reflecting %s produced no schema", t)
	}

	// $defs and $schema are only meaningful at the document root, and the
	// payload's $ref pointers are rooted at "#", so the definitions move up.
	defs := schema.Definitions
	schema.Definitions, schema.Version, schema.ID = nil, "", ""

	payload, err := relaxedTree(schema)
	if err != nil {
		return nil, fmt.Errorf("output schema: %s: %w", t, err)
	}

	root, inlined := payload.(map[string]any)
	switch {
	case field != "":
		root = map[string]any{
			"properties": map[string]any{field: payload},
			"required":   []string{field},
		}
	case !inlined:
		return nil, fmt.Errorf("output schema: %s did not reflect to an object schema", t)
	}
	// MCP requires an object root, which relaxedTree would otherwise widen to
	// admit null as well.
	root["type"] = "object"
	objectProperties(root)

	if len(defs) > 0 {
		defsTree, err := relaxedTree(defs)
		if err != nil {
			return nil, fmt.Errorf("output schema: $defs for %s: %w", t, err)
		}
		root["$defs"] = defsTree
	}

	return json.Marshal(objectSubschemas(root))
}

// Keywords whose values are subschemas, grouped by how they hold them. Other
// keywords (enum, const, default, readOnly, ...) hold data, not schemas.
var (
	subschemaKeywords = []string{
		"items", "additionalProperties", "additionalItems", "contains", "propertyNames",
		"not", "if", "then", "else", "unevaluatedItems", "unevaluatedProperties",
	}
	subschemaMapKeywords   = []string{"properties", "patternProperties", "dependentSchemas", "$defs", "definitions"}
	subschemaArrayKeywords = []string{"allOf", "anyOf", "oneOf", "prefixItems", "items"}
)

// objectSubschemas rewrites boolean subschemas to their object form: true
// becomes {} and false becomes {"not":{}}. invopop emits true for any empty
// schema (an any field, a map[string]any value), which JSON Schema accepts but
// MCP clients validating against the TypeScript spec do not: they require
// object subschemas and drop the server's whole tool list over one boolean.
func objectSubschemas(node any) any {
	switch v := node.(type) {
	case bool:
		if v {
			return map[string]any{}
		}
		return map[string]any{"not": map[string]any{}}
	case map[string]any:
		for _, kw := range subschemaKeywords {
			if child, ok := v[kw]; ok {
				if _, tuple := child.([]any); !tuple {
					v[kw] = objectSubschemas(child)
				}
			}
		}
		for _, kw := range subschemaMapKeywords {
			if m, ok := v[kw].(map[string]any); ok {
				for name, child := range m {
					m[name] = objectSubschemas(child)
				}
			}
		}
		for _, kw := range subschemaArrayKeywords {
			if arr, ok := v[kw].([]any); ok {
				for i, child := range arr {
					arr[i] = objectSubschemas(child)
				}
			}
		}
		return v
	default:
		return node
	}
}

// outputReflector configures invopop for godo types:
//   - $defs on (handles recursion; smaller than full inline)
//   - required only from explicit jsonschema tags (not omitempty)
//   - additionalProperties allowed (API may add fields)
//
// Prefer this over mcp.WithOutputSchema, which fails on Timestamp/recursion.
func outputReflector() *jsonschema.Reflector {
	return &jsonschema.Reflector{
		RequiredFromJSONSchemaTags: true,
		AllowAdditionalProperties:  true,
		Mapper:                     schemaForCustomMarshaler,
	}
}

// schemaForCustomMarshaler probes json.Marshaler types for their real JSON
// kind (e.g. godo.Timestamp → date-time string). Returns nil for structural fallback.
func schemaForCustomMarshaler(t reflect.Type) *jsonschema.Schema {
	if t == reflect.TypeFor[time.Time]() {
		return nil // invopop already models time.Time correctly.
	}
	// json.Number has a string kind but always encodes as a bare number,
	// including the empty zero value, which encoding/json writes as 0.
	if t == reflect.TypeFor[json.Number]() {
		return &jsonschema.Schema{Type: "number"}
	}
	if !implementsJSONMarshaler(t) {
		return nil
	}

	encoded, err := json.Marshal(reflect.New(t).Interface())
	if err != nil {
		return nil
	}
	encoded = bytes.TrimSpace(encoded)
	if len(encoded) == 0 {
		return nil
	}

	switch encoded[0] {
	case '"':
		s := &jsonschema.Schema{Type: "string"}
		var probe string
		if json.Unmarshal(encoded, &probe) == nil {
			if _, err := time.Parse(time.RFC3339, probe); err == nil {
				s.Format = "date-time"
			}
		}
		return s
	case '[':
		return &jsonschema.Schema{Type: "array"}
	case 't', 'f':
		return &jsonschema.Schema{Type: "boolean"}
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return &jsonschema.Schema{Type: "number"}
	default:
		return nil
	}
}

func implementsJSONMarshaler(t reflect.Type) bool {
	marshaler := reflect.TypeFor[json.Marshaler]()
	return t.Implements(marshaler) || reflect.PointerTo(t).Implements(marshaler)
}

// relaxedTree decodes v into a schema tree and widens each declared type to
// also admit null, matching nilable API fields that serialise as null.
func relaxedTree(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	return allowNull(tree), nil
}

// allowNull rewrites "type": "X" → "type": ["X", "null"].
func allowNull(node any) any {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			// Property named "type" is a nested schema, not a type keyword.
			if key == "type" {
				if name, ok := child.(string); ok {
					if name != "null" {
						v[key] = []any{name, "null"}
					}
					continue
				}
			}
			v[key] = allowNull(child)
		}
		return v
	case []any:
		for i := range v {
			v[i] = allowNull(v[i])
		}
		return v
	default:
		return node
	}
}

// objectProperties rewrites a boolean `true` property schema to `{}`. An untyped
// payload or field (Go `any`) reflects to `true`, which JSON Schema accepts but
// MCP's Tool.outputSchema does not: it types every root property as an object,
// and strict clients (Cloudflare's MCP portal, for one) reject the whole
// tools/list over it. `{}` accepts exactly the same documents.
func objectProperties(root map[string]any) {
	props, ok := root["properties"].(map[string]any)
	if !ok {
		return
	}
	for name, schema := range props {
		if accept, ok := schema.(bool); ok && accept {
			props[name] = map[string]any{}
		}
	}
}
