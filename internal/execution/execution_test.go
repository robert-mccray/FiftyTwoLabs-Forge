package execution

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/policy"
)

const id = "0123456789abcdef0123456789abcdef"

// reply is Python that reads the request and starts a matching response in r.
// passed completes r as a pass and prints it.
const reply = `import json, sys
q = json.load(sys.stdin)
r = {"schemaVersion": "forge.adapter-response/v1", "runId": q["runId"], "adapter": q["adapter"]}
`
const passed = `r.update(outcome="passed", measurements={"n": {"value": 1, "unit": "count"}})
print(json.dumps(r))
`

func adapter(script string) policy.Adapter {
	return policy.Adapter{
		ID: "test@1", Operation: "verify", Script: script, Files: []string{"data.txt"},
		Measurements: map[string]policy.Measurement{"n": {Unit: "count", Max: 10}},
		Timeout:      20 * time.Second, MaxOutput: 4096,
	}
}

func input() Input {
	return Input{
		RunID: id, Adapter: "test@1", Source: Source{"template-sha256", strings.Repeat("a", 64)},
		Files: map[string][]byte{"data.txt": []byte("approved")},
	}
}

func check(t *testing.T, got Result, err error, state, outcome, reason string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if got.State != state || got.Outcome != outcome || got.Reason != reason {
		t.Errorf("got %s/%s %q, want %s/%s %q", got.State, got.Outcome, got.Reason, state, outcome, reason)
	}
}

func TestOutcomes(t *testing.T) {
	for _, tc := range []struct{ name, script, state, outcome, reason string }{
		{"passed", reply + passed, "succeeded", "passed", ""},
		{"failed", reply + `r.update(outcome="failed", reasonCode="assertion_failed"); print(json.dumps(r))`, "failed", "failed", "assertion_failed"},
		{"skipped", reply + `r.update(outcome="skipped", reasonCode="precondition_failed"); print(json.dumps(r))`, "failed", "skipped", "precondition_failed"},
		{"adapter error", reply + `r.update(outcome="error", reasonCode="adapter_error"); print(json.dumps(r))`, "failed", "error", "adapter_error"},
		{"crash", "raise SystemExit(3)", "failed", "error", "adapter_crashed"},
		{"crash after a pass", reply + passed + "sys.exit(1)", "failed", "error", "adapter_crashed"},
		{"no output", "pass", "failed", "error", "invalid_response"},
		{"raw output", "print('secret output')", "failed", "error", "invalid_response"},
		{"output before the response", "print('noise')\n" + reply + passed, "failed", "error", "invalid_response"},
		{"another run", reply + "r['runId'] = 'f' * 32\n" + passed, "failed", "error", "invalid_response"},
		{"output limit", "print('x' * 100000)", "failed", "error", "output_limit"},
		{"output limit, then hangs", "import sys, time\ntry:\n    print('x' * 100000, flush=True)\nexcept OSError:\n    pass\ntime.sleep(60)", "failed", "error", "output_limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := run(context.Background(), adapter(tc.script), input())
			check(t, got, err, tc.state, tc.outcome, tc.reason)
		})
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	hang := "import time; time.sleep(60)"
	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		a := adapter(hang)
		a.Timeout = 500 * time.Millisecond
		start := time.Now()
		got, err := run(context.Background(), a, input())
		check(t, got, err, "failed", "error", "timeout")
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Errorf("timeout took %v", elapsed)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(500*time.Millisecond, cancel)
		got, err := run(ctx, adapter(hang), input())
		check(t, got, err, "cancelled", "error", "cancelled")
	})
	t.Run("cancelled before start", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := run(ctx, adapter(hang), input())
		check(t, got, err, "cancelled", "error", "cancelled")
	})
}

// A helper the adapter starts must stop with it, however the run ends.
func TestHelpersAreStopped(t *testing.T) {
	helper := func(mark string) string {
		return `import subprocess
subprocess.Popen([sys.executable, "-c", "import sys, time; open(sys.argv[1] + '.started', 'w').close(); time.sleep(4); open(sys.argv[1], 'w').close()", r"` + mark + `"],
    stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
import os, time
while not os.path.exists(r"` + mark + `.started"): time.sleep(0.02)
`
	}
	for _, tc := range []struct {
		name, end, state, outcome, reason string
	}{
		{"timeout", "time.sleep(60)", "failed", "error", "timeout"},
		{"cancel", "time.sleep(60)", "cancelled", "error", "cancelled"},
		{"pass", passed, "succeeded", "passed", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mark := filepath.Join(t.TempDir(), "mark")
			a := adapter(reply + helper(mark) + tc.end)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.name == "cancel" {
				go func() {
					for ctx.Err() == nil {
						if _, err := os.Stat(mark + ".started"); err == nil {
							cancel()
						}
						time.Sleep(20 * time.Millisecond)
					}
				}()
			} else {
				a.Timeout = 3 * time.Second
			}
			got, err := run(ctx, a, input())
			check(t, got, err, tc.state, tc.outcome, tc.reason)
			if _, err := os.Stat(mark + ".started"); err != nil {
				t.Fatalf("helper never ran, so this proves nothing: %v", err)
			}
			time.Sleep(5 * time.Second)
			if _, err := os.Stat(mark); !os.IsNotExist(err) {
				t.Error("helper outlived the run")
			}
		})
	}
}

type unstoppable struct{ processTree }

func (u unstoppable) wait() (error, error) {
	exit, _ := u.processTree.wait()
	return exit, errors.New("synthetic failure")
}

// A valid response must not count when cleanup cannot be confirmed.
func TestUnconfirmedCleanupIsNotAPass(t *testing.T) {
	original := newProcessTree
	defer func() { newProcessTree = original }()
	newProcessTree = func() (processTree, error) {
		tree, err := original()
		return unstoppable{tree}, err
	}
	got, err := run(context.Background(), adapter(reply+passed), input())
	check(t, got, err, "failed", "error", "internal_error")
	if got.Measurements != nil {
		t.Error("measurements were kept")
	}
}

func TestWorkspaceAndEnvironment(t *testing.T) {
	t.Setenv("FORGE_TEST_SECRET", "x")
	where := filepath.Join(t.TempDir(), "where")
	got, err := run(context.Background(), adapter(reply+`import os
assert os.listdir(".") == ["data.txt"] and open("data.txt").read() == "approved"
assert not [k for k in os.environ if k.startswith("FORGE")]
open(r"`+where+`", "w").write(os.getcwd())
`+passed), input())
	check(t, got, err, "succeeded", "passed", "")
	dir, err := os.ReadFile(where)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(string(dir)); !os.IsNotExist(err) {
		t.Errorf("workspace was not removed: %v", err)
	}
}

func TestRefusedBeforeStart(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	a := adapter(`open(r"` + mark + `", "w").close()`)
	for name, change := range map[string]func(*Input){
		"run ID":        func(in *Input) { in.RunID = "x" },
		"source kind":   func(in *Input) { in.Source.Kind = "path" },
		"source value":  func(in *Input) { in.Source.Value = "main" },
		"option":        func(in *Input) { in.Configuration = map[string]any{"command": "rm"} },
		"extra file":    func(in *Input) { in.Files["../x"] = nil },
		"missing files": func(in *Input) { in.Files = nil },
	} {
		in := input()
		change(&in)
		if _, err := run(context.Background(), a, in); !errors.Is(err, policy.ErrDenied) {
			t.Errorf("%s was not denied: %v", name, err)
		}
	}
	if _, err := Run(context.Background(), input()); !errors.Is(err, policy.ErrDenied) {
		t.Errorf("unapproved adapter was not denied: %v", err)
	}
	if _, err := os.Stat(mark); !os.IsNotExist(err) {
		t.Error("a refused request ran")
	}
}

func TestMissingInterpreter(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	got, err := run(context.Background(), adapter(passed), input())
	check(t, got, err, "failed", "error", "internal_error")
}

func TestParseResponseIsStrict(t *testing.T) {
	head := `{"schemaVersion":"forge.adapter-response/v1","runId":"` + id + `","adapter":"test@1",`
	for name, body := range map[string]string{
		"duplicate key":        head + `"outcome":"passed","outcome":"passed","measurements":{"n":{"value":1,"unit":"count"}}}`,
		"wrong case":           head + `"Outcome":"passed","measurements":{"n":{"value":1,"unit":"count"}}}`,
		"trailing data":        head + `"outcome":"passed","measurements":{"n":{"value":1,"unit":"count"}}} {}`,
		"null measurements":    head + `"outcome":"error","reasonCode":"adapter_error","measurements":null}`,
		"empty reason":         head + `"outcome":"passed","reasonCode":"","measurements":{"n":{"value":1,"unit":"count"}}}`,
		"unknown field":        head + `"outcome":"passed","stdout":"x","measurements":{"n":{"value":1,"unit":"count"}}}`,
		"unknown measurement":  head + `"outcome":"passed","measurements":{"n":{"value":1,"unit":"count"},"m":{"value":1,"unit":"count"}}}`,
		"missing measurement":  head + `"outcome":"passed"}`,
		"unit of another kind": head + `"outcome":"passed","measurements":{"n":{"value":1,"unit":"ms"}}}`,
		"above the bound":      head + `"outcome":"passed","measurements":{"n":{"value":11,"unit":"count"}}}`,
		"not finite":           head + `"outcome":"passed","measurements":{"n":{"value":1e999,"unit":"count"}}}`,
		"timeout claimed":      head + `"outcome":"error","reasonCode":"timeout"}`,
	} {
		if got, err := ParseResponse(adapter(""), id, []byte(body)); err == nil {
			t.Errorf("%s accepted: %+v", name, got)
		}
	}
}
