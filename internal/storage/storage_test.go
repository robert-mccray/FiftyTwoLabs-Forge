package storage

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

// Run the cross-platform SQLite integration suite in the standard Go CI gate.
func TestSQLiteBridge(t *testing.T) {
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, python, "-I", "-B", "bridge_test.py").CombinedOutput()
	if err != nil {
		t.Fatalf("SQLite integration suite: %v\n%s", err, out)
	}
	t.Log(string(out))
}

func TestSchemaVersion(t *testing.T) {
	t.Setenv("FORGE_HOME", t.TempDir())
	s, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Schema int }
	if err := s.Call(context.Background(), "doctor", nil, &result); err != nil {
		t.Fatal(err)
	}
	if result.Schema != SchemaVersion {
		t.Fatalf("schema %d, expected %d", result.Schema, SchemaVersion)
	}
}
