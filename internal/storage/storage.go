package storage

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

//go:embed bridge.py
var bridge string

// SchemaVersion is the supported SQLite schema (not an inspected database).
const SchemaVersion = 2

type Store struct{ Path string }

// Locate returns the store without creating or opening anything.
func Locate() (Store, error) {
	root := os.Getenv("FORGE_HOME")
	if root == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return Store{}, err
		}
		root = filepath.Join(config, "FiftyTwoLabs", "Forge")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(root, "forge.sqlite3")}, nil
}

// Open returns the store and creates its directory if needed.
func Open() (Store, error) {
	s, err := Locate()
	if err != nil {
		return Store{}, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0700); err != nil {
		return Store{}, err
	}
	return s, nil
}

// Read runs a read operation without changing local state. Unlike Call, it does
// not create a missing database or upgrade an older one, but refuses both.
func (s Store) Read(ctx context.Context, op string, data any, result any) error {
	if _, err := os.Stat(s.Path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("there is no Forge database yet; register a service first")
	} else if err != nil {
		return err
	}
	input, err := json.Marshal(map[string]any{"db": s.Path, "op": op, "data": data, "readOnly": true})
	if err != nil {
		return err
	}
	out, err := runner.Run(ctx, bridge, input, 15*time.Second)
	if err != nil {
		return err
	}
	var reply struct {
		Schema int             `json:"schema"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(out, &reply); err != nil {
		return err
	}
	if reply.Schema < SchemaVersion {
		return fmt.Errorf("the Forge database has schema %d and this command does not upgrade it to %d; forge service list does, after a backup", reply.Schema, SchemaVersion)
	}
	if reply.Schema > SchemaVersion {
		return fmt.Errorf("the Forge database has schema %d, which is newer than this version of Forge supports", reply.Schema)
	}
	return json.Unmarshal(reply.Result, result)
}

func (s Store) Call(ctx context.Context, op string, data any, result any) error {
	input, err := json.Marshal(map[string]any{"db": s.Path, "op": op, "data": data})
	if err != nil {
		return err
	}
	out, err := runner.Run(ctx, bridge, input, 15*time.Second)
	if err != nil {
		return err
	}
	return json.Unmarshal(out, result)
}
