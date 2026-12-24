package scaffold

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
)

// Naming each file keeps out local leftovers such as __pycache__, which a
// pattern would include and Git does not report.
//
//go:embed sample/app.py sample/test_app.py sample/Dockerfile
var bundled embed.FS

var files = []string{"app.py", "test_app.py", "Dockerfile"}

func Source(name string) []byte {
	data, err := bundled.ReadFile("sample/" + name)
	if err != nil {
		panic(err)
	}
	return data
}

// Init creates only a new directory. Existing paths are never overwritten.
// Pin the parent and then the new project directory so file operations cannot
// follow a link outside their pinned root. This is not a sandbox against a
// malicious local operator who can modify the parent directory itself.
func Init(path, name, owner string) error {
	m := catalog.Manifest{Schema: catalog.Schema, Name: name, Owner: owner, Template: catalog.Template, Adapters: []string{catalog.Adapter}, Environment: "local"}
	if err := m.Validate(); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parentPath, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return err
	}
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		return err
	}
	defer parent.Close()
	base := filepath.Base(abs)
	if err := parent.Mkdir(base, 0700); err != nil {
		return fmt.Errorf("create new project: %w", err)
	}
	info, err := parent.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("new project directory changed")
	}
	project, err := parent.OpenRoot(base)
	if err != nil {
		return err
	}
	defer project.Close()
	opened, err := project.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return errors.New("new project directory changed")
	}
	for _, name := range files {
		if err := writeNew(project, name, Source(name)); err != nil {
			return err
		}
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := writeNew(project, "forge.json", append(manifest, '\n')); err != nil {
		return err
	}
	return writeNew(project, "README.md", []byte("# Sample HTTP service\n\nRun `python -m unittest` or `python app.py`. Default HTTP bind: loopback.\n\nOptional local container: `docker build -t forge-sample .`, then `docker run --rm -p 127.0.0.1:8080:8080 forge-sample`.\n"))
}

func writeNew(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	return errors.Join(err, closeErr)
}

// Fingerprint verifies the exact review-approved sample files, not arbitrary code.
// Read at most the size of each approved file plus one byte, even if the
// underlying file changes after inspection. The adapter executes embedded
// assets rather than any files read here.
func Fingerprint(root string) (string, error) {
	project, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer project.Close()
	hash := sha256.New()
	for _, name := range files {
		data, err := readApproved(project, name, Source(name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%s\x00", name)
		hash.Write(data)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

var errTemplate = errors.New("sample is missing or differs from approved template")

func readApproved(root *os.Root, name string, expected []byte) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(expected)) {
		return nil, errTemplate
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, errTemplate
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() != int64(len(expected)) {
		return nil, errTemplate
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(len(expected))+1))
	if err != nil || !bytes.Equal(data, expected) {
		return nil, errTemplate
	}
	return data, nil
}
