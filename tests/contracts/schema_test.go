// These tests evaluate the published JSON Schemas with a test-only validator,
// github.com/google/jsonschema-go. It must not be imported outside tests.
package contracts

import (
	"encoding/json"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func decode(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func compile(t *testing.T, data []byte, options *jsonschema.ResolveOptions) *jsonschema.Resolved {
	t.Helper()
	var schema jsonschema.Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(options)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// metaschema loads the draft 2020-12 metaschema shipped with the validator,
// because the validator itself accepts malformed schemas such as a bad "type".
func metaschema(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/google/jsonschema-go").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "jsonschema", "meta-schemas", "draft2020-12")
	const base = "https://json-schema.org/draft/2020-12/"
	return compile(t, readFile(t, filepath.Join(dir, "schema.json")), &jsonschema.ResolveOptions{
		BaseURI: base + "schema",
		Loader: func(uri *url.URL) (*jsonschema.Schema, error) {
			var schema jsonschema.Schema
			name := strings.TrimPrefix(uri.String(), base)
			return &schema, json.Unmarshal(readFile(t, filepath.Join(dir, filepath.FromSlash(name)+".json")), &schema)
		},
	})
}

func TestSchemasAreWellFormed(t *testing.T) {
	meta := metaschema(t)
	for name, schema := range schemas(t) {
		if err := meta.Validate(schema); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, malformed := range []string{`{"type":"strng"}`, `{"properties":{"a":{"type":"strng"}}}`, `{"required":"a"}`} {
		if meta.Validate(decode(t, []byte(malformed))) == nil {
			t.Errorf("metaschema accepted %s", malformed)
		}
	}
}

func TestFixturesAgainstSchemas(t *testing.T) {
	for _, f := range fixtures(t) {
		if f.ReaderOnly {
			continue
		}
		schema := compile(t, readFile(t, filepath.Join(schemaDir, f.Schema+".schema.json")), nil)
		err := schema.Validate(decode(t, readFile(t, filepath.Join(fixtureDir, f.File))))
		if (err == nil) != f.Valid {
			t.Errorf("%s: valid=%v but validator returned %v", f.File, f.Valid, err)
		}
	}
}

type edgeCase struct {
	Schema string `json:"schema"`
	Base   string `json:"base"`
	Path   []string
	Set    any
	Remove bool
	Reason string
}

func edgeCases(t *testing.T) []edgeCase {
	t.Helper()
	var cases []edgeCase
	if err := json.Unmarshal(readFile(t, filepath.Join("testdata", "edge-cases.json")), &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%d edge cases: %v", len(cases), err)
	}
	return cases
}

// apply makes the case's one change to its valid fixture.
func (c edgeCase) apply(t *testing.T) map[string]any {
	t.Helper()
	value := object(t, readFile(t, filepath.Join(fixtureDir, c.Schema, "valid", c.Base+".json")))
	target, last := value, len(c.Path)-1
	for _, key := range c.Path[:last] {
		target = target[key].(map[string]any)
	}
	if c.Remove {
		if _, exists := target[c.Path[last]]; !exists {
			t.Errorf("%s/%s: %v does not exist", c.Schema, c.Base, c.Path)
		}
		delete(target, c.Path[last])
	} else {
		target[c.Path[last]] = c.Set
	}
	return value
}

// Every edge case must be rejected.
func TestEdgeCasesAreRejected(t *testing.T) {
	for _, c := range edgeCases(t) {
		value := c.apply(t)
		schema := compile(t, readFile(t, filepath.Join(schemaDir, c.Schema+".schema.json")), nil)
		if schema.Validate(value) == nil {
			t.Errorf("%s/%s accepted %v: %s", c.Schema, c.Base, c.Path, c.Reason)
		}
	}
	for name := range schemas(t) {
		schema := compile(t, readFile(t, filepath.Join(schemaDir, name+".schema.json")), nil)
		for _, value := range []any{nil, "text", 1.0, []any{}} {
			if schema.Validate(value) == nil {
				t.Errorf("%s accepted non-object %v", name, value)
			}
		}
	}
}

// ADR 0001 fixes six state/outcome pairs; the other fourteen are never valid.
func TestStateOutcomePairs(t *testing.T) {
	allowed := map[string]bool{
		"running/pending": true, "succeeded/passed": true, "failed/failed": true,
		"failed/skipped": true, "failed/error": true, "cancelled/error": true,
	}
	for _, name := range []string{"evidence-v1", "evidence-v2"} {
		schema := compile(t, readFile(t, filepath.Join(schemaDir, name+".schema.json")), nil)
		seen := map[string]bool{}
		for _, f := range fixtures(t) {
			if f.Schema != name || !f.Valid {
				continue
			}
			value := object(t, readFile(t, filepath.Join(fixtureDir, f.File)))
			seen[value["state"].(string)+"/"+value["outcome"].(string)] = true
			for _, state := range []string{"running", "succeeded", "failed", "cancelled"} {
				for _, outcome := range []string{"pending", "passed", "failed", "skipped", "error"} {
					value["state"], value["outcome"] = state, outcome
					if !allowed[state+"/"+outcome] && schema.Validate(value) == nil {
						t.Errorf("%s accepted %s/%s", f.File, state, outcome)
					}
				}
			}
		}
		for pair := range allowed {
			if !seen[pair] {
				t.Errorf("%s has no valid fixture for %s", name, pair)
			}
		}
	}
}

func TestEmittedEvidenceAgainstSchema(t *testing.T) {
	schema := compile(t, readFile(t, filepath.Join(schemaDir, "evidence-v1.schema.json")), nil)
	for name, raw := range emitted(t) {
		if err := schema.Validate(decode(t, raw)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
