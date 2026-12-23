package evidence

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
)

const id = "0123456789abcdef0123456789abcdef"

var (
	start  = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	finish = start.Add(time.Second)
	hash   = strings.Repeat("a", 64)
	pass   = execution.Result{State: "succeeded", Outcome: "passed", Measurements: map[string]execution.Measurement{
		"requests": {Value: 20, Unit: "count"}, "p95_ms": {Value: 5.3, Unit: "ms"}, "requests_per_second": {Value: 950.5, Unit: "requests_per_second"},
	}}
)

func running(t *testing.T) Record {
	t.Helper()
	r, err := Start(id, "sample-api", start)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFinish(t *testing.T) {
	for _, tc := range []struct {
		result execution.Result
		reason string
	}{
		{pass, ""},
		{execution.Result{State: "failed", Outcome: "failed", Reason: "assertion_failed"}, reasonFailed},
		{execution.Result{State: "failed", Outcome: "skipped", Reason: "precondition_failed"}, reasonSkipped},
		{execution.Result{State: "failed", Outcome: "error", Reason: "timeout"}, reasonError},
		{execution.Result{State: "cancelled", Outcome: "error", Reason: "cancelled"}, reasonCancelled},
	} {
		r, err := running(t).Finish(tc.result, hash, finish)
		if err != nil || r.Reason != tc.reason || r.State != tc.result.State || r.Outcome != tc.result.Outcome {
			t.Errorf("%+v: got %+v, %v", tc.result, r, err)
		}
		if _, err := r.Finish(pass, hash, finish); err == nil {
			t.Errorf("%s/%s could be finished twice", r.State, r.Outcome)
		}
	}
	for name, result := range map[string]execution.Result{
		"no result":            {},
		"contradictory pair":   {State: "failed", Outcome: "passed", Measurements: pass.Measurements},
		"pass without numbers": {State: "succeeded", Outcome: "passed"},
		"still running":        {State: "running", Outcome: "pending"},
	} {
		if r, err := running(t).Finish(result, hash, finish); err == nil {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
	if _, err := running(t).Finish(pass, "", finish); err == nil {
		t.Error("pass without a digest accepted")
	}
	if _, err := running(t).Finish(pass, hash, start.Add(-time.Second)); err == nil {
		t.Error("finish before start accepted")
	}
}

func TestRecover(t *testing.T) {
	for fingerprint, outcome := range map[string]string{hash: "error", "": "skipped"} {
		r, err := running(t).Recover(fingerprint, finish)
		if err != nil || r.State != "failed" || r.Outcome != outcome || r.Metrics != nil || r.Reason == "" {
			t.Errorf("got %+v, %v; want failed/%s", r, err, outcome)
		}
		if clean, err := r.Redact(); err != nil || clean.Reason != r.Reason {
			t.Errorf("export changed the reason to %q: %v", clean.Reason, err)
		}
		if _, err := r.Recover(fingerprint, finish); err == nil {
			t.Error("finished run was recovered")
		}
		if _, err := running(t).Recover(fingerprint, start.Add(-time.Second)); err == nil {
			t.Error("clock before the start accepted")
		}
	}
}

func TestDecodeRejectsWhatASchemaCannot(t *testing.T) {
	r, err := running(t).Finish(pass, hash, finish)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	good := string(raw)
	if _, err := Decode(raw); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"duplicate key":       strings.Replace(good, `"state":`, `"state":"failed","state":`, 1),
		"trailing data":       good + good,
		"impossible date":     strings.Replace(good, "2026-01-02T03:04:05", "2026-02-30T03:04:05", 1),
		"finish before start": strings.Replace(good, "2026-01-02T03:04:06", "2026-01-02T03:04:04", 1),
		"oversized":           good + strings.Repeat(" ", maxRecord),
	} {
		if bad == good {
			t.Fatalf("%s: test did not change the record", name)
		}
		if _, err := Decode([]byte(bad)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRedact(t *testing.T) {
	if _, err := running(t).Redact(); err == nil {
		t.Error("unfinished evidence exported")
	}
	r, err := running(t).Finish(execution.Result{State: "failed", Outcome: "error", Reason: "timeout"}, hash, finish)
	if err != nil {
		t.Fatal(err)
	}
	clean, err := r.Redact()
	if err != nil || clean.Service != redacted || clean.Reason != reasonError || clean.Scope != Scope || r.Service != "sample-api" {
		t.Errorf("unexpected export: %+v, %v", clean, err)
	}
	r.Reason, r.Scope = `C:\Users\someone\token`, "/home/someone/project"
	clean, err = r.Redact()
	if err != nil || clean.Reason != redacted || clean.Scope != redacted {
		t.Errorf("free text was exported: %+v, %v", clean, err)
	}
	if err := clean.Validate(); err != nil {
		t.Error(err)
	}
}
