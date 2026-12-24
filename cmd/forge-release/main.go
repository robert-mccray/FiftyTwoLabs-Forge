// Command forge-release builds unsigned release candidates; it never publishes.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const toolchain = "go1.27.5"

type target struct{ os, arch string }

var targets = []target{{"linux", "amd64"}, {"linux", "arm64"}, {"windows", "amd64"}, {"windows", "arm64"}}
var notices = []string{"LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md", "docs/licenses/go-BSD-3-Clause.txt", "docs/licenses/go-PATENTS.txt", "docs/licenses/go-stdlib-notices.txt", "docs/licenses/go-cmp-BSD-3-Clause.txt", "docs/licenses/jsonschema-go-MIT.txt"}

func main() {
	out := flag.String("out", "", "new output directory (must not exist)")
	flag.Parse()
	if *out == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/forge-release --out NEW_DIRECTORY")
		os.Exit(2)
	}
	if err := build(*out); err != nil {
		fmt.Fprintln(os.Stderr, "release build:", err)
		os.Exit(1)
	}
}

func git(args ...string) ([]byte, error) {
	b, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return b, nil
}

func build(dest string) error {
	if runtime.Version() != toolchain {
		return fmt.Errorf("require %s, got %s", toolchain, runtime.Version())
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	here, err := os.Stat(".")
	if err != nil {
		return err
	}
	repo, err := os.Stat(strings.TrimSpace(string(root)))
	if err != nil || !os.SameFile(here, repo) {
		return errors.New("run from repository root")
	}
	status, err := git("status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return err
	}
	if len(status) != 0 {
		return errors.New("release builds require a clean committed checkout")
	}
	rev, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	revision := strings.TrimSpace(string(rev))
	// The commit time, not the clock, so that a rebuild gives the same bytes.
	stamp, err := git("show", "--no-patch", "--format=%ct", revision)
	if err != nil {
		return err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(stamp)), 10, 64)
	if err != nil {
		return fmt.Errorf("commit time: %w", err)
	}
	entries := map[string][]byte{}
	for _, name := range notices {
		// Use the exact committed bytes, independent of checkout line endings.
		committed, err := git("show", "HEAD:"+name)
		if err != nil {
			return fmt.Errorf("required notice %s: %w", name, err)
		}
		info, err := os.Lstat(filepath.FromSlash(name))
		if err != nil || !info.Mode().IsRegular() || len(committed) == 0 {
			return fmt.Errorf("required notice absent or invalid: %s", name)
		}
		entries[name] = committed
	}
	dest, err = filepath.Abs(dest)
	if err != nil {
		return err
	}
	// Never overwrite another build, even if it is incomplete.
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "forge-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	source := filepath.Join(tmp, "source")
	if err := checkout(".", source, revision); err != nil {
		return err
	}
	sums := map[string][32]byte{}
	for _, t := range targets {
		bin := "forge"
		if t.os == "windows" {
			bin += ".exe"
		}
		binary := filepath.Join(tmp, bin)
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=true", "-mod=readonly", "-o", binary, "./cmd/forge")
		cmd.Dir = source
		cmd.Env = buildEnv(os.Environ(), t)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s/%s: %w", t.os, t.arch, err)
		}
		if err := checkBinary(binary, t, revision); err != nil {
			return err
		}
		data, err := os.ReadFile(binary)
		if err != nil {
			return err
		}
		files := map[string][]byte{}
		for k, v := range entries {
			files[k] = v
		}
		files[bin] = data
		files["RELEASE-INFO.txt"] = []byte(fmt.Sprintf("Forge development release candidate\nRevision: %s\nToolchain: %s\nTarget: %s/%s\nPython 3.10+ with SQLite is required. kubectl is optional for plan-only deployment.\nNo cluster apply, signing, or stable release is implied.\n", revision, toolchain, t.os, t.arch))
		if files[sbomName], err = sbom(t, revision, time.Unix(seconds, 0), bin, data); err != nil {
			return err
		}
		name := fmt.Sprintf("forge-%s-%s.zip", t.os, t.arch)
		raw, err := archive(files, bin)
		if err != nil {
			return err
		}
		if err := writeNew(filepath.Join(dest, name), raw); err != nil {
			return err
		}
		sums[name] = sha256.Sum256(raw)
		fmt.Println("built", name)
	}
	status, err = git("status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return err
	}
	if len(status) != 0 {
		return errors.New("checkout changed during build; no checksum manifest written")
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(string(head)) != revision {
		return errors.New("revision changed during build")
	}
	var names []string
	for name := range sums {
		names = append(names, name)
	}
	sort.Strings(names)
	var manifest strings.Builder
	for _, name := range names {
		fmt.Fprintf(&manifest, "%x  %s\n", sums[name], name)
	}
	return writeNew(filepath.Join(dest, "SHA256SUMS"), []byte(manifest.String()))
}

// checkout copies one commit into a new directory. Building there means that only
// committed files can reach a binary. Git status does not report ignored files,
// so a clean working directory is not enough.
func checkout(repo, dir, revision string) error {
	// No templates means no hooks, and line endings do not depend on the system.
	if _, err := git("clone", "--quiet", "--no-checkout", "--template=", "--config", "core.autocrlf=false", "--config", "core.eol=lf", "--", repo, dir); err != nil {
		return err
	}
	_, err := git("-C", dir, "checkout", "--quiet", "--detach", revision)
	return err
}

// inherited are the Go settings a build may take from its caller. They say where
// Go finds and checks modules, not what it builds.
var inherited = map[string]bool{
	"GOROOT": true, "GOPATH": true, "GOCACHE": true, "GOMODCACHE": true, "GOTMPDIR": true,
	"GOPROXY": true, "GOSUMDB": true, "GONOSUMDB": true, "GOPRIVATE": true, "GONOPROXY": true,
}

func buildEnv(in []string, t target) []string {
	overrides := map[string]string{"GOOS": t.os, "GOARCH": t.arch, "CGO_ENABLED": "0", "GOFLAGS": "", "GOTOOLCHAIN": "local", "GOEXPERIMENT": "", "GOWORK": "off", "GOAMD64": "v1", "GOARM64": "v8.0", "GOENV": "off"}
	out := []string{}
	for _, pair := range in {
		key, _, _ := strings.Cut(pair, "=")
		key = strings.ToUpper(key)
		if _, ok := overrides[key]; ok || (strings.HasPrefix(key, "GO") && !inherited[key]) {
			continue
		}
		out = append(out, pair)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func checkBinary(path string, t target, rev string) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return err
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	if info.GoVersion != toolchain || info.Path != "github.com/robert-mccray/FiftyTwoLabs-Forge/cmd/forge" || len(info.Deps) != 0 || settings["GOOS"] != t.os || settings["GOARCH"] != t.arch || settings["CGO_ENABLED"] != "0" || settings["-trimpath"] != "true" || settings["vcs.revision"] != rev || settings["vcs.modified"] != "false" {
		return fmt.Errorf("unexpected build metadata for %s/%s", t.os, t.arch)
	}
	return nil
}

func archive(files map[string][]byte, binary string) ([]byte, error) {
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range names {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		mode := os.FileMode(0644)
		if name == binary {
			mode = 0755
		}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}
