package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/evidence"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/lease"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/storage"
)

// rig is a real Forge executable with its own state, a registered project and
// an interpreter that can stop at a chosen step.
type rig struct {
	t                       *testing.T
	exe, bin, home, project string
	env                     []string
}

func build(t *testing.T) (exe, fake string) {
	t.Helper()
	dir, suffix := t.TempDir(), ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	exe, fake = filepath.Join(dir, "forge"+suffix), filepath.Join(dir, "fakepython"+suffix)
	for target, source := range map[string]string{exe: ".", fake: "./testdata/fakepython"} {
		if out, err := exec.Command("go", "build", "-o", target, source).CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v: %s", source, err, out)
		}
	}
	return exe, fake
}

func newRig(t *testing.T, exe, fake string) *rig {
	t.Helper()
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	r := &rig{t: t, exe: exe, bin: filepath.Join(dir, "bin"), home: filepath.Join(dir, "state"), project: filepath.Join(dir, "sample")}
	if err := os.Mkdir(r.bin, 0700); err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(fake)
	if err != nil {
		t.Fatal(err)
	}
	first := "python3"
	if runtime.GOOS == "windows" {
		first = "python.exe"
	}
	if err := os.WriteFile(filepath.Join(r.bin, first), program, 0700); err != nil {
		t.Fatal(err)
	}
	r.set("real", python)
	r.env = append(os.Environ(), "FORGE_HOME="+r.home, "PATH="+r.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r.run(0, "project", "init", "--dir", r.project, "--name", "sample-api", "--owner", "sample-team")
	r.run(0, "service", "register", "--manifest", filepath.Join(r.project, "forge.json"))
	return r
}

func (r *rig) set(name, value string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.bin, name), []byte(value), 0600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) command(args ...string) *exec.Cmd {
	cmd := exec.Command(r.exe, args...)
	cmd.Env = r.env
	return cmd
}

func (r *rig) run(want int, args ...string) (stdout, stderr string) {
	r.t.Helper()
	var out, errs bytes.Buffer
	cmd := r.command(args...)
	cmd.Stdout, cmd.Stderr = &out, &errs
	_ = cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != want {
		r.t.Fatalf("%v: exit %d, want %d: %s", args, code, want, errs.String())
	}
	return out.String(), errs.String()
}

func (r *rig) leases() []string {
	r.t.Helper()
	found, err := filepath.Glob(filepath.Join(r.home, "runs", "*.lock"))
	if err != nil {
		r.t.Fatal(err)
	}
	return found
}

// verifyUntil starts verify and returns once it has stopped at the step.
func (r *rig) verifyUntil(step string) (cmd *exec.Cmd, id string) {
	r.t.Helper()
	r.set("hang", step)
	cmd = r.command("verify", "--service", "sample-api")
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() {
		r.set("release", "") // lets a leftover interpreter exit
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		time.Sleep(200 * time.Millisecond)
	})
	hung := filepath.Join(r.bin, "hung")
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(hung); err == nil {
			break
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("verify never reached %q", step)
		}
	}
	if err := os.Remove(filepath.Join(r.bin, "hang")); err != nil {
		r.t.Fatal(err)
	}
	found := r.leases()
	if len(found) != 1 {
		r.t.Fatalf("leases while running: %v", found)
	}
	return cmd, strings.TrimSuffix(filepath.Base(found[0]), ".lock")
}

func kill(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

func (r *rig) stored(id string) evidence.Record {
	r.t.Helper()
	out, _ := r.run(0, "evidence", "show", "--id", id)
	record, err := evidence.Decode([]byte(out))
	if err != nil {
		r.t.Fatalf("%v: %s", err, out)
	}
	return record
}

// Kills Forge for real at each step and recovers what it left.
func TestRecoverAfterHardKill(t *testing.T) {
	exe, fake := build(t)
	for _, tc := range []struct {
		name, step string
		changed    bool   // the project no longer matches its registration
		outcome    string // after recovery; empty if recovery is refused
		refusal    string
	}{
		{"before the run is stored", "before start", false, "", "not found"},
		{"after the run is stored", "after start", false, "error", ""},
		{"during the adapter", "before adapter", false, "error", ""},
		{"before the result is stored", "before finish", false, "error", ""},
		{"after the result is stored", "after finish", false, "", "already finished"},
		{"project changed", "after start", true, "skipped", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, exe, fake)
			if tc.changed {
				if err := os.WriteFile(filepath.Join(r.project, "app.py"), []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cmd, id := r.verifyUntil(tc.step)
			if tc.outcome != "" {
				if _, stderr := r.run(1, "evidence", "recover", "--id", id); !strings.Contains(stderr, "still active") {
					t.Errorf("active run: %s", stderr)
				}
			}
			// The interpreter keeps running on Unix, so this also shows that it
			// does not hold the lease.
			kill(t, cmd)

			if tc.outcome == "" {
				if _, stderr := r.run(1, "evidence", "recover", "--id", id); !strings.Contains(stderr, tc.refusal) {
					t.Errorf("got %q, want %q", stderr, tc.refusal)
				}
				if finished := tc.step == "after finish"; finished {
					if got := r.stored(id); got.Outcome != "passed" || len(r.leases()) != 0 {
						t.Errorf("finished run became %s, leases %v", got.Outcome, r.leases())
					}
				} else if len(r.leases()) != 1 {
					t.Error("lease of a run that may still be stored was deleted")
				}
				return
			}

			if got := r.stored(id); got.State != "running" {
				t.Fatalf("before recovery the run is %s", got.State)
			}
			// Two recoveries at once: exactly one closes the run.
			var wg sync.WaitGroup
			codes := make([]int, 2)
			for i := range codes {
				wg.Go(func() {
					c := r.command("evidence", "recover", "--id", id)
					_ = c.Run()
					codes[i] = c.ProcessState.ExitCode()
				})
			}
			wg.Wait()
			if codes[0]+codes[1] != 1 {
				t.Errorf("concurrent recoveries exited %v, want one success", codes)
			}
			got := r.stored(id)
			if got.State != "failed" || got.Outcome != tc.outcome || got.Metrics != nil || (got.Fingerprint == "") != tc.changed {
				t.Errorf("recovered run is %+v", got)
			}
			if _, stderr := r.run(1, "evidence", "recover", "--id", id); !strings.Contains(stderr, "already finished") {
				t.Errorf("second recovery: %s", stderr)
			}
			if after := r.stored(id); after != got {
				t.Errorf("finished run changed from %+v to %+v", got, after)
			}
			if out, _ := r.run(0, "evidence", "export", "--id", id, "--sanitized"); !strings.Contains(out, got.Reason) || strings.Contains(out, "sample-api") {
				t.Errorf("export: %s", out)
			}
			if left := r.leases(); len(left) != 0 {
				t.Errorf("leases left: %v", left)
			}
			if !tc.changed {
				r.run(0, "verify", "--service", "sample-api")
				if left := r.leases(); len(left) != 0 {
					t.Errorf("leases left after a pass: %v", left)
				}
			}
		})
	}
}

// Recovery must refuse a run whenever the lease does not prove enough.
func TestRecoverRefusals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FORGE_HOME", home)
	ctx := context.Background()
	project := filepath.Join(t.TempDir(), "sample")
	for _, args := range [][]string{
		{"project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team"},
		{"service", "register", "--manifest", filepath.Join(project, "forge.json")},
	} {
		if err := cli(ctx, args, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := storage.Open()
	if err != nil {
		t.Fatal(err)
	}
	approved := templateFingerprint()
	for i, tc := range []struct {
		name, want string
		offset     time.Duration // when the run started, from now
		facts      func(evidence.Record) *lease.Facts
	}{
		{"run from before leases", "nothing shows that its owner is gone", 0, func(evidence.Record) *lease.Facts { return nil }},
		{"another service", "different run", 0, func(r evidence.Record) *lease.Facts {
			f := lease.NewFacts(r.ID, "other-api", r.Started, approved)
			return &f
		}},
		{"another start", "different run", 0, func(r evidence.Record) *lease.Facts {
			f := lease.NewFacts(r.ID, r.Service, "2026-01-01T00:00:00.000000000Z", approved)
			return &f
		}},
		{"unapproved digest", "not the approved template", 0, func(r evidence.Record) *lease.Facts {
			f := lease.NewFacts(r.ID, r.Service, r.Started, strings.Repeat("a", 64))
			return &f
		}},
		{"clock moved back", "check the system clock", time.Hour, func(r evidence.Record) *lease.Facts {
			f := lease.NewFacts(r.ID, r.Service, r.Started, approved)
			return &f
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record, err := evidence.Start(strings.Repeat(string(rune('a'+i)), 32), "sample-api", time.Now().Add(tc.offset))
			if err != nil {
				t.Fatal(err)
			}
			facts := tc.facts(record)
			if facts != nil {
				l, err := lease.Create(home, *facts)
				if err != nil {
					t.Fatal(err)
				}
				if err := l.Close(); err != nil {
					t.Fatal(err)
				}
			}
			var ignored, after evidence.Record
			if err := s.Call(ctx, "start", record, &ignored); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = cli(ctx, []string{"evidence", "recover", "--id", record.ID}, &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Errorf("got %v %s, want %q", err, out.String(), tc.want)
			}
			if err := s.Call(ctx, "run", map[string]string{"id": record.ID}, &after); err != nil || after.State != "running" {
				t.Errorf("run became %s: %v", after.State, err)
			}
			_, statErr := os.Stat(filepath.Join(home, "runs", record.ID+".lock"))
			if (statErr == nil) != (facts != nil) {
				t.Errorf("lease was created or deleted: %v", statErr)
			}
		})
	}
	if code := runCLI(ctx, []string{"evidence", "recover", "--id", "../../forge.sqlite3"}, &bytes.Buffer{}, &bytes.Buffer{}); code != exitUsage {
		t.Errorf("path as run ID: exit %d", code)
	}
}
