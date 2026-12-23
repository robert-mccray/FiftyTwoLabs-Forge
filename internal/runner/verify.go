package runner

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"
)

type Metrics struct {
	Requests int     `json:"requests"`
	P95      float64 `json:"p95_ms"`
	Rate     float64 `json:"requests_per_second"`
}

// Both sources come from compiled-in assets, never from a registered repository.
func Verify(ctx context.Context, app, tests []byte) (Metrics, error) {
	script := `import json, sys, types
request = json.load(sys.stdin)
module = types.ModuleType("app")
sys.modules["app"] = module
exec(compile(request["app"], "approved_app", "exec"), module.__dict__)
test = types.ModuleType("fixture")
exec(compile(request["tests"], "approved_fixture", "exec"), test.__dict__)
try:
    print(json.dumps({"outcome":"passed","metrics":test.verify()}, allow_nan=False))
except AssertionError:
    print(json.dumps({"outcome":"failed"}))
`
	input, err := json.Marshal(map[string]string{"app": string(app), "tests": string(tests)})
	if err != nil {
		return Metrics{}, err
	}
	out, err := Run(ctx, script, input, 30*time.Second)
	if err != nil {
		return Metrics{}, err
	}
	var result struct {
		Outcome string  `json:"outcome"`
		Metrics Metrics `json:"metrics"`
	}
	if err := json.Unmarshal(out, &result); err != nil {
		return Metrics{}, err
	}
	if result.Outcome == "failed" {
		return Metrics{}, ErrAssertion
	}
	m := result.Metrics
	if result.Outcome != "passed" || m.Requests != 20 || m.P95 <= 0 || m.Rate <= 0 || math.IsNaN(m.P95) || math.IsNaN(m.Rate) {
		return Metrics{}, errors.New("invalid adapter result")
	}
	return m, nil
}

var ErrAssertion = errors.New("fixture assertion failed")
