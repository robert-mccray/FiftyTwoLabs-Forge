package execution

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/policy"
)

const (
	requestVersion  = "forge.adapter-request/v1"
	responseVersion = "forge.adapter-response/v1"
)

var (
	runID  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	commit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// Source identifies what is verified. Kind is git-commit or template-sha256.
type Source struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Request is forge.adapter-request/v1.
type Request struct {
	Schema        string         `json:"schemaVersion"`
	RunID         string         `json:"runId"`
	Adapter       string         `json:"adapter"`
	Operation     string         `json:"operation"`
	Source        Source         `json:"sourceRevision"`
	TimeoutMS     int64          `json:"timeoutMs"`
	MaxOutput     int            `json:"maxOutputBytes"`
	Configuration map[string]any `json:"configuration"`
	Expected      []string       `json:"expectedMeasurements"`
}

type Measurement struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

func newRequest(a policy.Adapter, in Input) (Request, error) {
	if !runID.MatchString(in.RunID) {
		return Request{}, fmt.Errorf("%w: invalid run ID", policy.ErrDenied)
	}
	if !(in.Source.Kind == "git-commit" && commit.MatchString(in.Source.Value)) &&
		!(in.Source.Kind == "template-sha256" && digest.MatchString(in.Source.Value)) {
		return Request{}, fmt.Errorf("%w: invalid source revision", policy.ErrDenied)
	}
	if err := a.Check(in.Configuration, in.Files); err != nil {
		return Request{}, err
	}
	request := Request{
		Schema: requestVersion, RunID: in.RunID, Adapter: a.ID, Operation: a.Operation, Source: in.Source,
		TimeoutMS: a.Timeout.Milliseconds(), MaxOutput: a.MaxOutput, Configuration: in.Configuration,
	}
	if request.Configuration == nil {
		request.Configuration = map[string]any{}
	}
	for name := range a.Measurements {
		request.Expected = append(request.Expected, name)
	}
	slices.Sort(request.Expected)
	return request, nil
}

// Decode reads one contract object. It rejects duplicate, unknown and
// wrong-case names, null, empty strings and data after the object.
func Decode(data []byte, into any) error {
	var tree any
	if err := jsonv2.Unmarshal(data, &tree); err != nil {
		return errors.New("not a single well-formed JSON object")
	}
	if hasEmpty(tree) {
		return errors.New("null or empty value")
	}
	if err := jsonv2.Unmarshal(data, into, jsonv2.RejectUnknownMembers(true)); err != nil {
		return errors.New("unknown field or wrong type")
	}
	return nil
}

func hasEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return slices.ContainsFunc(v, hasEmpty)
	case map[string]any:
		for _, item := range v {
			if hasEmpty(item) {
				return true
			}
		}
	}
	return false
}

// ParseResponse validates forge.adapter-response/v1 against the request it must
// answer and the adapter's policy.
func ParseResponse(a policy.Adapter, run string, data []byte) (Result, error) {
	var r struct {
		Schema       string `json:"schemaVersion"`
		RunID        string `json:"runId"`
		Adapter      string `json:"adapter"`
		Outcome      string `json:"outcome"`
		Reason       string `json:"reasonCode"`
		Measurements map[string]struct {
			Value *float64 `json:"value"`
			Unit  string   `json:"unit"`
		} `json:"measurements"`
	}
	if err := Decode(data, &r); err != nil {
		return Result{}, err
	}
	if r.Schema != responseVersion || r.RunID != run || r.Adapter != a.ID {
		return Result{}, errors.New("response does not match its request")
	}
	result, ok := map[[2]string]Result{
		{"passed", ""}:                     {State: "succeeded", Outcome: "passed"},
		{"failed", "assertion_failed"}:     {State: "failed", Outcome: "failed"},
		{"skipped", "precondition_failed"}: {State: "failed", Outcome: "skipped"},
		{"error", "adapter_error"}:         {State: "failed", Outcome: "error"},
	}[[2]string{r.Outcome, r.Reason}]
	if !ok {
		return Result{}, errors.New("invalid outcome or reason")
	}
	result.Reason = r.Reason
	if r.Measurements != nil {
		if len(r.Measurements) == 0 || (r.Outcome != "passed" && r.Outcome != "failed") {
			return Result{}, errors.New("unexpected measurements")
		}
		result.Measurements = map[string]Measurement{}
	}
	for name, m := range r.Measurements {
		allowed, ok := a.Measurements[name]
		if !ok || m.Value == nil || m.Unit != allowed.Unit || *m.Value < allowed.Min || *m.Value > allowed.Max {
			return Result{}, errors.New("unapproved measurement")
		}
		result.Measurements[name] = Measurement{*m.Value, m.Unit}
	}
	if r.Outcome == "passed" && len(result.Measurements) != len(a.Measurements) {
		return Result{}, errors.New("a pass must report every expected measurement")
	}
	return result, nil
}
