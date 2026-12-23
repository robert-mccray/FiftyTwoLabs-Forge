package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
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
	var r Run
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
