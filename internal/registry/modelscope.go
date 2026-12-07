package registry

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/SuperMarioYL/weightcanary/internal/state"
)

// modelscopeNotFoundCode is the application code the files endpoint returns for
// a repo that does not exist (HTTP 200, Success=false, "record not found").
// Other codes — an unresolvable revision, an upstream 404, a throttled request —
// describe failures on a repo that exists and must not read as an absence.
const modelscopeNotFoundCode = 10010205001

// ModelScope snapshots repos on modelscope.cn. The files endpoint returns the
// whole recursive listing in one response; for LFS weights its per-file
// Sha256 matches the Hugging Face lfs.oid. A missing repo answers HTTP 200
// with Success=false rather than an HTTP error status.
type ModelScope struct {
	BaseURL string
	Client  *http.Client
}

func NewModelScope() *ModelScope {
	return &ModelScope{BaseURL: "https://modelscope.cn", Client: newHTTPClient()}
}

func (m *ModelScope) Name() string { return "modelscope" }

func (m *ModelScope) Snapshot(ctx context.Context, repoID string) (state.RegistryState, error) {
	st := state.RegistryState{RepoID: repoID, CheckedAt: time.Now().UTC()}

	var page struct {
		Code    int    `json:"Code"`
		Message string `json:"Message"`
		Success bool   `json:"Success"`
		Data    struct {
			Files []struct {
				Type   string `json:"Type"` // "blob" (file) or "tree" (dir)
				Path   string `json:"Path"`
				Size   int64  `json:"Size"`
				IsLFS  bool   `json:"IsLFS"`
				Sha256 string `json:"Sha256"`
			} `json:"Files"`
		} `json:"Data"`
	}
	url := m.BaseURL + "/api/v1/models/" + repoID + "/repo/files?Revision=master&Root=&Recursive=true"
	_, code, err := getJSON(ctx, m.Client, url, "", &page)
	if err != nil {
		return st, fmt.Errorf("modelscope: %w", err)
	}
	if code != http.StatusOK {
		return st, fmt.Errorf("modelscope: unexpected HTTP %d fetching %s", code, repoID)
	}
	if !page.Success || page.Code != 200 {
		if page.Code == modelscopeNotFoundCode {
			// The one envelope that means "this repo is not there".
			return st, nil
		}
		// Any other application error — a bad revision, an upstream 404, a
		// throttled request — is a poll failure, not an absence: reading it as
		// absent would report a mirror that is plainly present as a takedown.
		return st, fmt.Errorf("modelscope: application error %d fetching %s: %s", page.Code, repoID, page.Message)
	}

	st.Present = true
	st.Files = make(map[string]state.FileState, len(page.Data.Files))
	for _, e := range page.Data.Files {
		if e.Type != "blob" {
			continue
		}
		fs := state.FileState{Size: e.Size, Present: true}
		// Only LFS weights carry a sha256 comparable across registries; for
		// plain files the field is a git blob hash convention, so size is the
		// honest comparison signal there.
		if e.IsLFS {
			fs.LfsSha256 = e.Sha256
		}
		st.Files[e.Path] = fs
	}
	return st, nil
}
