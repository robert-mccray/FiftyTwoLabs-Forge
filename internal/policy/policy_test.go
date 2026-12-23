package policy

import (
	"errors"
	"strings"
	"testing"
)

func TestLookupIsExact(t *testing.T) {
	if _, err := Lookup("sample-http@1"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "sample-http", "sample-http@2", "Sample-HTTP@1", "sample-http@1 ", "../sample-http@1", "sh"} {
		if _, err := Lookup(id); !errors.Is(err, ErrDenied) {
			t.Errorf("%q was not denied: %v", id, err)
		}
	}
}

func TestCheckAllowsOnlyDefinedOptionsAndFiles(t *testing.T) {
	a := Adapter{ID: "test@1", Files: []string{"a.py"}, Options: map[string]Option{
		"mode": {Tokens: []string{"fast", "full"}}, "count": {Min: 1, Max: 20},
	}}
	files := map[string][]byte{"a.py": nil}
	for _, options := range []map[string]any{nil, {"mode": "fast"}, {"count": 1}, {"mode": "full", "count": 20}} {
		if err := a.Check(options, files); err != nil {
			t.Errorf("%v: %v", options, err)
		}
	}
	const secret = "tokenlikesecret123"
	for _, options := range []map[string]any{
		{"mode": secret}, {secret: "fast"}, {"mode": 1}, {"count": 0}, {"count": 21}, {"count": "1"},
		{"count": 1.0}, {"count": true}, {"mode": nil}, {"mode": []any{"fast"}},
	} {
		err := a.Check(options, files)
		if !errors.Is(err, ErrDenied) {
			t.Errorf("%v was not denied: %v", options, err)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("error repeats the rejected value: %v", err)
		}
	}
	for _, files := range []map[string][]byte{nil, {"b.py": nil}, {"../a.py": nil}, {"a.py": nil, "b.py": nil}} {
		if err := a.Check(nil, files); !errors.Is(err, ErrDenied) {
			t.Errorf("files %v were not denied: %v", files, err)
		}
	}
}

// A caller must not be able to change the policy through what Lookup returns.
func TestApprovedPolicyCannotBeChanged(t *testing.T) {
	got, err := Lookup("sample-http@1")
	if err != nil {
		t.Fatal(err)
	}
	got.Files[0] = "other.py"
	got.Measurements["requests"] = Measurement{Unit: "count", Max: 1e9}
	got.Measurements["extra"] = Measurement{}
	fresh, err := Lookup("sample-http@1")
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Files[0] != "app.py" || len(fresh.Measurements) != 3 || fresh.Measurements["requests"].Max != 20 {
		t.Errorf("policy was changed: %+v %+v", fresh.Files, fresh.Measurements)
	}
	if err := fresh.Check(nil, map[string][]byte{"app.py": nil, "test_app.py": nil}); err != nil {
		t.Error(err)
	}
}

// Bounds must stay within what the request and response contracts allow.
func TestApprovedAdaptersFitTheContract(t *testing.T) {
	for _, a := range approved() {
		if a.Operation != "verify" || a.Script == "" || a.Timeout.Milliseconds() < 100 || a.Timeout.Minutes() > 5 ||
			a.MaxOutput < 1024 || a.MaxOutput > 1<<20 || len(a.Options) > 16 || len(a.Measurements) == 0 || len(a.Measurements) > 32 {
			t.Errorf("%s is outside the contract limits", a.ID)
		}
	}
}
