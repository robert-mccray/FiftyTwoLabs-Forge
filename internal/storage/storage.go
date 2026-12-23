package storage

import (
	"context"
	_ "embed"
	"encoding/json"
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

func Open() (Store, error) {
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
	if err := os.MkdirAll(root, 0700); err != nil {
		return Store{}, err
	}
	return Store{filepath.Join(root, "forge.sqlite3")}, nil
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
