package scaffold

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
)

func newSample(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample")
	if err := Init(path, "sample-api", "sample-team"); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInitCreatesApprovedFilesAndStableFingerprint(t *testing.T) {
	path := newSample(t)
	service, err := catalog.Read(filepath.Join(path, "forge.json"))
	if err != nil || service.Name != "sample-api" || service.Owner != "sample-team" || service.Template != catalog.Template {
		t.Fatalf("manifest: %+v %v", service, err)
	}
	h := sha256.New()
	for _, name := range files {
		got, err := os.ReadFile(filepath.Join(path, name))
		if err != nil || !bytes.Equal(got, Source(name)) {
			t.Fatalf("file %s differs: %v", name, err)
		}
		fmt.Fprintf(h, "%s\x00", name)
		h.Write(got)
	}
	want := fmt.Sprintf("%x", h.Sum(nil))
	second := newSample(t)
	for _, root := range []string{path, second} {
		got, err := Fingerprint(root)
		if err != nil || got != want {
			t.Fatalf("fingerprint: %q want %q: %v", got, want, err)
		}
	}
}

func TestOnlyApprovedFilesAreEmbedded(t *testing.T) {
	entries, err := bundled.ReadDir("sample")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(files) {
		t.Errorf("embedded %v, want only %v", entries, files)
	}
	for _, name := range files {
		if len(Source(name)) == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}

func TestInitRefusesExistingAndInvalidPaths(t *testing.T) {
	parent := t.TempDir()
	existing := filepath.Join(parent, "existing")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(existing, "sentinel")
	if err := os.WriteFile(sentinel, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{existing, sentinel, filepath.Join(parent, "missing", "project")} {
		if err := Init(target, "sample-api", "sample-team"); err == nil {
			t.Fatalf("accepted %s", target)
		}
	}
	invalid := filepath.Join(parent, "invalid")
	if err := Init(invalid, "../escape", "sample-team"); err == nil {
		t.Fatal("invalid name accepted")
	}
	if _, err := os.Stat(invalid); !os.IsNotExist(err) {
		t.Fatalf("invalid init created a directory: %v", err)
	}
	if runtime.GOOS == "windows" {
		if err := Init(filepath.Join(parent, "NUL"), "sample-api", "sample-team"); err == nil {
			t.Fatal("reserved device name accepted")
		}
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "unchanged" {
		t.Fatalf("sentinel changed: %q %v", got, err)
	}
	entries, err := os.ReadDir(existing)
	if err != nil || len(entries) != 1 {
		t.Fatalf("existing directory modified: %v %v", entries, err)
	}
}

func TestFingerprintRejectsUnapprovedFiles(t *testing.T) {
	for _, change := range []struct {
		name string
		edit func(string) error
	}{
		{"missing", func(path string) error { return os.Remove(path) }},
		{"same-size change", func(path string) error {
			data := Source("app.py")
			data[0] ^= 1
			return os.WriteFile(path, data, 0600)
		}},
		{"oversize", func(path string) error {
			return os.WriteFile(path, bytes.Repeat([]byte("x"), len(Source("app.py"))+1), 0600)
		}},
		{"directory", func(path string) error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return os.Mkdir(path, 0700)
		}},
	} {
		t.Run(change.name, func(t *testing.T) {
			root := newSample(t)
			if err := change.edit(filepath.Join(root, "app.py")); err != nil {
				t.Fatal(err)
			}
			if got, err := Fingerprint(root); err == nil || got != "" {
				t.Fatalf("unapproved sample fingerprinted: %q %v", got, err)
			}
		})
	}
}

func TestFingerprintAndInitRefuseLinks(t *testing.T) {
	root := newSample(t)
	outside := t.TempDir()
	target := filepath.Join(outside, "app.py")
	if err := os.WriteFile(target, Source("app.py"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "app.py")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		skipUnavailableSymlink(t, err)
	}
	if got, err := Fingerprint(root); err == nil || got != "" {
		t.Fatalf("outside link accepted: %q %v", got, err)
	}
	other := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(outside, other); err != nil {
		skipUnavailableSymlink(t, err)
	}
	if err := Init(other, "sample-api", "sample-team"); err == nil {
		t.Fatal("existing directory link accepted")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 1 || !strings.EqualFold(entries[0].Name(), "app.py") {
		t.Fatalf("outside directory modified: %v %v", entries, err)
	}
}

func skipUnavailableSymlink(t *testing.T, err error) {
	t.Helper()
	if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.Errno(1314))) {
		t.Skipf("symlinks require unavailable Windows privilege: %v", err)
	}
	t.Fatal(err)
}

func TestFingerprintRefusesMatchingInsideLink(t *testing.T) {
	root := newSample(t)
	if err := os.WriteFile(filepath.Join(root, "copy.py"), Source("app.py"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "app.py")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("copy.py", link); err != nil {
		skipUnavailableSymlink(t, err)
	}
	if got, err := Fingerprint(root); err == nil || got != "" {
		t.Fatalf("inside symlink accepted: %q %v", got, err)
	}
}
