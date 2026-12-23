package contracts

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/evidence"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/policy"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/scaffold"
)

const fixtureRun = "0123456789abcdef0123456789abcdef"

func conforms(t *testing.T, name string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	schema := compile(t, readFile(t, filepath.Join(schemaDir, name+".schema.json")), nil)
	if err := schema.Validate(decode(t, raw)); err != nil {
		t.Errorf("%s: %v\n%s", name, err, raw)
	}
}

// The Go readers must accept and reject the same documents as the schemas.
func TestRuntimeReadersAgreeWithSchemas(t *testing.T) {
	adapter, err := policy.Lookup("sample-http@1")
	if err != nil {
		t.Fatal(err)
	}
	readers := map[string]func([]byte) error{
		"adapter-response-v1": func(data []byte) error {
			_, err := execution.ParseResponse(adapter, fixtureRun, data)
			return err
		},
		"evidence-v1": func(data []byte) error {
			record, err := evidence.Decode(data)
			if err != nil {
				return err
			}
			again, err := json.Marshal(record)
			if err == nil && !reflect.DeepEqual(decode(t, again), decode(t, data)) {
				t.Errorf("record changed when read and written:\n%s\n%s", data, again)
			}
			return err
		},
	}
	checked := 0
	for _, f := range fixtures(t) {
		if read := readers[f.Schema]; read != nil {
			checked++
			if err := read(readFile(t, filepath.Join(fixtureDir, f.File))); (err == nil) != f.Valid {
				t.Errorf("%s: valid=%v but reader returned %v", f.File, f.Valid, err)
			}
		}
	}
	for _, c := range edgeCases(t) {
		if read := readers[c.Schema]; read != nil {
			checked++
			raw, err := json.Marshal(c.apply(t))
			if err != nil {
				t.Fatal(err)
			}
			if read(raw) == nil {
				t.Errorf("%s/%s accepted %v: %s", c.Schema, c.Base, c.Path, c.Reason)
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d documents were checked", checked)
	}
}

// Runs the approved adapter for real and checks everything it produces.
func TestSampleAdapterEndToEnd(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sample")
	if err := scaffold.Init(root, "sample-api", "sample-team"); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := scaffold.Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	in := execution.Input{
		RunID: fixtureRun, Adapter: "sample-http@1", Source: execution.Source{Kind: "template-sha256", Value: fingerprint},
		Files: map[string][]byte{"app.py": scaffold.Source("app.py"), "test_app.py": scaffold.Source("test_app.py")},
	}
	request, err := execution.NewRequest(in)
	if err != nil {
		t.Fatal(err)
	}
	conforms(t, "adapter-request-v1", request)

	verify := func(state, outcome, reason string) {
		t.Helper()
		record, err := evidence.Start(in.RunID, "sample-api", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		conforms(t, "evidence-v1", record)
		result, err := execution.Run(context.Background(), in)
		if err != nil || result.State != state || result.Outcome != outcome || result.Reason != reason {
			t.Fatalf("got %+v, %v; want %s/%s %s", result, err, state, outcome, reason)
		}
		if record, err = record.Finish(result, fingerprint, time.Now()); err != nil {
			t.Fatal(err)
		}
		conforms(t, "evidence-v1", record)
		if record, err = record.Redact(); err != nil {
			t.Fatal(err)
		}
		conforms(t, "evidence-v1", record)
	}
	verify("succeeded", "passed", "")
	in.Files["test_app.py"] = []byte("def verify():\n    print('not part of the contract')\n    assert False\n")
	verify("failed", "failed", "assertion_failed")
	in.Files["test_app.py"] = []byte("def verify():\n    raise RuntimeError('private detail')\n")
	verify("failed", "error", "adapter_error")
}
