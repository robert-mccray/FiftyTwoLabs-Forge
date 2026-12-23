// Package evidence builds, validates and redacts forge.evidence/v1 records.
package evidence

import (
	"errors"
	"math"
	"regexp"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
)

const (
	Version = "forge.evidence/v1"
	Scope   = "approved immutable sample; 20 loopback requests, 4 workers; no production or arbitrary repository testing"

	maxRecord  = 16 << 10
	timeLayout = "2006-01-02T15:04:05.000000000Z"
	redacted   = "redacted"
)

// v1 has one free-text reason, so several reason codes share a sentence. These
// are the sentences the CLI already writes.
const (
	reasonFailed    = "fixture assertion failed"
	reasonSkipped   = "sample or manifest differs from approved registration"
	reasonCancelled = "cancelled"
	reasonError     = "adapter runtime or contract failure"
	reasonLost      = "interrupted before a result was recorded"
)

var (
	runID     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	digest    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{9}Z$`)
)

type Metrics struct {
	Requests int     `json:"requests"`
	P95      float64 `json:"p95_ms"`
	Rate     float64 `json:"requests_per_second"`
}

// Record is forge.evidence/v1. Field order matches the CLI's existing records,
// because the export digest depends on it.
type Record struct {
	Schema      string   `json:"schemaVersion"`
	ID          string   `json:"id"`
	Service     string   `json:"service"`
	Adapter     string   `json:"adapter"`
	Started     string   `json:"started"`
	Finished    string   `json:"finished,omitempty"`
	State       string   `json:"state"`
	Outcome     string   `json:"outcome"`
	Fingerprint string   `json:"template_sha256,omitempty"`
	Scope       string   `json:"scope"`
	Reason      string   `json:"reason,omitempty"`
	Metrics     *Metrics `json:"metrics,omitempty"`
}

// ValidPair reports whether ADR 0001 allows a state and outcome together.
func ValidPair(state, outcome string) bool {
	switch state + "/" + outcome {
	case "running/pending", "succeeded/passed", "failed/failed", "failed/skipped", "failed/error", "cancelled/error":
		return true
	}
	return false
}

// Start returns the record for a run that has not finished.
func Start(id, service string, at time.Time) (Record, error) {
	r := Record{
		Schema: Version, ID: id, Service: service, Adapter: catalog.Adapter, Scope: Scope,
		Started: at.UTC().Format(timeLayout), State: "running", Outcome: "pending",
	}
	return r, r.Validate()
}

// Skip finishes a run whose precondition failed, so nothing was executed.
func (r Record) Skip(at time.Time) (Record, error) {
	return r.Finish(execution.Result{State: "failed", Outcome: "skipped", Reason: "precondition_failed"}, "", at)
}

// Finish applies an execution result. The receiver must be a running record; a
// finished one never changes.
func (r Record) Finish(result execution.Result, fingerprint string, at time.Time) (Record, error) {
	if err := r.Validate(); err != nil {
		return Record{}, err
	}
	if r.State != "running" {
		return Record{}, errors.New("evidence is already finished")
	}
	r.State, r.Outcome, r.Finished = result.State, result.Outcome, at.UTC().Format(timeLayout)
	r.Fingerprint = fingerprint
	switch result.State + "/" + result.Outcome {
	case "succeeded/passed":
		r.Metrics = &Metrics{
			Requests: int(result.Measurements["requests"].Value),
			P95:      result.Measurements["p95_ms"].Value,
			Rate:     result.Measurements["requests_per_second"].Value,
		}
	case "failed/failed":
		r.Reason = reasonFailed
	case "failed/skipped":
		r.Reason, r.Fingerprint = reasonSkipped, "" // v1 has no digest for a run that was skipped
	case "cancelled/error":
		r.Reason = reasonCancelled
	default:
		r.Reason = reasonError
	}
	return r, r.Validate()
}

// Recover closes a run whose owner is known to be gone. The outcome is never a
// pass. An empty fingerprint means the precondition had failed, so nothing was
// going to run. Finished is the time of recovery; when the owner stopped is
// unknown.
func (r Record) Recover(fingerprint string, at time.Time) (Record, error) {
	if fingerprint == "" {
		return r.Skip(at)
	}
	r, err := r.Finish(execution.Result{State: "failed", Outcome: "error"}, fingerprint, at)
	if err != nil {
		return Record{}, err
	}
	r.Reason = reasonLost
	return r, r.Validate()
}

// Decode reads and validates one stored record.
func Decode(data []byte) (Record, error) {
	var r Record
	if len(data) > maxRecord {
		return Record{}, errors.New("evidence record is too large")
	}
	if err := execution.Decode(data, &r); err != nil {
		return Record{}, err
	}
	return r, r.Validate()
}

// Validate applies the v1 schema, plus the rules a schema cannot express: real
// dates, and a finish that is not before the start.
func (r Record) Validate() error {
	if r.Schema != Version || !runID.MatchString(r.ID) || !catalog.ValidID(r.Service) || r.Adapter != catalog.Adapter {
		return errors.New("invalid evidence identity")
	}
	if !ValidPair(r.State, r.Outcome) {
		return errors.New("invalid evidence state and outcome")
	}
	if n := len([]rune(r.Scope)); n < 1 || n > 512 || len([]rune(r.Reason)) > 256 {
		return errors.New("invalid evidence text")
	}
	if r.Fingerprint != "" && !digest.MatchString(r.Fingerprint) {
		return errors.New("invalid evidence digest")
	}
	started, err := parseTime(r.Started)
	if err != nil {
		return err
	}
	if r.State == "running" {
		if r.Finished != "" || r.Reason != "" || r.Fingerprint != "" || r.Metrics != nil {
			return errors.New("running evidence cannot have results")
		}
		return nil
	}
	finished, err := parseTime(r.Finished)
	if err != nil {
		return err
	}
	if finished.Before(started) {
		return errors.New("evidence finishes before it starts")
	}
	if (r.Outcome == "skipped") != (r.Fingerprint == "") {
		return errors.New("evidence digest does not fit its outcome")
	}
	if r.Outcome != "passed" {
		if r.Reason == "" || r.Metrics != nil {
			return errors.New("evidence without a pass needs a reason and no metrics")
		}
		return nil
	}
	m := r.Metrics
	if r.Reason != "" || m == nil || m.Requests < 1 || !positive(m.P95) || !positive(m.Rate) {
		return errors.New("passed evidence needs complete metrics and no reason")
	}
	return nil
}

func positive(value float64) bool { return value > 0 && !math.IsInf(value, 0) }

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(timeLayout, value)
	if err != nil || !timestamp.MatchString(value) {
		return time.Time{}, errors.New("invalid evidence time")
	}
	return parsed, nil
}

// Redact returns the record for a sanitized export. It removes the service name
// and any scope or reason text that Forge did not write itself.
func (r Record) Redact() (Record, error) {
	if err := r.Validate(); err != nil {
		return Record{}, err
	}
	if r.State == "running" {
		return Record{}, errors.New("cannot export unfinished evidence")
	}
	r.Service = redacted
	if r.Scope != Scope {
		r.Scope = redacted
	}
	switch r.Reason {
	case "", reasonFailed, reasonSkipped, reasonCancelled, reasonError, reasonLost:
	default:
		r.Reason = redacted
	}
	return r, nil
}
