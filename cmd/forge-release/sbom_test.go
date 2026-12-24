package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
)

func TestSBOM(t *testing.T) {
	committed := time.Date(2026, 12, 24, 1, 2, 3, 0, time.FixedZone("", -6*60*60))
	generate := func(binary string) []byte {
		t.Helper()
		raw, err := sbom(target{"linux", "arm64"}, "abc123", committed, "forge", []byte(binary))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := generate("binary")
	if !bytes.Equal(raw, generate("binary")) {
		t.Error("the same input gave different bytes")
	}
	var got, other spdxDocument
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(generate("changed"), &other); err != nil {
		t.Fatal(err)
	}
	if got.Namespace == other.Namespace {
		t.Error("different binaries share a document namespace")
	}
	if got.Creation.Created != "2026-12-24T07:02:03Z" {
		t.Errorf("created %s, want the commit time in UTC", got.Creation.Created)
	}
	if want := fmt.Sprintf("%x", sha256.Sum256([]byte("binary"))); got.Files[0].Checksums[1].Value != want {
		t.Errorf("binary SHA-256 is %s, want %s", got.Files[0].Checksums[1].Value, want)
	}
	if len(got.Packages) != 3 || got.Packages[0].Version != version || got.Packages[1].Version != "1.27.5" || got.Packages[2].Version != "17.0.0" {
		t.Errorf("packages: %+v", got.Packages)
	}
	raw, err := sbom(target{"windows", "amd64"}, "abc123", committed, "forge.exe", []byte("binary"))
	if err != nil {
		t.Fatal(err)
	}
	var windows spdxDocument
	if err := json.Unmarshal(raw, &windows); err != nil {
		t.Fatal(err)
	}
	if len(windows.Packages) != 4 || windows.Packages[3].Name != "Unicode CLDR windowsZones" {
		t.Errorf("windows packages: %+v", windows.Packages)
	}
}

func TestSBOMMatchesSPDXSchema(t *testing.T) {
	raw, err := os.ReadFile("testdata/spdx-2.3.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	document := func(target target) map[string]any {
		t.Helper()
		raw, err := sbom(target, "abc123", time.Unix(0, 0), "forge", []byte("binary"))
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	for _, target := range targets {
		if err := resolved.Validate(document(target)); err != nil {
			t.Errorf("%s/%s: %v", target.os, target.arch, err)
		}
	}
	first := func(value map[string]any, list string) map[string]any {
		return value[list].([]any)[0].(map[string]any)
	}
	for name, change := range map[string]func(map[string]any){
		"missing creation":     func(v map[string]any) { delete(v, "creationInfo") },
		"unknown field":        func(v map[string]any) { v["extra"] = true },
		"unknown relationship": func(v map[string]any) { first(v, "relationships")["relationshipType"] = "USES" },
		"unknown purpose":      func(v map[string]any) { first(v, "packages")["primaryPackagePurpose"] = "TOOL" },
		"file without a hash":  func(v map[string]any) { delete(first(v, "files"), "checksums") },
	} {
		value := document(targets[0])
		change(value)
		if err := resolved.Validate(value); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
