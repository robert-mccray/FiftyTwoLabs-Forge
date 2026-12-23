// Command fakepython stands in for Python in the recovery tests. It runs the
// real interpreter, but can stop at a chosen step so that a test can kill Forge
// there.
//
// Forge passes adapters a reduced environment, so the settings are files next
// to this program: real holds the interpreter's path, and hang the step to stop
// at. It then creates hung, and waits until release exists.
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	self, err := os.Executable()
	if err != nil {
		os.Exit(90)
	}
	dir := filepath.Dir(self)
	real, err := os.ReadFile(filepath.Join(dir, "real"))
	if err != nil {
		os.Exit(91)
	}
	at, _ := os.ReadFile(filepath.Join(dir, "hang")) // missing means never
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		os.Exit(92)
	}
	step := "adapter"
	if !strings.Contains(strings.Join(os.Args, " "), "forge.adapter-response") {
		var request struct {
			Op string `json:"op"`
		}
		_ = json.Unmarshal(input, &request)
		step = request.Op
	}
	hang := func(when string) {
		if string(at) != when+" "+step {
			return
		}
		_ = os.WriteFile(filepath.Join(dir, "hung"), nil, 0600)
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
				break
			}
		}
		os.Exit(93)
	}
	hang("before")
	cmd := exec.Command(string(real), os.Args[1:]...)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	hang("after")
	_, _ = os.Stdout.Write(out)
	if err != nil {
		os.Exit(1)
	}
}
