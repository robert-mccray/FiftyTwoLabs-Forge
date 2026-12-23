package lease

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const id = "0123456789abcdef0123456789abcdef"

var facts = NewFacts(id, "sample-api", "2026-01-02T03:04:05.000000000Z", strings.Repeat("a", 64))

func create(t *testing.T, home string) *Lease {
	t.Helper()
	l, err := Create(home, facts)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestLifecycle(t *testing.T) {
	home := t.TempDir()
	if _, err := Open(home, id); !errors.Is(err, ErrMissing) {
		t.Errorf("before create: %v", err)
	}
	owner := create(t, home)
	if _, err := Open(home, id); !errors.Is(err, ErrActive) {
		t.Errorf("while held: %v", err)
	}
	if _, err := Create(home, facts); err == nil {
		t.Error("an existing lease was replaced")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(home, facts); err == nil {
		t.Error("an abandoned lease was replaced")
	}
	next, err := Open(home, id)
	if err != nil {
		t.Fatal(err)
	}
	if next.Facts != facts {
		t.Errorf("read %+v, want %+v", next.Facts, facts)
	}
	if err := next.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(home, id); !errors.Is(err, ErrMissing) {
		t.Errorf("after remove: %v", err)
	}
}

func TestOpenRejectsBadContents(t *testing.T) {
	home := t.TempDir()
	if err := create(t, home).Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, name(id))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	good := string(raw)
	for what, bad := range map[string]string{
		"empty":                   "",
		"cut short":               good[:len(good)/2],
		"duplicate key":           strings.Replace(good, `"service":`, `"service":"other-api","service":`, 1),
		"unknown key":             strings.Replace(good, `"service":`, `"pid":"1","service":`, 1),
		"trailing data":           good + good,
		"too large":               good + strings.Repeat(" ", maxSize),
		"another version":         strings.Replace(good, "lease/v1", "lease/v2", 1),
		"another run":             strings.Replace(good, id, strings.Repeat("f", 32), 1),
		"unknown precondition":    strings.Replace(good, `"met"`, `"unknown"`, 1),
		"failed with a digest":    strings.Replace(good, `"met"`, `"failed"`, 1),
		"met without a digest":    strings.Replace(good, `,"template_sha256":"`+strings.Repeat("a", 64)+`"`, "", 1),
		"digest of another shape": strings.Replace(good, strings.Repeat("a", 64), "main", 1),
	} {
		if bad == good {
			t.Fatalf("%s: test did not change the lease", what)
		}
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if l, err := Open(home, id); err == nil {
			t.Errorf("%s accepted: %+v", what, l.Facts)
			l.Close()
		}
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	l, err := Open(home, id)
	if err != nil {
		t.Fatalf("a refused lease could not be opened again: %v", err)
	}
	l.Close()
}

func TestPathsStayPlain(t *testing.T) {
	for _, bad := range []string{"", "x", "../" + id, strings.ToUpper(id), id + ".lock", id + "\n"} {
		if ValidID(bad) {
			t.Errorf("%q is a valid ID", bad)
		}
		if _, err := Open(t.TempDir(), bad); err == nil || errors.Is(err, ErrMissing) {
			t.Errorf("%q was looked up: %v", bad, err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("cannot create links here: %v", err)
		}
	}
	// The link's target is a valid lease, so only the link can be the reason.
	home := t.TempDir()
	if err := create(t, home).Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, name(id))
	if err := os.Rename(path, filepath.Join(home, directory, "real")); err != nil {
		t.Fatal(err)
	}
	link("real", path)
	if _, err := Open(home, id); err == nil {
		t.Error("linked lease was opened")
	}
	if _, err := Create(home, facts); err == nil {
		t.Error("lease was created through a link")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, directory, "real"), path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, directory), filepath.Join(home, "elsewhere")); err != nil {
		t.Fatal(err)
	}
	link("elsewhere", filepath.Join(home, directory))
	if _, err := Open(home, id); err == nil {
		t.Error("lease was opened through a linked directory")
	}
}
