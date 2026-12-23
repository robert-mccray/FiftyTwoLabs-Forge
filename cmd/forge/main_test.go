package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/evidence"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/storage"
)

func TestReadOnlyDiagnosticsAndInvalidDispatch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "absent-state")
	t.Setenv("FORGE_HOME", home)
	ctx := context.Background()
	cases := []struct {
		args []string
		ok   bool
	}{
		{nil, true}, {[]string{"help"}, true}, {[]string{"--help"}, true},
		{[]string{"-h"}, true}, {[]string{"version"}, true}, {[]string{"doctor"}, true},
		{[]string{"unknown"}, false}, {[]string{"doctor", "extra"}, false},
		{[]string{"version", "extra"}, false}, {[]string{"help", "extra"}, false},
		{[]string{"service"}, false}, {[]string{"service", "unknown"}, false},
		{[]string{"service", "register"}, false}, {[]string{"service", "list", "extra"}, false},
		{[]string{"evidence", "unknown"}, false}, {[]string{"evidence", "export", "--id", "x"}, false},
		{[]string{"verify"}, false}, {[]string{"status", "extra"}, false},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := cli(ctx, tc.args, &out)
		if (err == nil) != tc.ok {
			t.Fatalf("%v: result %v, expected success=%v", tc.args, err, tc.ok)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("%v touched state: %v", tc.args, err)
		}
		if len(tc.args) == 1 && tc.args[0] == "doctor" {
			var diagnostic map[string]any
			if err := json.Unmarshal(out.Bytes(), &diagnostic); err != nil {
				t.Fatal(err)
			}
			if diagnostic["state_inspected"] != false || diagnostic["python"] == nil || diagnostic["sqlite"] == nil {
				t.Fatalf("unexpected diagnostic: %v", diagnostic)
			}
		}
	}
}

// Compile and exercise the real process boundary, not just cli's returned error.
func TestExecutableSmoke(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "forge")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if output, err := exec.CommandContext(ctx, "go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build executable: %v: %s", err, output)
	}
	home := filepath.Join(dir, "absent-state")
	t.Setenv("FORGE_HOME", home)
	invoke := func(want int, args ...string) []byte {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			} else {
				t.Fatalf("%v: could not execute: %v", args, err)
			}
		}
		if code != want {
			t.Fatalf("%v: exit=%d want=%d stdout=%q stderr=%q", args, code, want, stdout.String(), stderr.String())
		}
		if (want == 0 && stderr.Len() != 0) || (want != 0 && (stdout.Len() != 0 || !bytes.Contains(stderr.Bytes(), []byte("forge:")))) {
			t.Fatalf("%v: unexpected stdout/stderr: %q / %q", args, stdout.String(), stderr.String())
		}
		return stdout.Bytes()
	}
	assertAbsent := func() {
		t.Helper()
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("unexpected state creation: %v", err)
		}
	}
	if got := bytes.TrimSpace(invoke(0, "version")); string(got) != version {
		t.Fatalf("unexpected version: %q", got)
	}
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		if got := invoke(0, args...); !bytes.Contains(got, []byte("forge doctor")) {
			t.Fatalf("missing help text: %q", got)
		}
	}
	var diagnostic map[string]any
	if err := json.Unmarshal(invoke(0, "doctor"), &diagnostic); err != nil || diagnostic["state_inspected"] != false || diagnostic["python"] == nil || diagnostic["sqlite"] == nil || diagnostic["schema"] != float64(storage.SchemaVersion) {
		t.Fatalf("invalid diagnostic: %v, %v", diagnostic, err)
	}
	for _, args := range [][]string{
		{"unknown"}, {"doctor", "extra"}, {"help", "extra"}, {"version", "extra"},
		{"service"}, {"service", "list", "extra"}, {"service", "show", "--name", "../escape"},
		{"project", "init"}, {"verify"}, {"verify", "--service", "../escape"},
		{"evidence", "export", "--id", "x"}, {"status", "extra"},
	} {
		invoke(2, args...)
		assertAbsent()
	}
	assertAbsent()
	project := filepath.Join(dir, "invalid-project")
	invoke(2, "project", "init", "--dir", project, "--name", "BAD_NAME", "--owner", "sample-team")
	invoke(2, "project", "init", "--dir", project, "--name", "sample-api", "--owner", "BAD_OWNER")
	if _, err := os.Stat(project); !os.IsNotExist(err) {
		t.Fatalf("invalid project created output: %v", err)
	}
	invoke(1, "service", "register", "--manifest", filepath.Join(dir, "missing.json"))
	assertAbsent()

	// An existing unreadable-as-SQLite state file must remain byte-identical.
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(home, "forge.sqlite3")
	sentinel := []byte("synthetic non-database sentinel")
	if err := os.WriteFile(db, sentinel, 0600); err != nil {
		t.Fatal(err)
	}
	invoke(0, "doctor")
	invoke(2, "unknown")
	if got, err := os.ReadFile(db); err != nil || !bytes.Equal(got, sentinel) {
		t.Fatalf("diagnostic modified existing state: %q, %v", got, err)
	}
	// Runtime prerequisite failure is exit 1 (not a usage error); help/version
	// must still operate even when Python is unavailable.
	t.Setenv("PATH", t.TempDir())
	invoke(1, "doctor")
	invoke(0, "version")
	invoke(0, "--help")
	if got, err := os.ReadFile(db); err != nil || !bytes.Equal(got, sentinel) {
		t.Fatalf("failed diagnostic modified existing state: %q, %v", got, err)
	}
}

func TestGoldenPath(t *testing.T) {
	if _, err := runner.Python(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FORGE_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "sample")
	ctx := context.Background()
	invoke := func(args ...string) ([]byte, error) {
		var b bytes.Buffer
		err := cli(ctx, args, &b)
		return b.Bytes(), err
	}
	ok := func(args ...string) []byte {
		t.Helper()
		b, err := invoke(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return b
	}
	bad := func(args ...string) []byte {
		t.Helper()
		b, err := invoke(args...)
		if err == nil {
			t.Fatalf("expected failure: %v", args)
		}
		return b
	}
	ok("doctor")
	init := []string{"project", "init", "--dir", root, "--name", "sample-api", "--owner", "sample-team"}
	ok(init...)
	bad(init...)
	register := []string{"service", "register", "--manifest", filepath.Join(root, "forge.json")}
	ok(register...)
	bad(register...)
	ok("service", "show", "--name", "sample-api")
	if b := ok("status"); !bytes.Contains(b, []byte("unknown")) {
		t.Fatal(string(b))
	}
	var r evidence.Record
	if err := json.Unmarshal(ok("verify", "--service", "sample-api"), &r); err != nil {
		t.Fatal(err)
	}
	if r.Outcome != "passed" || r.Metrics == nil || r.Metrics.Requests != 20 || len(r.Fingerprint) != 64 {
		t.Fatalf("%+v", r)
	}
	exported := ok("evidence", "export", "--id", r.ID, "--sanitized")
	if bytes.Contains(exported, []byte("sample-api")) || !bytes.Contains(exported, []byte("sha256")) {
		t.Fatal(string(exported))
	}
	bad("evidence", "export", "--id", r.ID)
	if err := os.WriteFile(filepath.Join(root, "app.py"), []byte("raise SystemExit('must not execute')"), 0600); err != nil {
		t.Fatal(err)
	}
	if b := bad("verify", "--service", "sample-api"); !bytes.Contains(b, []byte("skipped")) {
		t.Fatal(string(b))
	}
	if b := ok("status"); !bytes.Contains(b, []byte("skipped")) {
		t.Fatal(string(b))
	}
	if b := ok("evidence", "list"); !bytes.Contains(b, []byte(r.ID)) {
		t.Fatal(string(b))
	}
	bad("service", "show", "--name", "../escape")
}

// A stored record is not trusted: export redacts text Forge did not write and
// refuses a record that contradicts itself.
func TestExportDoesNotTrustStoredRecords(t *testing.T) {
	t.Setenv("FORGE_HOME", t.TempDir())
	root := filepath.Join(t.TempDir(), "sample")
	ctx := context.Background()
	for _, args := range [][]string{
		{"project", "init", "--dir", root, "--name", "sample-api", "--owner", "sample-team"},
		{"service", "register", "--manifest", filepath.Join(root, "forge.json")},
	} {
		if err := cli(ctx, args, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	// Edits the saved payload behind storage's back, in this test's own database.
	tamper := func(record evidence.Record) {
		t.Helper()
		input, err := json.Marshal(map[string]any{"db": s.Path, "id": record.ID, "payload": record})
		if err != nil {
			t.Fatal(err)
		}
		const script = `import json, sqlite3, sys
q = json.load(sys.stdin)
db = sqlite3.connect(q["db"])
with db:
    assert db.execute("UPDATE runs SET payload=? WHERE id=?", (json.dumps(q["payload"]), q["id"])).rowcount == 1
db.close()`
		if _, err := runner.Run(ctx, script, input, 15*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	export := func(id string, change func(*evidence.Record)) (string, error) {
		t.Helper()
		record, err := evidence.Start(id, "sample-api", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var ignored evidence.Record
		if err := s.Call(ctx, "start", record, &ignored); err != nil {
			t.Fatal(err)
		}
		if change != nil {
			record, err = record.Finish(execution.Result{State: "failed", Outcome: "error", Reason: "timeout"}, strings.Repeat("a", 64), time.Now().Add(time.Second))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Call(ctx, "finish", record, &ignored); err != nil {
				t.Fatal(err)
			}
			change(&record)
			tamper(record)
		}
		var out bytes.Buffer
		err = cli(ctx, []string{"evidence", "export", "--id", id, "--sanitized"}, &out)
		return out.String(), err
	}
	got, err := export(strings.Repeat("1", 32), func(r *evidence.Record) { r.Reason, r.Scope = "/home/someone/private", "private scope" })
	if err != nil || strings.Contains(got, "private") || strings.Contains(got, "sample-api") {
		t.Errorf("free text was exported: %v\n%s", err, got)
	}
	if got, err := export(strings.Repeat("2", 32), func(r *evidence.Record) { r.Outcome = "passed" }); err == nil || got != "" {
		t.Errorf("contradictory record was exported:\n%s", got)
	}
	if got, err := export(strings.Repeat("3", 32), nil); err == nil || got != "" {
		t.Errorf("unfinished record was exported:\n%s", got)
	}
}
