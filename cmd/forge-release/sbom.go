package main

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const sbomName = "SBOM.spdx.json"

type spdxDocument struct {
	Version       string             `json:"spdxVersion"`
	License       string             `json:"dataLicense"`
	ID            string             `json:"SPDXID"`
	Name          string             `json:"name"`
	Namespace     string             `json:"documentNamespace"`
	Comment       string             `json:"comment"`
	Creation      spdxCreation       `json:"creationInfo"`
	Packages      []spdxPackage      `json:"packages"`
	Files         []spdxFile         `json:"files"`
	Relationships []spdxRelationship `json:"relationships"`
}

type spdxCreation struct {
	Created  string   `json:"created"`
	Creators []string `json:"creators"`
}

type spdxPackage struct {
	Name             string            `json:"name"`
	ID               string            `json:"SPDXID"`
	Version          string            `json:"versionInfo,omitempty"`
	Download         string            `json:"downloadLocation"`
	FilesAnalyzed    bool              `json:"filesAnalyzed"`
	LicenseConcluded string            `json:"licenseConcluded"`
	LicenseDeclared  string            `json:"licenseDeclared"`
	LicenseComments  string            `json:"licenseComments,omitempty"`
	Copyright        string            `json:"copyrightText"`
	Purpose          string            `json:"primaryPackagePurpose"`
	References       []spdxExternalRef `json:"externalRefs,omitempty"`
}

type spdxExternalRef struct {
	Category string `json:"referenceCategory"`
	Type     string `json:"referenceType"`
	Locator  string `json:"referenceLocator"`
}

type spdxFile struct {
	Name             string         `json:"fileName"`
	ID               string         `json:"SPDXID"`
	Types            []string       `json:"fileTypes"`
	Checksums        []spdxChecksum `json:"checksums"`
	LicenseConcluded string         `json:"licenseConcluded"`
	Copyright        string         `json:"copyrightText"`
}

type spdxChecksum struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"checksumValue"`
}

type spdxRelationship struct {
	Element string `json:"spdxElementId"`
	Type    string `json:"relationshipType"`
	Related string `json:"relatedSpdxElement"`
}

// sbom describes one binary as SPDX 2.3. It depends only on its arguments, so a
// rebuild of the same commit gives the same bytes. checkBinary has already refused
// a binary with third-party modules, which leaves Forge, the Go standard library and
// the Unicode data inside that library.
func sbom(t target, revision string, committed time.Time, bin string, binary []byte) ([]byte, error) {
	sum := sha256.Sum256(binary)
	goVersion := strings.TrimPrefix(toolchain, "go")
	const repository = "https://github.com/robert-mccray/FiftyTwoLabs-Forge"
	document := spdxDocument{
		Version: "SPDX-2.3", License: "CC0-1.0", ID: "SPDXRef-DOCUMENT",
		Name:      fmt.Sprintf("forge-%s-%s", t.os, t.arch),
		Namespace: fmt.Sprintf("%s/spdx/%s/%s-%s-%x", repository, revision, t.os, t.arch, sum),
		Comment:   "Covers the code in the binary. Python 3.10+ with SQLite, and optionally kubectl, are installed separately and are not part of this archive.",
		Creation:  spdxCreation{Created: committed.UTC().Format("2006-01-02T15:04:05Z"), Creators: []string{"Tool: forge-release"}},
		Packages: []spdxPackage{
			{
				Name: "FiftyTwoLabs-Forge", ID: "SPDXRef-Package-forge", Version: version,
				Download:         "git+" + repository + "@" + revision,
				LicenseConcluded: "NOASSERTION", LicenseDeclared: "Apache-2.0", Copyright: "NOASSERTION", Purpose: "APPLICATION",
				References: []spdxExternalRef{{"PACKAGE-MANAGER", "purl", "pkg:golang/github.com/robert-mccray/fiftytwolabs-forge@" + revision}},
			},
			{
				Name: "stdlib", ID: "SPDXRef-Package-go-stdlib", Version: goVersion,
				Download:         "https://go.dev/dl/" + toolchain + ".src.tar.gz",
				LicenseConcluded: "NOASSERTION", LicenseDeclared: "BSD-3-Clause",
				LicenseComments: "Some source files carry further notices; see docs/licenses/go-stdlib-notices.txt.",
				Copyright:       "NOASSERTION", Purpose: "LIBRARY",
				References: []spdxExternalRef{{"PACKAGE-MANAGER", "purl", "pkg:golang/stdlib@" + goVersion}},
			},
		},
		Files: []spdxFile{{
			Name: "./" + bin, ID: "SPDXRef-File-binary", Types: []string{"BINARY"},
			// SPDX 2.3 requires SHA-1 for every file. SHA-256 is the one to rely on.
			Checksums:        []spdxChecksum{{"SHA1", fmt.Sprintf("%x", sha1.Sum(binary))}, {"SHA256", fmt.Sprintf("%x", sum)}},
			LicenseConcluded: "NOASSERTION", Copyright: "NOASSERTION",
		}},
		Relationships: []spdxRelationship{
			{"SPDXRef-DOCUMENT", "DESCRIBES", "SPDXRef-Package-forge"},
			{"SPDXRef-File-binary", "GENERATED_FROM", "SPDXRef-Package-forge"},
			{"SPDXRef-File-binary", "STATIC_LINK", "SPDXRef-Package-go-stdlib"},
		},
	}
	// unicode.Version is right for the binary, because build requires the pinned toolchain.
	document.addData("unicode", "Unicode Character Database", unicode.Version, "https://www.unicode.org/Public/"+unicode.Version+"/ucd/")
	if t.os == "windows" {
		// The Go source names no version for its time zone names.
		document.addData("cldr", "Unicode CLDR windowsZones", "", "NOASSERTION")
	}
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// addData lists Unicode data that the Go standard library contains.
func (d *spdxDocument) addData(id, name, version, download string) {
	id = "SPDXRef-Package-" + id
	d.Packages = append(d.Packages, spdxPackage{
		Name: name, ID: id, Version: version, Download: download,
		LicenseConcluded: "NOASSERTION", LicenseDeclared: "Unicode-3.0",
		LicenseComments: "See docs/licenses/unicode-LICENSE-V3.txt.",
		Copyright:       "NOASSERTION", Purpose: "OTHER",
	})
	d.Relationships = append(d.Relationships, spdxRelationship{"SPDXRef-Package-go-stdlib", "CONTAINS", id})
}
