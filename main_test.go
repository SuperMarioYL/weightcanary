package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestVersionLockstep keeps the hand-maintained version surfaces in lockstep:
// the VERSION file, the `version` constant behind `weightcanary --version`,
// web/site.json's product-version key and the version the recorded demo claims
// to have been produced by. One surface lagging the others is the recurring
// version-drift defect class (docs/demo-results.json sat on 0.1.0 through the
// v0.2.0 bump); this test fails the build when they disagree.
func TestVersionLockstep(t *testing.T) {
	want := version

	raw, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw)); got != want {
		t.Errorf("VERSION = %q, want %q (the --version constant) — bump all version surfaces together", got, want)
	}

	site, err := os.ReadFile("web/site.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Meta struct {
			SourceVersion string `json:"source_version"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(site, &doc); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimPrefix(doc.Meta.SourceVersion, "v"); got != want {
		t.Errorf("web/site.json source_version = %q, want %q — bump all version surfaces together", doc.Meta.SourceVersion, want)
	}

	demo, err := os.ReadFile("docs/demo-results.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		ImplementationVersion string `json:"implementation_version"`
	}
	if err := json.Unmarshal(demo, &recorded); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimPrefix(recorded.ImplementationVersion, "v"); got != want {
		t.Errorf("docs/demo-results.json implementation_version = %q, want %q — the recorded demo must name the build that produced it", recorded.ImplementationVersion, want)
	}
}
