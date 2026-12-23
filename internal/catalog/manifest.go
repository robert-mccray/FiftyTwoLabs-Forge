package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const Schema = "forge.service/v1"
const Template = "sample-http-service@1"
const Adapter = "sample-http@1"

var identifier = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

type Manifest struct {
	Schema      string   `json:"schemaVersion"`
	Name        string   `json:"name"`
	Owner       string   `json:"owner"`
	Template    string   `json:"template"`
	Adapters    []string `json:"adapters"`
	Environment string   `json:"environment"`
}

type Service struct {
	Manifest
	Root string `json:"root"`
}

func ValidID(value string) bool { return identifier.MatchString(value) }

func (m Manifest) Validate() error {
	if m.Schema != Schema || !ValidID(m.Name) || !ValidID(m.Owner) {
		return errors.New("invalid schema, name or owner")
	}
	if m.Template != Template || m.Environment != "local" {
		return errors.New("only sample-http-service@1 and local environment are supported")
	}
	if len(m.Adapters) != 1 || m.Adapters[0] != Adapter {
		return errors.New("adapter must be sample-http@1")
	}
	return nil
}

func Read(path string) (Service, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Service{}, err
	}
	if filepath.Base(abs) != "forge.json" {
		return Service{}, errors.New("manifest must be named forge.json")
	}
	root, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return Service{}, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Service{}, err
	}
	if filepath.Dir(resolved) != root {
		return Service{}, errors.New("manifest escapes project root")
	}
	f, err := os.Open(resolved)
	if err != nil {
		return Service{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 {
		return Service{}, errors.New("manifest must be a regular file at most 16 KiB")
	}
	d := json.NewDecoder(io.LimitReader(f, 16385))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return Service{}, errors.New("manifest must be a JSON object")
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return Service{}, err
		}
		key, ok := token.(string)
		if !ok {
			return Service{}, errors.New("invalid manifest key")
		}
		switch key {
		case "schemaVersion", "name", "owner", "template", "adapters", "environment":
		default:
			return Service{}, errors.New("unknown manifest field")
		}
		if _, exists := fields[key]; exists {
			return Service{}, errors.New("duplicate manifest field")
		}
		var data json.RawMessage
		if err := d.Decode(&data); err != nil {
			return Service{}, err
		}
		fields[key] = data
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return Service{}, errors.New("invalid manifest object")
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return Service{}, errors.New("trailing manifest data")
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return Service{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Service{}, fmt.Errorf("invalid manifest: %w", err)
	}
	if err = m.Validate(); err != nil {
		return Service{}, err
	}
	return Service{m, root}, nil
}
