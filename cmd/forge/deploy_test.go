package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

// snapshot returns the contents of every file in a directory.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(raw)
	}
	return files
}

const kindConfig = `{"kind":"Config","apiVersion":"v1","current-context":"kind-forge-local","clusters":[{"name":"kind-forge-local","cluster":{"server":"https://127.0.0.1:41234","certificate-authority-data":"DATA+OMITTED"}}],` +
	`"users":[{"name":"kind-forge-local","user":{"client-certificate-data":"DATA+OMITTED","client-key-data":"DATA+OMITTED"}}],` +
	`"contexts":[{"name":"kind-forge-local","context":{"cluster":"kind-forge-local","user":"kind-forge-local"}}]}`

func TestDeployPlan(t *testing.T) {
	home, bin := filepath.Join(t.TempDir(), "state"), t.TempDir()
	name := "kubectl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, name), "./testdata/fakekubectl").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	t.Setenv("FORGE_HOME", home)
	t.Setenv("FORGE_TEST_SECRET", "synthetic-secret")
	path := os.Getenv("PATH")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+path)
	project := filepath.Join(t.TempDir(), "sample")
	run := func(ctx context.Context, want int, args ...string) (stdout, stderr string) {
		t.Helper()
		var out, errs bytes.Buffer
		if code := runCLI(ctx, args, &out, &errs); code != want {
			t.Fatalf("%v: exit %d, want %d: %s", args, code, want, errs.String())
		}
		return out.String(), errs.String()
	}
	reply := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, "reply"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := func() []string {
		raw, _ := os.ReadFile(filepath.Join(bin, "calls")) // missing means none
		return strings.Split(strings.TrimSpace(string(raw)), "\n")
	}
	ctx := context.Background()
	plan := []string{"deploy", "plan", "--service", "sample-api", "--environment", "local"}
	// Planning must not even create the state directory.
	reply(kindConfig)
	if _, stderr := run(ctx, 1, plan...); !strings.Contains(stderr, "register a service first") {
		t.Errorf("no state: %s", stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("planning created the state directory: %v", err)
	}
	run(ctx, 0, "project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team")
	run(ctx, 0, "service", "register", "--manifest", filepath.Join(project, "forge.json"))
	before := snapshot(t, home)

	reply(kindConfig)
	out, _ := run(ctx, 0, plan...)
	var printed struct {
		ID      string
		Plan    json.RawMessage
		Applied *bool
	}
	if err := json.Unmarshal([]byte(out), &printed); err != nil || printed.Applied == nil || *printed.Applied {
		t.Fatalf("%v: %s", err, out)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, printed.Plan); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(compact.Bytes())); got != printed.ID {
		t.Errorf("ID %s does not match the printed plan, %s", printed.ID, got)
	}
	if !strings.Contains(out, templateFingerprint()) || strings.Contains(out, "OMITTED") {
		t.Errorf("plan: %s", out)
	}

	for what, text := range map[string]string{
		"remote cluster": strings.Replace(kindConfig, "127.0.0.1", "10.0.0.1", 1),
		"flood":          "flood",
		"fail":           "fail",
	} {
		reply(text)
		if out, stderr := run(ctx, 1, plan...); out != "" || strings.Contains(stderr, "synthetic") {
			t.Errorf("%s: printed %s %s", what, out, stderr)
		}
	}
	reply("hang")
	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	begun := time.Now()
	run(short, 1, plan...)
	if took := time.Since(begun); took > 15*time.Second {
		t.Errorf("a hanging kubectl was stopped after %s", took)
	}

	// kubectl only ever got the one read-only command, without other settings.
	const want = "config view --minify --context=kind-forge-local --output=json kuberc=false secret="
	made := calls()
	if len(made) != 5 {
		t.Errorf("kubectl calls: %d, want 5", len(made))
	}
	for _, call := range made {
		if call != want {
			t.Errorf("kubectl was run with %q", call)
		}
	}

	// These are refused before kubectl is needed.
	reply(kindConfig)
	run(ctx, 2, "deploy", "apply", "--plan", "x")
	run(ctx, 2, "deploy")
	run(ctx, 2, "deploy", "plan", "--service", "sample-api", "--environment", "production")
	run(ctx, 2, "deploy", "plan", "--service", "sample-api")
	run(ctx, 2, append(plan, "--context", "production")...)
	run(ctx, 1, "deploy", "plan", "--service", "missing-api", "--environment", "local")
	if err := os.WriteFile(filepath.Join(project, "app.py"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, stderr := run(ctx, 1, plan...); !strings.Contains(stderr, "no longer matches") {
		t.Errorf("changed project: %s", stderr)
	}
	if after := calls(); len(after) != len(made) {
		t.Errorf("kubectl was run for a refused plan: %v", after[len(made):])
	}
	if after := snapshot(t, home); !maps.Equal(before, after) {
		t.Error("planning changed local state")
	}

	// An older database is refused, not upgraded.
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	const downgrade = "import sqlite3, sys; db = sqlite3.connect(sys.argv[1]); db.execute('PRAGMA user_version=1'); db.commit(); db.close()"
	if out, err := exec.Command(python, "-c", downgrade, filepath.Join(home, "forge.sqlite3")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	before = snapshot(t, home)
	if _, stderr := run(ctx, 1, plan...); !strings.Contains(stderr, "schema 1") {
		t.Errorf("older database: %s", stderr)
	}
	if after := snapshot(t, home); !maps.Equal(before, after) {
		t.Error("planning changed an older database")
	}
}
