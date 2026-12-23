package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestValidation(t *testing.T) {
	valid := Manifest{Schema: Schema, Name: "sample", Owner: "team", Template: Template, Adapters: []string{Adapter}, Environment: "local"}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../outside", "UPPER", "bad space", ""} {
		m := valid
		m.Name = name
		if m.Validate() == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	m := valid
	m.Adapters = []string{"shell"}
	if m.Validate() == nil {
		t.Fatal("arbitrary adapter accepted")
	}
	m = valid
	m.Environment = "production"
	if m.Validate() == nil {
		t.Fatal("production accepted")
	}
}

func TestStrictManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.json")
	for _, value := range []string{
		`{"schemaVersion":"forge.service/v1","command":"sh"}`,
		`{} {}`,
		`{"name":"a","name":"b"}`,
	} {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(path); err == nil {
			t.Fatalf("accepted %s", value)
		}
	}
}
