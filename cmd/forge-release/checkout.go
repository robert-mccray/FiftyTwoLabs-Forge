package main

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// git runs Git without the caller's settings; see isolateGit.
func git(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Env = isolateGit(os.Environ())
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return b, nil
}

// isolateGit makes Git ignore user and system configuration, which can name
// hooks and filters, and every GIT_* variable of the caller. Git reads /dev/null
// as an empty file on Windows too.
func isolateGit(in []string) []string {
	out := []string{}
	for _, pair := range in {
		if !strings.HasPrefix(strings.ToUpper(pair), "GIT_") {
			out = append(out, pair)
		}
	}
	return append(out, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
}

// checkGitVersion refuses a Git that would ignore the settings in isolateGit
// without saying so. GIT_CONFIG_GLOBAL and GIT_CONFIG_SYSTEM came with 2.32.
func checkGitVersion(output string) error {
	match := gitVersion.FindStringSubmatch(output)
	if match == nil {
		return fmt.Errorf("cannot read the Git version from %q", strings.TrimSpace(output))
	}
	major, majorErr := strconv.Atoi(match[1])
	minor, minorErr := strconv.Atoi(match[2])
	if err := errors.Join(majorErr, minorErr); err != nil {
		return err
	}
	if major < 2 || (major == 2 && minor < 32) {
		return fmt.Errorf("Git 2.32 or later is required, got %d.%d", major, minor)
	}
	return nil
}

var gitVersion = regexp.MustCompile(`^git version ([0-9]+)\.([0-9]+)(?:[.\s]|$)`)

// requireGit must come before any other Git command, because even git status can
// run a program that the caller's configuration names. git version reads none.
func requireGit() error {
	installed, err := git("version")
	if err != nil {
		return err
	}
	return checkGitVersion(string(installed))
}

// checkout copies one commit into a new directory. Building there means that only
// committed files can reach a binary. Git status does not report ignored files,
// so a clean working directory is not enough.
func checkout(repo, dir, revision string) error {
	// Without --no-tags, Go would stamp a different version into the binary after
	// the commit or an earlier one is tagged.
	args := []string{"clone", "--quiet", "--no-checkout", "--no-tags", "--template="}
	// The clone keeps these. The attributes file has a default place in the home
	// directory, which Git reads even without user configuration.
	for _, setting := range []string{"core.autocrlf=false", "core.eol=lf", "core.hooksPath=/dev/null", "core.attributesFile=/dev/null"} {
		args = append(args, "--config", setting)
	}
	if _, err := git(append(args, "--", repo, dir)...); err != nil {
		return err
	}
	if _, err := git("-C", dir, "checkout", "--quiet", "--detach", revision); err != nil {
		return err
	}
	return verifySource(dir, revision)
}

// verifySource checks that dir holds exactly the files of the commit, byte for
// byte. It does not rely on the isolation above, or on Git's own view of what
// changed.
func verifySource(dir, revision string) error {
	tree, err := git("-C", dir, "ls-tree", "-r", "-z", "--full-tree", revision)
	if err != nil {
		return err
	}
	want := map[string]string{}
	for _, entry := range strings.Split(strings.TrimSuffix(string(tree), "\x00"), "\x00") {
		// Each entry is "mode type hash<TAB>name".
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") {
			return fmt.Errorf("the commit holds something other than a regular file: %q", entry)
		}
		want[name] = fields[2]
	}
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		name = filepath.ToSlash(name)
		hash, ok := want[name]
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("source file is not in the commit: %s", name)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// This is how Git names file contents.
		if fmt.Sprintf("%x", sha1.Sum(append([]byte(fmt.Sprintf("blob %d\x00", len(data))), data...))) != hash {
			return fmt.Errorf("source file differs from the commit: %s", name)
		}
		delete(want, name)
		return nil
	})
	if err != nil {
		return err
	}
	if len(want) != 0 {
		return errors.New("source files are missing from the checkout")
	}
	return nil
}
