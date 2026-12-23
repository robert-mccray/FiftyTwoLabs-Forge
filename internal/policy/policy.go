// Package policy holds the fixed list of adapters Forge may run and what each
// one may receive and report. A manifest can name an adapter but cannot add one.
package policy

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/adapters/python"
)

// ErrDenied means the request was refused and nothing was started.
var ErrDenied = errors.New("denied by adapter policy")

// Option is the set of values one adapter option accepts: a listed token, or a
// whole number from Min to Max when Tokens is empty.
type Option struct {
	Tokens   []string
	Min, Max int
}

// Measurement is what an adapter may report under one name.
type Measurement struct {
	Unit     string
	Min, Max float64
}

type Adapter struct {
	ID           string
	Operation    string
	Script       string   // compiled in; passed to the interpreter as one argument
	Files        []string // exact workspace file names
	Options      map[string]Option
	Measurements map[string]Measurement // a pass must report all of them
	Timeout      time.Duration
	MaxOutput    int
}

// approved builds the list anew on every call, so no caller can change it
// through the maps and slices of an Adapter it was given.
func approved() []Adapter {
	return []Adapter{{
		ID:        "sample-http@1",
		Operation: "verify",
		Script:    python.SampleHTTP,
		Files:     []string{"app.py", "test_app.py"},
		Measurements: map[string]Measurement{
			"requests":            {Unit: "count", Min: 20, Max: 20},
			"p95_ms":              {Unit: "ms", Min: 0.001, Max: 60_000},
			"requests_per_second": {Unit: "requests_per_second", Min: 0.001, Max: 1_000_000},
		},
		Timeout:   30 * time.Second,
		MaxOutput: 1 << 20,
	}}
}

// Lookup returns an approved adapter by its exact, versioned ID.
func Lookup(id string) (Adapter, error) {
	for _, a := range approved() {
		if a.ID == id {
			return a, nil
		}
	}
	return Adapter{}, fmt.Errorf("%w: adapter is not approved", ErrDenied)
}

// Check refuses options and files the adapter does not define. Errors never
// repeat a rejected name or value, because it could be a secret.
func (a Adapter) Check(options map[string]any, files map[string][]byte) error {
	for name, value := range options {
		option, ok := a.Options[name]
		if !ok || !option.accepts(value) {
			return fmt.Errorf("%w: option is not approved for %s", ErrDenied, a.ID)
		}
	}
	if len(files) != len(a.Files) {
		return fmt.Errorf("%w: unexpected workspace files for %s", ErrDenied, a.ID)
	}
	for _, name := range a.Files {
		if _, ok := files[name]; !ok {
			return fmt.Errorf("%w: unexpected workspace files for %s", ErrDenied, a.ID)
		}
	}
	return nil
}

func (o Option) accepts(value any) bool {
	switch v := value.(type) {
	case string:
		return slices.Contains(o.Tokens, v)
	case int:
		return len(o.Tokens) == 0 && v >= o.Min && v <= o.Max
	}
	return false
}
