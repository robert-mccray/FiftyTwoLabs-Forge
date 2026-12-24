package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveDeterministic(t *testing.T) {
	a := map[string][]byte{"forge": []byte("binary"), "LICENSE": []byte("license"), "docs/licenses/file.txt": []byte("notice")}
	b := map[string][]byte{"docs/licenses/file.txt": []byte("notice"), "LICENSE": []byte("license"), "forge": []byte("binary")}
	one, err := archive(a, "forge")
	if err != nil {
		t.Fatal(err)
	}
	two, err := archive(b, "forge")
	if err != nil || !bytes.Equal(one, two) {
		t.Fatal("archive not deterministic", err)
	}
	z, err := zip.NewReader(bytes.NewReader(one), int64(len(one)))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 3 {
		t.Fatal("wrong entries")
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil || !bytes.Equal(data, a[f.Name]) {
			t.Fatal(f.Name, err)
		}
		if f.Name == "forge" && f.Mode().Perm() != 0755 {
			t.Fatal("binary not executable")
		}
	}
}
func TestNoOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "file")
	if err := writeNew(p, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := writeNew(p, []byte("second")); err == nil {
		t.Fatal("overwrote")
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "first" {
		t.Fatal("changed", err)
	}
}

// A release must hold only committed files, even from a shallow, detached
// checkout like the one in CI.
func TestCheckoutHasOnlyCommittedFiles(t *testing.T) {
	origin, shallow, clean := t.TempDir(), filepath.Join(t.TempDir(), "shallow"), filepath.Join(t.TempDir(), "clean")
	write := func(dir, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := git(args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func() {
		run("-C", origin, "add", ".")
		run("-C", origin, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "test")
	}
	run("init", "--quiet", origin)
	write(origin, ".gitignore", "*.pyc\n")
	commit()
	write(origin, "app.py", "committed\n")
	commit()
	run("clone", "--quiet", "--depth=1", "file:///"+strings.TrimPrefix(filepath.ToSlash(origin), "/"), shallow)
	revision := run("-C", shallow, "rev-parse", "HEAD")
	run("-C", shallow, "checkout", "--quiet", "--detach")
	write(shallow, "app.pyc", "ignored")
	if status := run("-C", shallow, "status", "--porcelain"); status != "" {
		t.Fatalf("the ignored file is reported, so this test proves nothing: %s", status)
	}

	if err := checkout(shallow, clean, revision); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(clean, "app.py")); err != nil || string(raw) != "committed\n" {
		t.Errorf("committed file: %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(clean, "app.pyc")); !os.IsNotExist(err) {
		t.Errorf("ignored file was copied: %v", err)
	}
	if got := run("-C", clean, "rev-parse", "HEAD"); got != revision {
		t.Errorf("built %s, want %s", got, revision)
	}
}

func TestBuildEnv(t *testing.T) {
	e := buildEnv([]string{"goos=bad", "GOFLAGS=-tags=bad", "CGO_ENABLED=1", "GOENV=custom", "GOFIPS140=bad", "GOWORK=bad", "GOPROXY=proxy", "GOSUMDB=sums", "PATH=x"}, target{"linux", "arm64"})
	s := strings.Join(e, "\n")
	for _, want := range []string{"GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOENV=off", "GOWORK=off", "GOPROXY=proxy", "GOSUMDB=sums", "PATH=x"} {
		if !strings.Contains(s, want) {
			t.Fatal(want)
		}
	}
	if strings.Contains(s, "bad") || strings.Contains(s, "custom") {
		t.Fatal("unexpected overrides")
	}
}
