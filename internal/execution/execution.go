// Package execution runs approved adapters as bounded child processes.
//
// It limits time, output, environment and lifetime. It is not a sandbox: an
// adapter runs with the operator's own permissions, so only compiled-in,
// reviewed code may be approved in package policy.
package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/policy"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

// Input is one verification request. Files must be compiled-in, approved
// content that Source describes; the executor does not check that itself.
type Input struct {
	RunID         string
	Adapter       string
	Source        Source
	Configuration map[string]any
	Files         map[string][]byte
}

// Result is a finished run. Reason is a contract reason code, empty on a pass.
type Result struct {
	State        string
	Outcome      string
	Reason       string
	Measurements map[string]Measurement
}

func failure(reason string) Result { return Result{State: "failed", Outcome: "error", Reason: reason} }

var (
	errOutputLimit = errors.New("adapter output limit exceeded")
	errNotStopped  = errors.New("could not confirm the adapter's processes were stopped")
)

// processTree is an adapter and the processes it starts.
type processTree interface {
	prepare(*exec.Cmd)     // called before the adapter starts
	add(*os.Process) error // contains the started adapter and lets it run
	kill() error           // stops everything; used as exec.Cmd.Cancel
	stop() error           // stops what is left after the adapter exits; an error means something may still run
	close()
}

// NewRequest builds the request for an approved adapter without running it.
func NewRequest(in Input) (Request, error) {
	a, err := policy.Lookup(in.Adapter)
	if err != nil {
		return Request{}, err
	}
	return newRequest(a, in)
}

// Run executes an approved adapter. An error means policy refused the request
// and nothing started; every started run gets a Result.
func Run(ctx context.Context, in Input) (Result, error) {
	a, err := policy.Lookup(in.Adapter)
	if err != nil {
		return Result{}, err
	}
	return run(ctx, a, in)
}

func run(parent context.Context, a policy.Adapter, in Input) (Result, error) {
	request, err := newRequest(a, in)
	if err != nil {
		return Result{}, err
	}
	input, err := json.Marshal(request)
	if err != nil {
		return failure("internal_error"), nil
	}
	timed, stop := context.WithTimeout(parent, a.Timeout)
	defer stop()
	ctx, cancel := context.WithCancelCause(timed)
	defer cancel(nil)

	out := &limited{max: a.MaxOutput, exceeded: func() { cancel(errOutputLimit) }}
	started, err := execute(ctx, a, in.Files, input, out)
	if errors.Is(err, errNotStopped) {
		return failure("internal_error"), nil // never report a pass while a helper may still run
	}
	// The first cause wins, so a kill is reported as what triggered it. A
	// response that arrived complete before the stop still counts.
	if cause := context.Cause(ctx); cause != nil && (err != nil || errors.Is(cause, errOutputLimit)) {
		switch {
		case errors.Is(cause, errOutputLimit):
			return failure("output_limit"), nil
		case errors.Is(cause, context.DeadlineExceeded):
			return failure("timeout"), nil
		default:
			return Result{State: "cancelled", Outcome: "error", Reason: "cancelled"}, nil
		}
	}
	if !started {
		return failure("internal_error"), nil
	}
	if err != nil {
		return failure("adapter_crashed"), nil
	}
	result, err := ParseResponse(a, in.RunID, out.buffer.Bytes())
	if err != nil {
		return failure("invalid_response"), nil
	}
	return result, nil
}

// execute reports whether the adapter was started, and how it ended.
func execute(ctx context.Context, a policy.Adapter, files map[string][]byte, input []byte, out *limited) (bool, error) {
	interpreter, err := runner.Python()
	if err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp("", "forge-run-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	// Names come from the policy, never from the caller.
	for _, name := range a.Files {
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0600); err != nil {
			return false, err
		}
	}
	tree, err := newProcessTree()
	if err != nil {
		return false, err
	}
	defer tree.close()

	cmd := exec.CommandContext(ctx, interpreter, "-I", "-B", "-c", a.Script)
	cmd.Dir = dir
	cmd.Env = environment()
	cmd.Stdout = out // stderr is discarded, never stored
	cmd.WaitDelay = time.Second
	tree.prepare(cmd)
	cmd.Cancel = func() error { return tree.kill() }
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	// The adapter is contained before it gets its request, and on Windows before
	// it runs at all.
	contained := tree.add(cmd.Process)
	if contained == nil {
		_, _ = stdin.Write(input) // a failed write shows up as a crash or an invalid response
	} else {
		_ = cmd.Process.Kill()
	}
	_ = stdin.Close()
	err = cmd.Wait()
	stopped := tree.stop() // helpers may outlive the adapter
	if contained != nil {
		return false, contained
	}
	if stopped != nil {
		return true, errNotStopped
	}
	return true, err
}

// environment passes only what the interpreter needs to start.
func environment() []string {
	result := []string{}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "SYSTEMROOT", "WINDIR", "PATH", "TEMP", "TMP", "TMPDIR":
			result = append(result, pair)
		}
	}
	return result
}

type limited struct {
	buffer   bytes.Buffer
	max      int
	exceeded func()
}

func (l *limited) Write(p []byte) (int, error) {
	if len(p) > l.max-l.buffer.Len() {
		l.exceeded()
		return 0, errOutputLimit
	}
	return l.buffer.Write(p)
}
