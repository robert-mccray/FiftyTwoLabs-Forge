// Package integration exercises the actual portable Forge executable against
// disposable synthetic state. No container, cloud or external repository is used.
package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/storage"
)

func TestScaffoldRegistryVerificationLifecycle(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("FORGE_HOME", filepath.Join(temp, "state"))
	exe := filepath.Join(temp, "forge")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, "./cmd/forge")
	build.Dir = filepath.Join("..", "..")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, raw)
	}
	run := func(want int, args ...string) []byte {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				got = exit.ExitCode()
			} else {
				t.Fatalf("execute %v: %v", args, err)
			}
		}
		if got != want || (want == 0 && stderr.Len() != 0) || (want != 0 && stderr.Len() == 0) {
			t.Fatalf("%v exit %d want %d\nstdout: %s\nstderr: %s", args, got, want, &stdout, &stderr)
		}
		return stdout.Bytes()
	}
	var diagnostic struct {
		Schema    int  `json:"schema"`
		Inspected bool `json:"state_inspected"`
	}
	if err := json.Unmarshal(run(0, "doctor"), &diagnostic); err != nil || diagnostic.Schema != storage.SchemaVersion || diagnostic.Inspected {
		t.Fatalf("doctor: %+v %v", diagnostic, err)
	}
	if _, err := os.Stat(os.Getenv("FORGE_HOME")); !os.IsNotExist(err) {
		t.Fatalf("doctor created state: %v", err)
	}
	project := filepath.Join(temp, "sample")
	run(2, "project", "init", "--dir", project, "--name", "../escape", "--owner", "sample-team")
	if _, err := os.Stat(project); !os.IsNotExist(err) {
		t.Fatalf("invalid init created path: %v", err)
	}
	run(0, "project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team")
	app := filepath.Join(project, "app.py")
	original, err := os.ReadFile(app)
	if err != nil {
		t.Fatal(err)
	}
	run(1, "project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team")
	if got, err := os.ReadFile(app); err != nil || !bytes.Equal(original, got) {
		t.Fatalf("duplicate init changed sample: %v", err)
	}
	manifest := filepath.Join(project, "forge.json")
	run(0, "service", "register", "--manifest", manifest)
	run(1, "service", "register", "--manifest", manifest)
	var services []struct{ Name string }
	if err := json.Unmarshal(run(0, "service", "list"), &services); err != nil || len(services) != 1 || services[0].Name != "sample-api" {
		t.Fatalf("registry: %+v %v", services, err)
	}
	type record struct {
		ID      string
		Schema  string `json:"schemaVersion"`
		State   string
		Outcome string
		Service string
		Metrics *struct {
			Requests int
			P95      float64 `json:"p95_ms"`
			Rate     float64 `json:"requests_per_second"`
		}
	}
	var pass record
	if err := json.Unmarshal(run(0, "verify", "--service", "sample-api"), &pass); err != nil || pass.Schema != "forge.evidence/v1" || pass.State != "succeeded" || pass.Outcome != "passed" || pass.Metrics == nil || pass.Metrics.Requests != 20 || pass.Metrics.P95 <= 0 || pass.Metrics.Rate <= 0 {
		t.Fatalf("passing evidence: %+v %v", pass, err)
	}
	// Alter the project fixture, never the embedded adapter. A source mismatch
	// cannot run or be scored as a pass.
	if err := os.WriteFile(app, append(append([]byte{}, original...), []byte("\n# synthetic tamper\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	var skip record
	if err := json.Unmarshal(run(1, "verify", "--service", "sample-api"), &skip); err != nil || skip.ID == pass.ID || skip.State != "failed" || skip.Outcome != "skipped" || skip.Metrics != nil {
		t.Fatalf("skipped evidence: %+v %v", skip, err)
	}
	var persisted []record
	if err := json.Unmarshal(run(0, "evidence", "list"), &persisted); err != nil || len(persisted) != 2 || persisted[0].ID != skip.ID || persisted[1].ID != pass.ID {
		t.Fatalf("reopened state: %+v %v", persisted, err)
	}
	var status []struct {
		Service string
		Outcome string
		LastRun string
	}
	if err := json.Unmarshal(run(0, "status"), &status); err != nil || len(status) != 1 || status[0].Service != "sample-api" || status[0].Outcome != "skipped" || status[0].LastRun != skip.ID {
		t.Fatalf("latest status: %+v %v", status, err)
	}
	var exported struct {
		Evidence json.RawMessage
		SHA256   string
	}
	if err := json.Unmarshal(run(0, "evidence", "export", "--id", pass.ID, "--sanitized"), &exported); err != nil {
		t.Fatal(err)
	}
	var sanitized record
	if err := json.Unmarshal(exported.Evidence, &sanitized); err != nil || sanitized.Service != "redacted" || sanitized.ID != pass.ID || strings.Contains(string(exported.Evidence), "sample-api") {
		t.Fatalf("sanitized export: %+v %v", sanitized, err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, exported.Evidence); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(compact.Bytes())); got != exported.SHA256 {
		t.Fatalf("export digest %q != %q", got, exported.SHA256)
	}
	run(1, "evidence", "show", "--id", strings.Repeat("f", 32))
}
