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

func TestBuildEnv(t *testing.T) {
	e := buildEnv([]string{"goos=bad", "GOFLAGS=-tags=bad", "CGO_ENABLED=1", "GOENV=custom", "GOFIPS140=bad", "GOWORK=bad", "GIT_DIR=bad", "git_config_count=bad", "GIT_CONFIG_GLOBAL=bad", "GOPROXY=proxy", "GOSUMDB=sums", "PATH=x"}, target{"linux", "arm64"})
	s := strings.Join(e, "\n")
	for _, want := range []string{"GOOS=linux", "GOARCH=arm64", "CGO_ENABLED=0", "GOENV=off", "GOWORK=off", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GOPROXY=proxy", "GOSUMDB=sums", "PATH=x"} {
		if !strings.Contains(s, want) {
			t.Fatal(want)
		}
	}
	if strings.Contains(s, "bad") || strings.Contains(s, "custom") {
		t.Fatal("unexpected overrides")
	}
}

func TestVersionMatchesForge(t *testing.T) {
	source, err := os.ReadFile("../forge/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if want := "const version = \"" + version + "\"\n"; !strings.Contains(strings.ReplaceAll(string(source), "\r\n", "\n"), want) {
		t.Errorf("cmd/forge/main.go does not contain %s", want)
	}
}
