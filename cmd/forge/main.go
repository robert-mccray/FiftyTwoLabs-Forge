package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/scaffold"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/storage"
)

const version = "1.0.0-dev"
const usage = `Forge - local-first engineering platform
  forge help | --help | -h
  forge version
  forge doctor
  forge project init --dir PATH --name ID --owner ID
  forge service register --manifest PATH/forge.json
  forge service list
  forge service show --name ID
  forge verify --service ID
  forge evidence list
  forge evidence show --id RUN
  forge evidence export --id RUN --sanitized
  forge status

FORGE_HOME overrides the private local SQLite state directory.
`

type Run struct {
	Schema      string          `json:"schemaVersion"`
	ID          string          `json:"id"`
	Service     string          `json:"service"`
	Adapter     string          `json:"adapter"`
	Started     string          `json:"started"`
	Finished    string          `json:"finished,omitempty"`
	State       string          `json:"state"`
	Outcome     string          `json:"outcome"`
	Fingerprint string          `json:"template_sha256,omitempty"`
	Scope       string          `json:"scope"`
	Reason      string          `json:"reason,omitempty"`
	Metrics     *runner.Metrics `json:"metrics,omitempty"`
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z07:00") }
func runID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}
func output(w io.Writer, value any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(value)
}
func parse(args []string, names ...string) (map[string]string, error) {
	f := flag.NewFlagSet("forge", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	values := map[string]*string{}
	for _, name := range names {
		values[name] = f.String(name, "", "")
	}
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	if f.NArg() != 0 {
		return nil, errors.New("unexpected positional argument")
	}
	result := map[string]string{}
	for name, v := range values {
		if *v == "" {
			return nil, fmt.Errorf("--%s is required", name)
		}
		result[name] = *v
	}
	return result, nil
}

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

var errUsage = errors.New("invalid command usage")

func usageError(err error) error {
	return fmt.Errorf("%w: %v", errUsage, err)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := runCLI(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if err := cli(ctx, args, stdout); err != nil {
		fmt.Fprintln(stderr, "forge:", err)
		if errors.Is(err, errUsage) {
			return exitUsage
		}
		return exitFailure
	}
	return exitOK
}

// parseStateCommand validates and parses command arguments once, before opening state.
func parseStateCommand(args []string) (map[string]string, error) {
	var names []string
	var flags []string
	switch args[0] {
	case "status":
		flags = args[1:]
	case "verify":
		names, flags = []string{"service"}, args[1:]
	case "service", "evidence":
		if len(args) < 2 {
			return nil, errors.New("missing subcommand; run forge help")
		}
		flags = args[2:]
		if args[0] == "service" {
			switch args[1] {
			case "register":
				names = []string{"manifest"}
			case "show":
				names = []string{"name"}
			case "list":
			default:
				return nil, errors.New("unknown service subcommand")
			}
		} else {
			switch args[1] {
			case "list":
			case "show":
				names = []string{"id"}
			case "export":
				if len(flags) == 0 || flags[len(flags)-1] != "--sanitized" {
					return nil, errors.New("export requires --sanitized after --id RUN")
				}
				names, flags = []string{"id"}, flags[:len(flags)-1]
			default:
				return nil, errors.New("unknown evidence subcommand")
			}
		}
	default:
		return nil, errors.New("unknown command; run forge help")
	}
	if len(names) == 0 && len(flags) != 0 {
		return nil, errors.New("unexpected arguments; run forge help")
	}
	v, err := parse(flags, names...)
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"service", "name"} {
		if id, exists := v[field]; exists && !catalog.ValidID(id) {
			return nil, errors.New("invalid service ID")
		}
	}
	return v, nil
}

func doctor(ctx context.Context, w io.Writer) error {
	// Probe the interpreter and SQLite library without opening or creating Forge state.
	const probe = `import json, sqlite3, sys
if sys.version_info < (3, 10):
    raise SystemExit(1)
print(json.dumps({"sqlite": sqlite3.sqlite_version, "python": sys.version.split()[0]}))`
	raw, err := runner.Run(ctx, probe, nil, 15*time.Second)
	if err != nil {
		return fmt.Errorf("Python 3.10+ and SQLite diagnostic failed: %w", err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		return err
	}
	d["forge"], d["os"], d["architecture"] = version, runtime.GOOS, runtime.GOARCH
	d["schema"] = 1 // supported schema, not an inspection of an existing database
	d["state_inspected"] = false
	optional := map[string]bool{}
	for _, tool := range []string{"git", "docker", "kind", "kubectl", "gitleaks", "trivy"} {
		_, err := exec.LookPath(tool)
		optional[tool] = err == nil
	}
	d["optional_tools"] = optional
	return output(w, d)
}

func cli(ctx context.Context, args []string, w io.Writer) error {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h")) {
		_, err := fmt.Fprint(w, usage)
		return err
	}
	if args[0] == "version" && len(args) == 1 {
		_, err := fmt.Fprintln(w, version)
		return err
	}
	if args[0] == "doctor" {
		if len(args) != 1 {
			return usageError(errors.New("doctor takes no arguments"))
		}
		return doctor(ctx, w)
	}
	if args[0] == "project" && len(args) >= 2 && args[1] == "init" {
		v, err := parse(args[2:], "dir", "name", "owner")
		if err != nil {
			return usageError(err)
		}
		if !catalog.ValidID(v["name"]) || !catalog.ValidID(v["owner"]) {
			return usageError(errors.New("invalid project name or owner ID"))
		}
		if err := scaffold.Init(v["dir"], v["name"], v["owner"]); err != nil {
			return err
		}
		return output(w, map[string]string{"created": v["name"], "manifest": filepath.Join(v["dir"], "forge.json")})
	}
	v, err := parseStateCommand(args)
	if err != nil {
		return usageError(err)
	}
	var registration catalog.Service
	if args[0] == "service" && args[1] == "register" {
		registration, err = catalog.Read(v["manifest"])
		if err != nil {
			return err
		}
	}
	s, err := storage.Open()
	if err != nil {
		return err
	}
	switch args[0] {
	case "service":
		switch args[1] {
		case "register":
			service := registration
			var existing *catalog.Service
			if err := s.Call(ctx, "service", map[string]string{"name": service.Name}, &existing); err != nil {
				return err
			}
			if existing != nil {
				return errors.New("service ID already registered; refusing overwrite")
			}
			var result catalog.Service
			if err := s.Call(ctx, "register", service, &result); err != nil {
				return err
			}
			return output(w, result)
		case "list":
			var result []catalog.Service
			if err := s.Call(ctx, "services", nil, &result); err != nil {
				return err
			}
			return output(w, result)
		case "show":
			service, err := getService(ctx, s, v["name"])
			if err != nil {
				return err
			}
			return output(w, service)
		}
	case "verify":
		service, err := getService(ctx, s, v["service"])
		if err != nil {
			return err
		}
		return verify(ctx, s, service, w)
	case "evidence":
		switch args[1] {
		case "list":
			var runs []Run
			if err := s.Call(ctx, "runs", nil, &runs); err != nil {
				return err
			}
			return output(w, runs)
		case "show", "export":
			var r *Run
			if err := s.Call(ctx, "run", map[string]string{"id": v["id"]}, &r); err != nil {
				return err
			}
			if r == nil {
				return errors.New("run not found")
			}
			if args[1] == "export" {
				if r.State == "running" {
					return errors.New("cannot export an unfinished run")
				}
				r.Service = "redacted"
				raw, err := json.Marshal(r)
				if err != nil {
					return err
				}
				return output(w, map[string]any{"evidence": r, "sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "digestScope": "sha256 of compact Go JSON evidence object; integrity only, not a signature"})
			}
			return output(w, r)
		}
	case "status":
		var services []catalog.Service
		var runs []Run
		if err := s.Call(ctx, "services", nil, &services); err != nil {
			return err
		}
		if err := s.Call(ctx, "runs", nil, &runs); err != nil {
			return err
		}
		type score struct {
			Service   string `json:"service"`
			Outcome   string `json:"outcome"`
			LastRun   string `json:"lastRun,omitempty"`
			Freshness string `json:"freshness"`
		}
		scores := []score{}
		for _, service := range services {
			item := score{Service: service.Name, Outcome: "unknown", Freshness: "unknown"}
			for _, r := range runs {
				if r.Service != service.Name {
					continue
				}
				item.Outcome = r.Outcome
				item.LastRun = r.ID
				if t, err := time.Parse(time.RFC3339Nano, r.Finished); err == nil {
					item.Freshness = "fresh"
					if time.Since(t) > 24*time.Hour || time.Since(t) < 0 {
						item.Freshness = "stale"
					}
				}
				break
			}
			scores = append(scores, item)
		}
		return output(w, scores)
	}
	return errors.New("unknown command; run forge help")
}

func getService(ctx context.Context, s storage.Store, name string) (catalog.Service, error) {
	if !catalog.ValidID(name) {
		return catalog.Service{}, errors.New("invalid service ID")
	}
	var service *catalog.Service
	if err := s.Call(ctx, "service", map[string]string{"name": name}, &service); err != nil {
		return catalog.Service{}, err
	}
	if service == nil {
		return catalog.Service{}, errors.New("service not found")
	}
	return *service, service.Manifest.Validate()
}

func verify(ctx context.Context, s storage.Store, service catalog.Service, w io.Writer) error {
	id, err := runID()
	if err != nil {
		return err
	}
	r := Run{Schema: "forge.evidence/v1", ID: id, Service: service.Name, Adapter: catalog.Adapter, Started: now(), State: "running", Outcome: "pending", Scope: "approved immutable sample; 20 loopback requests, 4 workers; no production or arbitrary repository testing"}
	var ignored Run
	if err := s.Call(ctx, "start", r, &ignored); err != nil {
		return err
	}
	// A changed manifest is not silently accepted after registration.
	current, checkErr := catalog.Read(filepath.Join(service.Root, "forge.json"))
	if checkErr == nil && (current.Name != service.Name || current.Owner != service.Owner || current.Root != service.Root) {
		checkErr = errors.New("registered manifest changed")
	}
	if checkErr == nil {
		r.Fingerprint, checkErr = scaffold.Fingerprint(service.Root)
	}
	if checkErr != nil {
		r.State = "failed"
		r.Outcome = "skipped"
		r.Reason = "sample or manifest differs from approved registration"
	} else {
		m, err := runner.Verify(ctx, scaffold.Source("app.py"), scaffold.Source("test_app.py"))
		switch {
		case err == nil:
			r.State = "succeeded"
			r.Outcome = "passed"
			r.Metrics = &m
		case errors.Is(err, context.Canceled):
			r.State = "cancelled"
			r.Outcome = "error"
			r.Reason = "cancelled"
		case errors.Is(err, runner.ErrAssertion):
			r.State = "failed"
			r.Outcome = "failed"
			r.Reason = "fixture assertion failed"
		default:
			r.State = "failed"
			r.Outcome = "error"
			r.Reason = "adapter runtime or contract failure"
		}
	}
	r.Finished = now()
	// Persist the terminal result even when the caller cancelled verification.
	persist, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.Call(persist, "finish", r, &ignored); err != nil {
		return fmt.Errorf("terminal evidence persistence failed for %s: %w", r.ID, err)
	}
	if err := output(w, r); err != nil {
		return err
	}
	if r.Outcome != "passed" {
		return errors.New("verification did not pass")
	}
	return nil
}
