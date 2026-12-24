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
	"syscall"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/evidence"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/infrastructure"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/lease"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/scaffold"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/storage"
)

const version = "1.0.0-rc.1"
const usage = `Forge - local-first engineering platform
  forge help | --help | -h
  forge version
  forge doctor
  forge project init --dir PATH --name ID --owner ID
  forge service register --manifest PATH/forge.json
  forge service list
  forge service show --name ID
  forge verify --service ID
  forge deploy plan --service ID --environment local
  forge evidence list
  forge evidence show --id RUN
  forge evidence export --id RUN --sanitized
  forge evidence recover --id RUN
  forge status

FORGE_HOME overrides the private local SQLite state directory.
`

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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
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
	case "deploy":
		if len(args) < 2 || args[1] != "plan" {
			return nil, errors.New("only deploy plan is available")
		}
		names, flags = []string{"service", "environment"}, args[2:]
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
			case "show", "recover":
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
	if environment, exists := v["environment"]; exists && environment != "local" {
		return nil, errors.New("only the local environment is supported")
	}
	if args[0] == "evidence" && args[1] == "recover" && !lease.ValidID(v["id"]) {
		return nil, errors.New("invalid run ID")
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
	d["schema"] = storage.SchemaVersion // supported schema, not an inspection of an existing database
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
	if args[0] == "deploy" { // before storage.Open, because planning changes nothing
		return deployPlan(ctx, v["service"], w)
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
			service, err := getService(ctx, s.Call, v["name"])
			if err != nil {
				return err
			}
			return output(w, service)
		}
	case "verify":
		service, err := getService(ctx, s.Call, v["service"])
		if err != nil {
			return err
		}
		return verify(ctx, s, service, w)
	case "evidence":
		switch args[1] {
		case "list":
			var runs []evidence.Record
			if err := s.Call(ctx, "runs", nil, &runs); err != nil {
				return err
			}
			return output(w, runs)
		case "recover":
			return recoverRun(ctx, s, v["id"], w)
		case "show", "export":
			var r *evidence.Record
			if err := s.Call(ctx, "run", map[string]string{"id": v["id"]}, &r); err != nil {
				return err
			}
			if r == nil {
				return errors.New("run not found")
			}
			if args[1] == "export" {
				clean, err := r.Redact()
				if err != nil {
					return fmt.Errorf("cannot export run: %w", err)
				}
				raw, err := json.Marshal(clean)
				if err != nil {
					return err
				}
				return output(w, map[string]any{"evidence": clean, "sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "digestScope": "sha256 of compact Go JSON evidence object; integrity only, not a signature"})
			}
			return output(w, r)
		}
	case "status":
		var services []catalog.Service
		var runs []evidence.Record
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

// getService finds a service with either Store.Call or Store.Read.
func getService(ctx context.Context, lookup func(context.Context, string, any, any) error, name string) (catalog.Service, error) {
	if !catalog.ValidID(name) {
		return catalog.Service{}, errors.New("invalid service ID")
	}
	var service *catalog.Service
	if err := lookup(ctx, "service", map[string]string{"name": name}, &service); err != nil {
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
	started := time.Now()
	record, err := evidence.Start(id, service.Name, started)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fingerprint := approvedFingerprint(service)
	// From here on, a run that Forge cannot finish can be recovered.
	owner, err := lease.Create(filepath.Dir(s.Path), lease.NewFacts(id, service.Name, record.Started, fingerprint))
	if err != nil {
		return fmt.Errorf("cannot create run lease: %w", err)
	}
	if err := persist(ctx, s, "start", record); err != nil {
		_ = owner.Close() // the run may have been stored, so keep its lease
		return fmt.Errorf("could not confirm the start of run %s: %w", id, err)
	}
	result := execution.Result{State: "failed", Outcome: "skipped", Reason: "precondition_failed"}
	if fingerprint != "" {
		result = runSample(ctx, id, fingerprint)
	}
	// Elapsed time is monotonic, so a clock change cannot put the finish before the start.
	record, err = record.Finish(result, fingerprint, started.Add(time.Since(started)))
	if err == nil {
		err = persist(ctx, s, "finish", record)
	}
	if err != nil {
		_ = owner.Close()
		return fmt.Errorf("could not confirm the result of run %s; check it with evidence show, or close it with evidence recover: %w", id, err)
	}
	_ = owner.Remove() // the result is stored; recover deletes a file left here
	if err := output(w, record); err != nil {
		return err
	}
	if record.Outcome != "passed" {
		return fmt.Errorf("verification did not pass: %s", result.Reason)
	}
	return nil
}

// persist stores a record. Cancelling must not interrupt it: a committed start
// would then have no terminal result.
func persist(ctx context.Context, s storage.Store, op string, r evidence.Record) error {
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	var ignored evidence.Record
	return s.Call(bounded, op, r, &ignored)
}

// approvedFingerprint returns the template digest, or nothing if the project no
// longer matches its registration.
func approvedFingerprint(service catalog.Service) string {
	current, err := catalog.Read(filepath.Join(service.Root, "forge.json"))
	if err != nil || current.Name != service.Name || current.Owner != service.Owner || current.Root != service.Root {
		return ""
	}
	fingerprint, err := scaffold.Fingerprint(service.Root)
	if err != nil {
		return ""
	}
	return fingerprint
}

// runSample runs the approved sample. It never runs the project's own files.
func runSample(ctx context.Context, id, fingerprint string) execution.Result {
	result, err := execution.Run(ctx, execution.Input{
		RunID:   id,
		Adapter: catalog.Adapter,
		Source:  execution.Source{Kind: "template-sha256", Value: fingerprint},
		Files:   map[string][]byte{"app.py": scaffold.Source("app.py"), "test_app.py": scaffold.Source("test_app.py")},
	})
	if err != nil { // policy refused it, so nothing ran
		return execution.Result{State: "failed", Outcome: "error", Reason: "internal_error"}
	}
	return result
}

// deployPlan prints what a deployment would create. It changes nothing.
func deployPlan(ctx context.Context, name string, w io.Writer) error {
	s, err := storage.Locate()
	if err != nil {
		return err
	}
	service, err := getService(ctx, s.Read, name)
	if err != nil {
		return err
	}
	fingerprint := approvedFingerprint(service)
	if fingerprint == "" {
		return errors.New("project no longer matches its registration or the approved template")
	}
	target, err := infrastructure.ReadTarget(ctx)
	if err != nil {
		return err
	}
	plan, err := infrastructure.NewPlan(service.Name, fingerprint, target, time.Now())
	if err != nil {
		return err
	}
	id, err := plan.ID()
	if err != nil {
		return err
	}
	return output(w, map[string]any{"id": id, "plan": plan, "applied": false})
}

// recoverRun closes a run whose owner is gone. Holding the lease proves that,
// and storage only accepts a result for a run that is still running.
func recoverRun(ctx context.Context, s storage.Store, id string, w io.Writer) error {
	owner, leaseErr := lease.Open(filepath.Dir(s.Path), id)
	if leaseErr == nil {
		defer owner.Close()
	}
	var record *evidence.Record
	if err := s.Call(ctx, "run", map[string]string{"id": id}, &record); err != nil {
		return err
	}
	if record == nil {
		// A storage process can outlive a killed Forge for a moment and still
		// store the run, so its lease stays.
		return errors.New("run not found; if Forge has only just stopped, try again")
	}
	if record.State != "running" {
		if leaseErr == nil {
			_ = owner.Remove()
		}
		return errors.New("run is already finished; finished evidence does not change")
	}
	switch {
	case errors.Is(leaseErr, lease.ErrActive):
		return errors.New("run is still active; if Forge has only just stopped, try again")
	case errors.Is(leaseErr, lease.ErrMissing):
		return errors.New("run cannot be recovered, because nothing shows that its owner is gone; it stays running, so verify the service again")
	case leaseErr != nil:
		return fmt.Errorf("run cannot be recovered: %w", leaseErr)
	}
	facts := owner.Facts
	if facts.Service != record.Service || facts.Started != record.Started {
		return errors.New("run cannot be recovered: its lease describes a different run")
	}
	if facts.Fingerprint != "" && facts.Fingerprint != templateFingerprint() {
		return errors.New("run cannot be recovered: its digest is not the approved template")
	}
	closed, err := record.Recover(facts.Fingerprint, time.Now())
	if err != nil {
		return fmt.Errorf("run cannot be recovered; check the system clock: %w", err)
	}
	if err := persist(ctx, s, "finish", closed); err != nil {
		return fmt.Errorf("recovery was not confirmed; check the run with evidence show: %w", err)
	}
	_ = owner.Remove()
	return output(w, closed)
}
