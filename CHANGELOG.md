# Changelog

All notable changes to WeightCanary are documented here, newest first.
Releases are tagged `vX.Y.Z` on GitHub Releases.

## [v0.3.0] - 2026-12-08

Quiet correctness release — no new features. Four fixes so the ledger and the
report stop making claims the poller cannot support.

### Fixed

- **Report: a partial listing is no longer read as content divergence.** A
  Gitee mirror whose LFS pointer decode was cut short by rate limiting keeps
  each undecoded weight at its ~134-byte pointer size, and the report counted
  that size mismatch as `divergent: N changed` — a drift alarm for files the
  poller never read, and the exact opposite of what the README promises. Such
  rows now read `unverified: N unverified (content unread)` with the partial
  label; a file actually absent from the tree still reports as divergence,
  because presence comes from the tree listing that rate limiting does not
  truncate.
- **ModelScope: an application error is an error row, not an absent repo.**
  Every non-success envelope used to be recorded as `absent — repo missing or
  private`, so an unresolvable revision or an upstream 404 on a repo that
  plainly exists looked like a mirror takedown. Only the API's own
  record-not-found code (`10010205001`) means absent now; anything else
  surfaces as an error row naming the code and message.
- **Gitee: the tree is read at the recorded commit sha.** The file listing was
  fetched by branch name while the same snapshot stored the branch head's
  commit sha, so a push landing between the two calls recorded sha A beside
  B's files — an audit row that never existed. The tree request now uses the
  commit sha, matching what the Hugging Face poller already did.
- **models.yaml: a misspelled key fails the load.** Unknown keys were silently
  dropped, so `mirror:` (for `mirrors:`) loaded without complaint and the
  model was watched on Hugging Face only, with no mirror row to hint at the
  coverage loss. The watchlist is now decoded with unknown-field checking.

### Added

- The version lockstep test also pins `docs/demo-results.json`, whose
  `implementation_version` had been stale since v0.1.0.

## [v0.2.0] - 2026-10-31

Quiet correctness release — no new features, three fixes against the central
promise that the ledger records what is really there.

### Fixed

- **Hugging Face: follow tree pagination.** The `/tree` API pages at 1000
  entries and advertises the next page with a `Link: …; rel="next"` header;
  the poller read only page 1, so a repo with more entries was recorded
  silently truncated — marked `ok`, no partial flag, and every file beyond
  page 1 counted as missing from any mirror. The cursor is now followed until
  the listing ends (verified live: `facebook/mms-1b-all` went from a silent
  999-file snapshot to the full multi-page listing).
- **Gitee: a rejected access token is an error, not an absence.** HTTP 401 on
  the repo lookup (what Gitee answers when `GITEE_TOKEN` is stale — a public
  repo answers 200 anonymously) used to render every watched repo as
  `absent — repo missing or private`, a phantom takedown for the whole
  watchlist. It now surfaces as an error row naming `GITEE_TOKEN`; 404 alone
  still means absent.

### Added

- Version lockstep test pinning `VERSION`, the `weightcanary --version`
  constant and `web/site.json` `meta.source_version` together, plus this
  changelog.

## [v0.1.0] - 2026-09-21

### Added

- First release: Hugging Face / ModelScope / Gitee snapshot pollers
  (per-file presence, size, LFS sha256), the commit-friendly `state.json`
  ledger, the `watch` / `report` CLI, and the scheduled GitHub Action that
  keeps the ledger fresh.

[v0.3.0]: https://github.com/SuperMarioYL/weightcanary/releases/tag/v0.3.0
[v0.2.0]: https://github.com/SuperMarioYL/weightcanary/releases/tag/v0.2.0
[v0.1.0]: https://github.com/SuperMarioYL/weightcanary/releases/tag/v0.1.0
