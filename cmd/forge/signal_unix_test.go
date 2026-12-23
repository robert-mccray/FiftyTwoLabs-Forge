//go:build unix

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/evidence"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

// Stopping Forge must stop the adapter and record a cancelled run.
func TestSignalsCancelVerification(t *testing.T) {
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "forge")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build executable: %v: %s", err, out)
	}
	// This interpreter runs storage normally but hangs in the adapter, so the
	// signal always arrives while the adapter is running.
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\ncase \"$4\" in\n*forge.adapter-response*) echo $$ > '" + dir + "/pid.tmp'; mv '" + dir + "/pid.tmp' '" + dir + "/pid'; exec sleep 60;;\nesac\nexec '" + python + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "python3"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FORGE_HOME", filepath.Join(dir, "state"))
	project := filepath.Join(dir, "sample")
	for _, args := range [][]string{
		{"project", "init", "--dir", project, "--name", "sample-api", "--owner", "sample-team"},
		{"service", "register", "--manifest", filepath.Join(project, "forge.json")},
	} {
		if out, err := exec.Command(exe, args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
	}
	for _, signal := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(signal.String(), func(t *testing.T) {
			pidFile := filepath.Join(dir, "pid")
			_ = os.Remove(pidFile)
			var stdout, stderr bytes.Buffer
			cmd := exec.Command(exe, "verify", "--service", "sample-api")
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(pidFile); err == nil {
					break
				}
				if time.Now().After(deadline) {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
					t.Fatalf("adapter never started: %s", stderr.String())
				}
			}
			if err := cmd.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			if code := cmd.ProcessState.ExitCode(); code != exitFailure || !strings.Contains(stderr.String(), "cancelled") {
				t.Errorf("exit %d, stderr %q", code, stderr.String())
			}
			var r evidence.Record
			if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
				t.Fatalf("%v: %s", err, stdout.String())
			}
			out, err := exec.Command(exe, "evidence", "show", "--id", r.ID).Output()
			if err != nil {
				t.Fatal(err)
			}
			stored, err := evidence.Decode(out)
			if err != nil || stored.State != "cancelled" || stored.Outcome != "error" {
				t.Errorf("stored record is %s/%s: %v", stored.State, stored.Outcome, err)
			}
			if left, err := filepath.Glob(filepath.Join(dir, "state", "runs", "*")); err != nil || len(left) != 0 {
				t.Errorf("leases left after a cancel: %v %v", left, err)
			}
			raw, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatal(err)
			}
			if err := exec.Command("sh", "-c", "kill -0 "+strings.TrimSpace(string(raw))).Run(); err == nil {
				t.Error("adapter outlived the run")
			}
		})
	}
}
