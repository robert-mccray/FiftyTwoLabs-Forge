package scaffold

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
)

//go:embed sample/*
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
func Init(path, name, owner string) error {
	m := catalog.Manifest{Schema: catalog.Schema, Name: name, Owner: owner, Template: catalog.Template, Adapters: []string{catalog.Adapter}, Environment: "local"}
	if err := m.Validate(); err != nil {
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return err
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if err := os.Mkdir(abs, 0700); err != nil {
		return fmt.Errorf("create new project: %w", err)
	}
	for _, name := range files {
		if err := writeNew(filepath.Join(abs, name), Source(name)); err != nil {
			return err
		}
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := writeNew(filepath.Join(abs, "forge.json"), append(manifest, '\n')); err != nil {
		return err
	}
	return writeNew(filepath.Join(abs, "README.md"), []byte("# Sample HTTP service\n\nRun `python -m unittest` or `python app.py`. Default HTTP bind: loopback.\n\nOptional local container: `docker build -t forge-sample .`, then `docker run --rm -p 127.0.0.1:8080:8080 forge-sample`.\n"))
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	return errors.Join(err, closeErr)
}

// Fingerprint verifies the exact review-approved sample files, not arbitrary code.
func Fingerprint(root string) (string, error) {
	hash := sha256.New()
	for _, name := range files {
		path := filepath.Join(root, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(Source(name))) {
			return "", errors.New("sample is missing or differs from approved template")
		}
		data, err := os.ReadFile(path)
		if err != nil || sha256.Sum256(data) != sha256.Sum256(Source(name)) {
			return "", errors.New("sample differs from approved template")
		}
		fmt.Fprintf(hash, "%s\x00", name)
		hash.Write(data)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
