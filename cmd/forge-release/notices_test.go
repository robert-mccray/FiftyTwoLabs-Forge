package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

var (
	otherNotice = regexp.MustCompile(`(?i)copyright.*[0-9]{4}|\bpublic domain\b|unicode edition|unicode\.org|unicode-org`)
	goNotice    = regexp.MustCompile(`^(Portions )?Copyright (\(c\) )?[0-9]{4}(-[0-9]{4})? The Go Authors\. All rights reserved\.$`)
	marker      = regexp.MustCompile(`^\s*(//|/\*)?\s*`)
)

// Every standard library file that is compiled into a release and carries someone
// else's notice, or names Unicode as its source, must be listed with that line. This fails when a new import or
// a new Go version brings in another one.
func TestStandardLibraryNotices(t *testing.T) {
	if runtime.Version() != toolchain {
		t.Skipf("the notices are for %s, this is %s", toolchain, runtime.Version())
	}
	raw, err := os.ReadFile("../../docs/licenses/go-stdlib-notices.txt")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		listed[strings.TrimSpace(line)] = true
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(strings.TrimSpace(string(root)), "src")
	const format = `{{if .Standard}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}`
	files := map[string]bool{}
	for _, target := range targets {
		cmd := exec.Command("go", "list", "-deps", "-f", format, "../forge")
		cmd.Env = buildEnv(os.Environ(), target)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range strings.Split(string(out), "\n") {
			if name = strings.TrimSpace(name); name != "" {
				files[name] = true
			}
		}
	}
	found := 0
	for name := range files {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		relative, err := filepath.Rel(src, name)
		if err != nil {
			t.Fatal(err)
		}
		relative = "src/" + filepath.ToSlash(relative)
		for _, line := range strings.Split(string(text), "\n") {
			line = strings.TrimSpace(marker.ReplaceAllString(line, ""))
			if !otherNotice.MatchString(line) || goNotice.MatchString(line) {
				continue
			}
			found++
			if !listed[relative] || !listed[line] {
				t.Errorf("%s: notice is not in docs/licenses/go-stdlib-notices.txt: %s", relative, line)
			}
		}
	}
	if found == 0 {
		t.Error("found no notices, so this test proves nothing")
	}
}
