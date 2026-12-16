package common

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) != 1 {
		t.Fatalf("expected exactly one content block, got %d", len(res.Content))
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content block is %T, want mcp.TextContent", res.Content[0])
	}
	return tc.Text
}

// validateAgainst compiles raw and validates value, mirroring what mcp-go's
// WithOutputSchemaValidation (and a spec-compliant client) does to
// structuredContent.
func validateAgainst(t *testing.T, raw json.RawMessage, structured any) {
	t.Helper()

	if len(raw) == 0 {
		t.Fatal("no output schema was generated")
	}

	schemaDoc, err := jsonschema.UnmarshalJSON(bytesReader(raw))
	if err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("schema.json", schemaDoc); err != nil {
		t.Fatalf("add resource: %v", err)
	}
	compiled, err := c.Compile("schema.json")
	if err != nil {
		t.Fatalf("compile schema: %v", err)
	}

	encoded, err := json.Marshal(structured)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytesReader(encoded))
	if err != nil {
		t.Fatalf("unmarshal structured content: %v", err)
	}

	if err := compiled.Validate(doc); err != nil {
		t.Errorf("structuredContent does not satisfy the declared outputSchema:\n%v\n\nschema: %s\n\ncontent: %s",
			err, raw, encoded)
	}
}

func TestOutputResultCarriesTextAndStructuredContent(t *testing.T) {
	out := NewOutput[[]godo.Region]("regions")

	regions := []godo.Region{
		{Slug: "blr1", Name: "Bangalore 1", Available: true, Sizes: []string{"s-1vcpu-1gb"}},
	}

	res, err := out.Result(regions)
	if err != nil {
		t.Fatalf("Result: %v", err)
	}

	// Text content must stay byte-identical to the pre-structured-output
	// behaviour so existing consumers are unaffected.
	want, err := json.MarshalIndent(regions, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	text := textOf(t, res)
	if text != string(want) {
		t.Errorf("text content changed:\n got: %s\nwant: %s", text, want)
	}

	if res.StructuredContent == nil {
		t.Fatal("StructuredContent is nil")
	}

	encoded, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatalf("structuredContent is not a JSON object: %v", err)
	}
	if _, ok := envelope["regions"]; !ok {
		t.Errorf("structuredContent missing %q key, got %s", "regions", encoded)
	}

	validateAgainst(t, out.RawSchema(), res.StructuredContent)
}

// A nil slice marshals to null, which would violate an "array" schema.
func TestOutputNormalizesNilSliceToEmptyArray(t *testing.T) {
	out := NewOutput[[]godo.Region]("regions")

	res, err := out.Result(nil)
	if err != nil {
		t.Fatalf("Result: %v", err)
	}

	encoded, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"regions":[]}` {
		t.Errorf("nil slice: got %s, want {\"regions\":[]}", encoded)
	}

	validateAgainst(t, out.RawSchema(), res.StructuredContent)
}

// These are the godo types that break mcp-go's own WithOutputSchema reflector:
// godo.Action embeds godo.Timestamp (a struct that marshals as a string) and
// godo.App is self-referential through godo.DeploymentProgressStep.
func TestOutputHandlesGodoTypesThatBreakTheSDKReflector(t *testing.T) {
	t.Run("action embeds Timestamp", func(t *testing.T) {
		out := NewOutput[*godo.Action]("action")
		ts := &godo.Timestamp{Time: time.Now().UTC()}
		res, err := out.Result(&godo.Action{ID: 1, Status: "completed", Type: "create", StartedAt: ts, CompletedAt: ts})
		if err != nil {
			t.Fatal(err)
		}
		validateAgainst(t, out.RawSchema(), res.StructuredContent)
	})

	t.Run("recursive app spec", func(t *testing.T) {
		out := NewOutput[[]godo.App]("apps")
		res, err := out.Result([]godo.App{{
			ID:        "009ef225-576d-4920-88a4-8d4f4af7ba41",
			Spec:      &godo.AppSpec{Name: "logpoison-aspnetapp"},
			Region:    &godo.AppRegion{Slug: "blr", Label: "Bangalore", Continent: "Asia"},
			CreatedAt: time.Now().UTC(),
		}})
		if err != nil {
			t.Fatal(err)
		}
		validateAgainst(t, out.RawSchema(), res.StructuredContent)
	})

	t.Run("droplet", func(t *testing.T) {
		out := NewOutput[[]godo.Droplet]("droplets")
		res, err := out.Result([]godo.Droplet{{ID: 1, Name: "web-1", Status: "active"}})
		if err != nil {
			t.Fatal(err)
		}
		validateAgainst(t, out.RawSchema(), res.StructuredContent)
	})

	t.Run("kubernetes cluster", func(t *testing.T) {
		out := NewOutput[[]godo.KubernetesCluster]("clusters")
		res, err := out.Result([]godo.KubernetesCluster{{ID: "abc", Name: "k8s-1"}})
		if err != nil {
			t.Fatal(err)
		}
		validateAgainst(t, out.RawSchema(), res.StructuredContent)
	})
}

type paginatedRepos struct {
	Repositories []*godo.RepositoryV2 `json:"repositories"`
	Meta         *godo.Meta           `json:"meta,omitempty"`
}

func TestObjectOutputPublishesPayloadWithoutAnEnvelope(t *testing.T) {
	out := NewObjectOutput[paginatedRepos]()

	payload := paginatedRepos{
		Repositories: []*godo.RepositoryV2{{Name: "repo1", RegistryName: "reg"}},
		Meta:         &godo.Meta{Total: 1, Page: 1, Pages: 1},
	}

	res, err := out.Result(payload)
	if err != nil {
		t.Fatalf("Result: %v", err)
	}

	// The payload is already an object, so structuredContent and the text
	// block carry the same JSON.
	encoded, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var structured, fromText paginatedRepos
	if err := json.Unmarshal(encoded, &structured); err != nil {
		t.Fatalf("structuredContent: %v", err)
	}
	if err := json.Unmarshal([]byte(textOf(t, res)), &fromText); err != nil {
		t.Fatalf("text content: %v", err)
	}
	if len(structured.Repositories) != 1 || structured.Repositories[0].Name != "repo1" {
		t.Errorf("unexpected structuredContent: %s", encoded)
	}
	if len(fromText.Repositories) != len(structured.Repositories) {
		t.Errorf("text and structured content disagree: %s", encoded)
	}

	validateAgainst(t, out.RawSchema(), res.StructuredContent)
}

// MCP requires the output schema root to be an object, so the root must be
// inlined rather than emitted as a top-level $ref.
func TestObjectOutputSchemaRootIsAnInlinedObject(t *testing.T) {
	out := NewObjectOutput[paginatedRepos]()

	var schema struct {
		Type  string                     `json:"type"`
		Ref   string                     `json:"$ref"`
		Props map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(out.RawSchema(), &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}

	if schema.Type != "object" {
		t.Errorf("top-level type = %q, want \"object\"", schema.Type)
	}
	if schema.Ref != "" {
		t.Errorf("top-level schema is a $ref (%q), which is not an object", schema.Ref)
	}
	if _, ok := schema.Props["repositories"]; !ok {
		t.Errorf("schema does not describe the payload fields: %s", out.RawSchema())
	}
}

// A nil pointer payload would serialise to null, but structuredContent has to
// be an object.
func TestObjectOutputNormalizesNilPayloadToEmptyObject(t *testing.T) {
	out := NewObjectOutput[*paginatedRepos]()

	res, err := out.Result(nil)
	if err != nil {
		t.Fatalf("Result: %v", err)
	}

	encoded, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != "{}" {
		t.Errorf("nil payload: got %s, want {}", encoded)
	}

	validateAgainst(t, out.RawSchema(), res.StructuredContent)
}

func TestResultRawPublishesPayloadThatSatisfiesTheSchema(t *testing.T) {
	out := NewOutput[struct {
		Name string `json:"name,omitempty"`
	}]("item")

	res := out.ResultRaw(`{"name":"hello"}`, json.RawMessage(`{"name":"hello"}`))
	if res.IsError {
		t.Fatal("a matching payload returned an error result")
	}
	validateAgainst(t, out.RawSchema(), res.StructuredContent)
	if textOf(t, res) != `{"name":"hello"}` {
		t.Fatalf("text = %q, want the original document", textOf(t, res))
	}
}

func TestResultRawOmitsStructuredContentThatFailsTheSchema(t *testing.T) {
	out := NewOutput[struct {
		Name string `json:"name,omitempty"`
	}]("item")

	// name is declared as a string, so a number must not be published.
	res := out.ResultRaw(`{"name":12345}`, json.RawMessage(`{"name":12345}`))
	if res.IsError {
		t.Fatal("schema mismatch returned an error result")
	}
	if res.StructuredContent != nil {
		t.Fatalf("structuredContent = %#v, want nil", res.StructuredContent)
	}
	if textOf(t, res) != `{"name":12345}` {
		t.Fatalf("text = %q, want the original document", textOf(t, res))
	}
}

func TestResultRawOmitsStructuredContentForInvalidJSON(t *testing.T) {
	out := NewOutput[struct {
		Name string `json:"name,omitempty"`
	}]("item")

	res := out.ResultRaw("not json", json.RawMessage("not json"))
	if res.IsError {
		t.Fatal("invalid JSON returned an error result")
	}
	if res.StructuredContent != nil {
		t.Fatalf("structuredContent = %#v, want nil", res.StructuredContent)
	}
	if textOf(t, res) != "not json" {
		t.Fatalf("text = %q, want the original body", textOf(t, res))
	}
}

func TestOutputSchemaHasNoBooleanSubschemas(t *testing.T) {
	type withAny struct {
		Result any            `json:"result,omitempty"`
		Meta   map[string]any `json:"meta,omitempty"`
		Feeds  []any          `json:"feeds,omitempty"`
		Flag   bool           `json:"flag,omitempty"`
	}

	t.Run("envelope around any", func(t *testing.T) {
		out := NewOutput[any]("reserved_ip")
		want := `{"type":"object","properties":{"reserved_ip":{}},"required":["reserved_ip"]}`
		if got := string(out.RawSchema()); !jsonEqual(t, got, want) {
			t.Fatalf("schema = %s, want %s", got, want)
		}
		validateAgainst(t, out.RawSchema(), map[string]any{"reserved_ip": map[string]any{"ip": "1.2.3.4"}})
	})

	t.Run("struct with any fields", func(t *testing.T) {
		out := NewObjectOutput[withAny]()
		var schema struct {
			Props map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(out.RawSchema(), &schema); err != nil {
			t.Fatalf("schema is not valid JSON: %v", err)
		}
		for _, field := range []string{"result", "meta", "feeds"} {
			if !bytes.HasPrefix(bytes.TrimSpace(schema.Props[field]), []byte("{")) {
				t.Errorf("property %q = %s, want an object schema", field, schema.Props[field])
			}
		}
		if bytes.Contains(out.RawSchema(), []byte(`"items":true`)) {
			t.Errorf("items is still a boolean schema: %s", out.RawSchema())
		}
		validateAgainst(t, out.RawSchema(), withAny{Result: []int{1}, Meta: map[string]any{"k": 1}, Feeds: []any{"x"}, Flag: true})
	})
}

func jsonEqual(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal([]byte(a), &x); err != nil {
		t.Fatalf("unmarshal %s: %v", a, err)
	}
	if err := json.Unmarshal([]byte(b), &y); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
	xb, _ := json.Marshal(x)
	yb, _ := json.Marshal(y)
	return bytes.Equal(xb, yb)
}

func TestOutputSchemaIsAnObjectEnvelope(t *testing.T) {
	out := NewOutput[[]godo.Region]("regions")

	var schema struct {
		Type     string              `json:"type"`
		Props    map[string]any      `json:"properties"`
		Required []string            `json:"required"`
		Defs     map[string]struct{} `json:"$defs"`
	}
	if err := json.Unmarshal(out.RawSchema(), &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}

	// MCP requires the top-level output schema to be type "object".
	if schema.Type != "object" {
		t.Errorf("top-level type = %q, want \"object\"", schema.Type)
	}
	if _, ok := schema.Props["regions"]; !ok {
		t.Errorf("schema has no %q property: %s", "regions", out.RawSchema())
	}
	if len(schema.Required) != 1 || schema.Required[0] != "regions" {
		t.Errorf("required = %v, want [regions]", schema.Required)
	}
	// $defs must be hoisted to the root or the payload's $ref pointers dangle.
	if len(schema.Defs) == 0 {
		t.Errorf("$defs was not hoisted to the schema root: %s", out.RawSchema())
	}
}

// MCP types every root property of an outputSchema as an object schema, and
// strict clients (Cloudflare's MCP portal, for one) reject the whole tools/list
// when one is the boolean `true` — which is what an untyped (Go `any`) payload
// or field reflects to.
func TestOutputSchemaRootPropertiesAreObjects(t *testing.T) {
	type untypedField struct {
		Result any `json:"result"`
		Size   int `json:"size"`
	}

	cases := map[string]json.RawMessage{
		"envelope around an untyped payload":   NewOutput[any]("reserved_ip").RawSchema(),
		"inlined object with an untyped field": NewObjectOutput[untypedField]().RawSchema(),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var schema struct {
				Props map[string]json.RawMessage `json:"properties"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("schema is not valid JSON: %v", err)
			}
			if len(schema.Props) == 0 {
				t.Fatalf("schema has no properties: %s", raw)
			}
			for prop, sub := range schema.Props {
				var obj map[string]any
				if err := json.Unmarshal(sub, &obj); err != nil {
					t.Errorf("property %q is %s, want an object schema: %s", prop, sub, raw)
				}
			}
		})
	}
}

// `{}` must still accept anything `true` did: every JSON value validates.
func TestUntypedOutputStillAcceptsAnyPayload(t *testing.T) {
	out := NewOutput[any]("reserved_ip")
	for _, payload := range []any{
		map[string]any{"ip": "203.0.113.7", "region": map[string]any{"slug": "nyc3"}},
		[]any{map[string]any{"ip": "2001:db8::1", "region_slug": "nyc3"}},
		"text",
		42,
		nil,
	} {
		res, err := out.Result(payload)
		if err != nil {
			t.Fatalf("Result(%v): %v", payload, err)
		}
		validateAgainst(t, out.RawSchema(), res.StructuredContent)
	}
}
