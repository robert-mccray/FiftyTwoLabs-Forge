package main

import (
	"crypto/sha256"
	"fmt"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/scaffold"
)

// templateFingerprint is the digest scaffold.Fingerprint returns for an
// unchanged project. It reads only the embedded template.
func templateFingerprint() string {
	hash := sha256.New()
	for _, name := range []string{"app.py", "test_app.py", "Dockerfile"} {
		fmt.Fprintf(hash, "%s\x00", name)
		hash.Write(scaffold.Source(name))
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}
