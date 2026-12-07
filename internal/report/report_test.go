package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/SuperMarioYL/weightcanary/internal/state"
)

func fixture(t *testing.T) *state.Snapshot {
	t.Helper()
	now := time.Now().UTC()
	files := func(pairs map[string]state.FileState) map[string]state.FileState { return pairs }
	return &state.Snapshot{
		Version:     state.SchemaVersion,
		GeneratedAt: now,
		Models: []state.AvailabilityRecord{{
			ModelID:   "zai-org/GLM-4.5",
			CheckedAt: now,
			HF: state.RegistryState{
				RepoID: "zai-org/GLM-4.5", Present: true, CommitSha: "abc1234def5678",
				Files: files(map[string]state.FileState{
					"config.json":             {Size: 1007, Present: true},
					"model-00001.safetensors": {Size: 3753953568, LfsSha256: "c3ec0ed8", Present: true},
				}),
				CheckedAt: now,
			},
			Mirrors: map[string]state.RegistryState{
				"modelscope": {
					RepoID: "ZhipuAI/GLM-4.5", Present: true,
					Files: files(map[string]state.FileState{
						"config.json":             {Size: 1007, Present: true},
						"model-00001.safetensors": {Size: 3753953568, LfsSha256: "c3ec0ed8", Present: true},
					}),
					CheckedAt: now,
				},
				"gitee": {
					RepoID: "hf-models/GLM-4.5", Present: true,
					Files: files(map[string]state.FileState{
						"config.json": {Size: 1007, Present: true},
					}),
					CheckedAt: now,
				},
			},
		}},
	}
}

// flatten collapses whitespace so assertions survive tabwriter column padding.
func flatten(out string) string {
	return strings.Join(strings.Fields(out), " ")
}

func TestRenderInSyncAndDivergent(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, fixture(t), false); err != nil {
		t.Fatal(err)
	}
	out := flatten(buf.String())
	for _, want := range []string{
		"zai-org/GLM-4.5",
		"huggingface ok 2 files 3.5 GiB commit abc1234",
		"modelscope ok 2 files 3.5 GiB in sync",
		"gitee ok 1 files 1007 B",
		"divergent: 1 missing (1 weights)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q:\n%s", want, buf.String())
		}
	}
}

func TestRenderErrorAndAbsent(t *testing.T) {
	snap := fixture(t)
	snap.Models[0].Mirrors["modelscope"] = state.RegistryState{
		RepoID: "ZhipuAI/GLM-4.5", Error: "modelscope: context deadline exceeded",
	}
	snap.Models[0].Mirrors["gitee"] = state.RegistryState{RepoID: "hf-models/GLM-4.5"}
	snap.Models[0].HF = state.RegistryState{RepoID: "zai-org/GLM-4.5"}

	var buf bytes.Buffer
	if err := Render(&buf, snap, false); err != nil {
		t.Fatal(err)
	}
	out := flatten(buf.String())
	for _, want := range []string{
		"huggingface absent 0 files 0 B repo missing or private",
		"modelscope error 0 files 0 B modelscope: context deadline exceeded",
		"gitee absent 0 files 0 B repo missing or private",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q:\n%s", want, buf.String())
		}
	}
}

func TestRenderFilesFlag(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, fixture(t), true); err != nil {
		t.Fatal(err)
	}
	out := flatten(buf.String())
	for _, want := range []string{
		"huggingface: 2 files",
		"model-00001.safetensors 3.5 GiB c3ec0ed8",
		"config.json 1007 B",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q:\n%s", want, buf.String())
		}
	}
}

// A Gitee listing whose LFS pointer decode was blocked by the rate limiter
// leaves each weight file at its ~134-byte pointer size and marks the listing
// Partial. The size difference is a file the poller could not read, not a
// drifted one — the README promises exactly this ("marked partial and labeled
// as such in the report — never presented as a verified comparison"). Counting
// it as a content change turns a transient mirror hiccup into a drift alarm.
func TestRenderPartialMirrorIsNotDivergence(t *testing.T) {
	snap := fixture(t)
	snap.Models[0].Mirrors["gitee"] = state.RegistryState{
		RepoID: "hf-models/GLM-4.5", Present: true, Partial: true,
		Files: map[string]state.FileState{
			"config.json":             {Size: 1007, Present: true},
			"model-00001.safetensors": {Size: 135, Present: true}, // pointer blob, undecoded
		},
		CheckedAt: time.Now().UTC(),
	}

	var buf bytes.Buffer
	if err := Render(&buf, snap, false); err != nil {
		t.Fatal(err)
	}
	out := flatten(buf.String())
	if strings.Contains(out, "divergent") || strings.Contains(out, "1 changed") {
		t.Fatalf("partial listing reported as content divergence:\n%s", buf.String())
	}
	for _, want := range []string{"unverified", "partial listing"} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q for a partial mirror:\n%s", want, buf.String())
		}
	}

	// Presence is still real in a partial listing: a weight absent from the
	// tree stays divergence, and the listing is labeled partial.
	snap.Models[0].Mirrors["gitee"] = state.RegistryState{
		RepoID: "hf-models/GLM-4.5", Present: true, Partial: true,
		Files: map[string]state.FileState{
			"config.json":             {Size: 1007, Present: true},
			"model-00002.safetensors": {Size: 135, Present: true},
		},
		CheckedAt: time.Now().UTC(),
	}
	buf.Reset()
	if err := Render(&buf, snap, false); err != nil {
		t.Fatal(err)
	}
	out = flatten(buf.String())
	if !strings.Contains(out, "divergent: 1 missing (1 weights)") {
		t.Fatalf("missing weight not reported as divergence:\n%s", buf.String())
	}
	if !strings.Contains(out, "partial listing") {
		t.Fatalf("partial listing not labeled:\n%s", buf.String())
	}
}

func TestCompareMirror(t *testing.T) {
	hf := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":   {Size: 100, Present: true},
		"a.safetensors": {Size: 10, LfsSha256: "aaa", Present: true},
		"b.safetensors": {Size: 20, LfsSha256: "bbb", Present: true},
	}}
	synced := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":    {Size: 100, Present: true},
		"a.safetensors":  {Size: 10, LfsSha256: "aaa", Present: true},
		"b.safetensors":  {Size: 20, LfsSha256: "bbb", Present: true},
		"mirror-only.md": {Size: 5, Present: true},
	}}
	s := CompareMirror(hf, synced)
	if !s.InSync() || s.Extra != 1 {
		t.Fatalf("in-sync mirror misjudged: %+v", s)
	}

	diverged := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":   {Size: 999, Present: true},                  // changed
		"a.safetensors": {Size: 10, LfsSha256: "aaa", Present: true}, // same
	}}
	s = CompareMirror(hf, diverged)
	if s.InSync() || s.Missing != 1 || s.MissingWeights != 1 || s.Changed != 1 {
		t.Fatalf("divergence misjudged: %+v", s)
	}

	// Storage-plumbing differences are not divergence: a mirror may hold a
	// big plain file (tokenizer.json) as Git LFS while the source keeps it
	// as a git blob. Same size, sha only on one side → same content.
	plumbed := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":    {Size: 100, Present: true},
		"a.safetensors":  {Size: 10, LfsSha256: "aaa", Present: true},
		"b.safetensors":  {Size: 20, LfsSha256: "bbb", Present: true},
		"tokenizer.json": {Size: 7847578, LfsSha256: "stored-as-lfs", Present: true},
	}}
	src := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":    {Size: 100, Present: true},
		"a.safetensors":  {Size: 10, LfsSha256: "aaa", Present: true},
		"b.safetensors":  {Size: 20, LfsSha256: "bbb", Present: true},
		"tokenizer.json": {Size: 7847578, Present: true},
	}}
	if s := CompareMirror(src, plumbed); !s.InSync() {
		t.Fatalf("storage plumbing misjudged as divergence: %+v", s)
	}

	// Two different LFS hashes with equal size are a real divergence.
	swapped := state.RegistryState{Present: true, Files: map[string]state.FileState{
		"config.json":   {Size: 100, Present: true},
		"a.safetensors": {Size: 10, LfsSha256: "aaa", Present: true},
		"b.safetensors": {Size: 20, LfsSha256: "different-hash", Present: true},
	}}
	if s := CompareMirror(hf, swapped); s.InSync() || s.Changed != 1 {
		t.Fatalf("hash mismatch misjudged: %+v", s)
	}
}
