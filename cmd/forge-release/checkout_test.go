package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// With these set, the test binary stands in for Git: it logs its arguments and
// reports a version.
const (
	standInLog     = "FORGE_TEST_GIT_LOG"
	standInVersion = "FORGE_TEST_GIT_VERSION"
)

func TestMain(m *testing.M) {
	if path := os.Getenv(standInLog); path != "" {
		os.Exit(standInGit(path))
	}
	os.Exit(m.Run())
}

func standInGit(path string) int {
	log, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return 3
	}
	defer log.Close()
	if _, err := log.WriteString(strings.Join(os.Args[1:], " ") + "\n"); err != nil {
		return 3
	}
	if len(os.Args) == 2 && os.Args[1] == "version" {
		os.Stdout.WriteString("git version " + os.Getenv(standInVersion) + "\n")
		return 0
	}
	return 1
}

// An old Git ignores the isolation, so no command that reads configuration may run.
func TestBuildChecksGitFirst(t *testing.T) {
	if runtime.Version() != toolchain {
		t.Skipf("build requires %s, this is %s", toolchain, runtime.Version())
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	writeFile(t, filepath.Join(bin, name), string(binary))
	t.Setenv("PATH", bin)
	for version, want := range map[string]struct{ calls, message string }{
		"2.31.8": {"version\n", "Git 2.32 or later is required, got 2.31"},
		// The control: a supported version goes on to the next command.
		"2.32.0": {"version\nrev-parse --show-toplevel\n", "git rev-parse"},
	} {
		t.Run(version, func(t *testing.T) {
			log, out := filepath.Join(t.TempDir(), "log"), filepath.Join(t.TempDir(), "out")
			t.Setenv(standInLog, log)
			t.Setenv(standInVersion, version)
			if err := build(out); err == nil || !strings.Contains(err.Error(), want.message) {
				t.Errorf("got %v, want %s", err, want.message)
			}
			if calls, err := os.ReadFile(log); err != nil || string(calls) != want.calls {
				t.Errorf("Git calls %q, %v, want %q", calls, err, want.calls)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("the output path was created: %v", err)
			}
		})
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, args ...string) string {
	t.Helper()
	out, err := git(args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func commitAll(t *testing.T, repo string) string {
	t.Helper()
	runGit(t, "-C", repo, "add", ".")
	runGit(t, "-C", repo, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "test")
	return runGit(t, "-C", repo, "rev-parse", "HEAD")
}

// A release must hold only committed files, even from a shallow, detached
// checkout like the one in CI.
func TestCheckoutHasOnlyCommittedFiles(t *testing.T) {
	origin, shallow, clean := t.TempDir(), filepath.Join(t.TempDir(), "shallow"), filepath.Join(t.TempDir(), "clean")
	runGit(t, "init", "--quiet", origin)
	writeFile(t, filepath.Join(origin, ".gitignore"), "*.pyc\n")
	commitAll(t, origin)
	writeFile(t, filepath.Join(origin, "app.py"), "committed\n")
	commitAll(t, origin)
	runGit(t, "clone", "--quiet", "--depth=1", "file:///"+strings.TrimPrefix(filepath.ToSlash(origin), "/"), shallow)
	revision := runGit(t, "-C", shallow, "rev-parse", "HEAD")
	runGit(t, "-C", shallow, "checkout", "--quiet", "--detach")
	writeFile(t, filepath.Join(shallow, "app.pyc"), "ignored")
	if status := runGit(t, "-C", shallow, "status", "--porcelain"); status != "" {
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
	if got := runGit(t, "-C", clean, "rev-parse", "HEAD"); got != revision {
		t.Errorf("built %s, want %s", got, revision)
	}
}

// Hooks, filters and attributes that the person building has set up for
// themselves must not change what is built.
func TestCheckoutIgnoresCallerGitSettings(t *testing.T) {
	origin, home := t.TempDir(), t.TempDir()
	runGit(t, "init", "--quiet", origin)
	writeFile(t, filepath.Join(origin, "app.py"), "committed\n")
	revision := commitAll(t, origin)

	hooks := filepath.ToSlash(filepath.Join(home, "hooks"))
	writeFile(t, filepath.Join(home, "hooks", "post-checkout"), "#!/bin/sh\necho hook > planted.py\n")
	writeFile(t, filepath.Join(home, "config", "git", "attributes"), "*.py filter=synthetic\n")
	settings := "[core]\n\thooksPath = " + hooks + "\n[filter \"synthetic\"]\n\tsmudge = echo filtered\n\tclean = cat\n\trequired = true\n"
	writeFile(t, filepath.Join(home, ".gitconfig"), settings)
	template := filepath.Join(home, "template")
	writeFile(t, filepath.Join(template, "hooks", "post-checkout"), "#!/bin/sh\necho template > planted.py\n")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))

	altered := func(dir string) (filtered, planted bool) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "app.py"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = os.Stat(filepath.Join(dir, "planted.py"))
		return string(raw) != "committed\n", err == nil
	}
	for name, env := range map[string][2]string{
		"home":      {"GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig")},
		"template":  {"GIT_TEMPLATE_DIR", template},
		"parameter": {"GIT_CONFIG_PARAMETERS", "'core.hooksPath=" + hooks + "'"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(env[0], env[1])
			plain := filepath.Join(t.TempDir(), "plain")
			if out, err := exec.Command("git", "clone", "--quiet", origin, plain).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			filtered, planted := altered(plain)
			if !planted || (name == "home" && !filtered) {
				t.Fatalf("plain Git was not affected (filtered %t, planted %t), so this test proves nothing", filtered, planted)
			}
			// Without the isolation, the comparison with the commit must refuse it.
			if err := verifySource(plain, revision); err == nil {
				t.Error("an altered checkout was accepted")
			}

			clean := filepath.Join(t.TempDir(), "clean")
			if err := checkout(origin, clean, revision); err != nil {
				t.Fatal(err)
			}
			if filtered, planted := altered(clean); filtered || planted {
				t.Errorf("filtered %t, planted %t", filtered, planted)
			}
		})
	}
}

func TestVerifySourceRefusals(t *testing.T) {
	origin := t.TempDir()
	runGit(t, "init", "--quiet", origin)
	writeFile(t, filepath.Join(origin, ".gitignore"), "*.pyc\n")
	writeFile(t, filepath.Join(origin, "pkg", "app.py"), "committed\n")
	revision := commitAll(t, origin)
	for name, test := range map[string]struct {
		change func(dir string) error
		want   string
	}{
		"changed": {func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "pkg", "app.py"), []byte("committed\r\n"), 0600)
		}, "source file differs from the commit: pkg/app.py"},
		"added and ignored": {func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "pkg", "app.pyc"), nil, 0600)
		}, "source file is not in the commit: pkg/app.pyc"},
		"missing": {func(dir string) error {
			return os.Remove(filepath.Join(dir, "pkg", "app.py"))
		}, "source files are missing from the checkout"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "source")
			if err := checkout(origin, dir, revision); err != nil {
				t.Fatal(err)
			}
			if err := test.change(dir); err != nil {
				t.Fatal(err)
			}
			if err := verifySource(dir, revision); err == nil || err.Error() != test.want {
				t.Errorf("got %v, want %s", err, test.want)
			}
		})
	}
}

func TestCheckGitVersion(t *testing.T) {
	for output, ok := range map[string]bool{
		"git version 2.32.0\n":                 true,
		"git version 2.54.0.windows.1\n":       true,
		"git version 2.39.5 (Apple Git-154)\n": true,
		"git version 3.0.0\n":                  true,
		"git version 2.31.8\n":                 false,
		"git version 1.99.0\n":                 false,
		"git version 2.32junk\n":               false,
		"git version 2.32":                     true,
		"git version unknown\n":                false,
		"":                                     false,
	} {
		if err := checkGitVersion(output); (err == nil) != ok {
			t.Errorf("%q: got %v", output, err)
		}
	}
}

// Go stamps a version made from Git tags into the binary, so the tag of a release
// would change what the same commit builds.
func TestCheckoutHasNoTags(t *testing.T) {
	repo, dir := t.TempDir(), filepath.Join(t.TempDir(), "source")
	runGit(t, "init", "--quiet", repo)
	writeFile(t, filepath.Join(repo, "file"), "content\n")
	revision := commitAll(t, repo)
	runGit(t, "-C", repo, "tag", "v1.0.0")
	if err := checkout(repo, dir, revision); err != nil {
		t.Fatal(err)
	}
	if tags := runGit(t, "-C", dir, "tag", "--list"); tags != "" {
		t.Errorf("the checkout has the tags %q", tags)
	}
}
