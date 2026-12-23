// Package contracts checks the published schemas and fixtures against each
// other and against the code that reads or emits them. The tests in this file
// use the standard library only and do not evaluate JSON Schema; see
// schema_test.go for that.
package contracts

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

const (
	schemaDir  = "../../contracts"
	fixtureDir = "../../examples/contracts"
)

type fixture struct {
	File       string `json:"file"`
	Schema     string `json:"schema"`
	Valid      bool   `json:"valid"`
	ReaderOnly bool   `json:"readerOnly"`
	Reason     string `json:"reason"`
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func object(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func fixtures(t *testing.T) []fixture {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(readFile(t, filepath.Join(fixtureDir, "index.json"))))
	d.DisallowUnknownFields()
	var index []fixture
	if err := d.Decode(&index); err != nil {
		t.Fatal(err)
	}
	return index
}

func schemas(t *testing.T) map[string]map[string]any {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(schemaDir, "*.schema.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no schemas found: %v", err)
	}
	result := map[string]map[string]any{}
	for _, path := range paths {
		result[strings.TrimSuffix(filepath.Base(path), ".schema.json")] = object(t, readFile(t, path))
	}
	return result
}

func TestFixtureIndexIsComplete(t *testing.T) {
	seen := map[string]bool{}
	covered := map[string]int{}
	known := schemas(t)
	for _, f := range fixtures(t) {
		if seen[f.File] {
			t.Errorf("%s is listed twice", f.File)
		}
		seen[f.File] = true
		kind := "invalid"
		if f.Valid {
			kind = "valid"
		} else if f.ReaderOnly {
			kind = "reader-invalid"
		}
		if !strings.HasPrefix(f.File, f.Schema+"/"+kind+"/") {
			t.Errorf("%s does not match its index entry", f.File)
		}
		if f.Valid == (f.Reason != "") {
			t.Errorf("%s: invalid fixtures need a reason, valid ones have none", f.File)
		}
		if known[f.Schema] == nil {
			t.Errorf("%s names unknown schema %q", f.File, f.Schema)
		}
		covered[f.Schema+"/"+kind]++
	}
	err := filepath.WalkDir(fixtureDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Base(path) == "index.json" {
			return err
		}
		relative, err := filepath.Rel(fixtureDir, path)
		if err == nil && !seen[filepath.ToSlash(relative)] {
			t.Errorf("%s is not in index.json", relative)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range known {
		if covered[name+"/valid"] == 0 || covered[name+"/invalid"] == 0 {
			t.Errorf("%s needs both valid and invalid fixtures", name)
		}
	}
}

// Validators ignore unknown keywords, so a typo would silently drop a rule.
var keywords = []string{
	"$schema", "$id", "title", "description", "type", "const", "enum", "pattern",
	"required", "properties", "additionalProperties", "propertyNames", "oneOf", "items",
	"minLength", "maxLength", "minimum", "maximum", "exclusiveMinimum",
	"minItems", "maxItems", "uniqueItems", "minProperties", "maxProperties",
}

func checkKeywords(t *testing.T, at string, node any) {
	t.Helper()
	schema, ok := node.(map[string]any)
	if !ok {
		if _, boolean := node.(bool); !boolean {
			t.Errorf("%s is not a schema", at)
		}
		return
	}
	for key, value := range schema {
		if !slices.Contains(keywords, key) {
			t.Errorf("%s: unknown or unreviewed keyword %q", at, key)
		}
		switch key {
		case "properties":
			for name, child := range value.(map[string]any) {
				checkKeywords(t, at+"."+name, child)
			}
		case "oneOf":
			for _, child := range value.([]any) {
				checkKeywords(t, at+".oneOf", child)
			}
		case "additionalProperties", "propertyNames", "items":
			checkKeywords(t, at+"."+key, value)
		}
	}
}

func TestSchemaConventions(t *testing.T) {
	for name, schema := range schemas(t) {
		checkKeywords(t, name, schema)
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("%s must declare draft 2020-12", name)
		}
		if id, _ := schema["$id"].(string); !strings.HasSuffix(id, "/contracts/"+name+".schema.json") {
			t.Errorf("%s has $id %q", name, id)
		}
		if schema["additionalProperties"] != false {
			t.Errorf("%s must reject unknown fields", name)
		}
		cut := strings.LastIndex(name, "-")
		want := "forge." + name[:cut] + "/" + name[cut+1:]
		version, _ := schema["properties"].(map[string]any)["schemaVersion"].(map[string]any)
		if version["const"] != want {
			t.Errorf("%s declares version %v, want %s", name, version["const"], want)
		}
	}
}

func TestManifestReaderAgreesWithFixtures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	read := func(data []byte) error {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		_, err := catalog.Read(path)
		return err
	}
	for _, f := range fixtures(t) {
		if f.Schema != "service-v1" {
			continue
		}
		data := readFile(t, filepath.Join(fixtureDir, f.File))
		if err := read(data); (err == nil) != f.Valid {
			t.Errorf("%s: valid=%v but reader returned %v", f.File, f.Valid, err)
		}
		if f.Valid && read(append(data, bytes.Repeat([]byte(" "), 16384)...)) == nil {
			t.Error("reader accepted a manifest over 16 KiB")
		}
	}
}

// emitted runs the real CLI and returns evidence records by fixture name.
func emitted(t *testing.T) map[string][]byte {
	t.Helper()
	if _, err := runner.Python(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	forge := filepath.Join(work, "forge")
	if runtime.GOOS == "windows" {
		forge += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", forge, "../../cmd/forge").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	t.Setenv("FORGE_HOME", filepath.Join(work, "home"))
	project := filepath.Join(work, "sample")
	run := func(succeeds bool, args ...string) []byte {
		t.Helper()
		out, err := exec.Command(forge, args...).Output()
		if (err == nil) != succeeds {
			t.Fatalf("forge %v: %v", args, err)
		}
		return out
	}
	run(true, "project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team")
	run(true, "service", "register", "--manifest", filepath.Join(project, "forge.json"))
	records := map[string][]byte{"passed": run(true, "verify", "--service", "sample-api")}
	id, _ := object(t, records["passed"])["id"].(string)
	var export struct {
		Evidence json.RawMessage `json:"evidence"`
	}
	if err := json.Unmarshal(run(true, "evidence", "export", "--id", id, "--sanitized"), &export); err != nil {
		t.Fatal(err)
	}
	records["passed-redacted"] = export.Evidence
	if err := os.WriteFile(filepath.Join(project, "app.py"), []byte("# changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	records["skipped"] = run(false, "verify", "--service", "sample-api")
	return records
}

// The CLI and the v1 fixtures must have the same fields and state/outcome pair.
func TestEmittedEvidenceMatchesFixtures(t *testing.T) {
	keys := func(value map[string]any) []string {
		result := []string{}
		for key := range value {
			result = append(result, key)
		}
		slices.Sort(result)
		return result
	}
	for name, raw := range emitted(t) {
		got := object(t, raw)
		want := object(t, readFile(t, filepath.Join(fixtureDir, "evidence-v1", "valid", name+".json")))
		if !slices.Equal(keys(got), keys(want)) {
			t.Errorf("%s: CLI fields %v, fixture fields %v", name, keys(got), keys(want))
		}
		for _, field := range []string{"schemaVersion", "adapter", "state", "outcome", "scope", "reason"} {
			if got[field] != want[field] {
				t.Errorf("%s: CLI %s=%v, fixture %v", name, field, got[field], want[field])
			}
		}
	}
}
