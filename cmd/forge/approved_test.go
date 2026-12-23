package main

import (
	"path/filepath"
	"testing"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/scaffold"
)

func TestTemplateFingerprintMatchesANewProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sample")
	if err := scaffold.Init(root, "sample-api", "sample-team"); err != nil {
		t.Fatal(err)
	}
	if got, err := scaffold.Fingerprint(root); err != nil || got != templateFingerprint() {
		t.Errorf("project %s, template %s: %v", got, templateFingerprint(), err)
	}
}
