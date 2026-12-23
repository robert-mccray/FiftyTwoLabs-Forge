package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const maxOutput = 1 << 20

type bounded struct{ buffer bytes.Buffer }

func (b *bounded) Write(p []byte) (int, error) {
	if len(p) > maxOutput-b.buffer.Len() {
		return 0, errors.New("adapter output limit exceeded")
	}
	return b.buffer.Write(p)
}

func Python() (string, error) {
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "python3"}
	}
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err == nil && !(runtime.GOOS == "windows" && strings.Contains(strings.ToLower(path), `\microsoft\windowsapps\`)) {
			return path, nil
		}
	}
	return "", errors.New("Python 3 is required; no executable found")
}

// Run executes only bundled scripts with stdin JSON; no shell or project code.
func Run(parent context.Context, script string, input []byte, timeout time.Duration) ([]byte, error) {
	path, err := Python()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "forge-worker-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, path, "-I", "-B", "-c", script)
	cmd.Dir = dir
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "SYSTEMROOT", "WINDIR", "PATH", "TEMP", "TMP", "TMPDIR":
			cmd.Env = append(cmd.Env, pair)
		}
	}
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Stdin = bytes.NewReader(input)
	out := &bounded{}
	cmd.Stdout = out
	// Raw stderr is intentionally not printed or persisted.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("bundled adapter failed: %w", err)
	}
	return out.buffer.Bytes(), nil
}
