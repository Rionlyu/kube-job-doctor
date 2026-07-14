# Changelog

All notable changes to Job Doctor will be documented here. The format follows
Keep a Changelog and the project intends to use Semantic Versioning.

## [Unreleased]

### Changed

- Adopted the pre-release project identity **Job Doctor**, including the
  `job-doctor` CLI, `kubectl-job-doctor` plugin binary,
  `github.com/Rionlyu/kube-job-doctor` module, `$job-doctor` repository skill,
  and `jobdoctor.dev/v1alpha1` public document API.

### Added

- Read-only live diagnosis for `batch/v1` Jobs and Kueue v1beta2 Workloads.
- UID-verified Job, Workload, Pod, queue, flavor, admission-check, and Event
  collection into an explicit sanitized allowlist.
- Deterministic lifecycle rules, evidence/confidence semantics, text output,
  and `jobdoctor.dev/v1alpha1` JSON output.
- Strict canonical offline snapshots with SHA-256 integrity verification and
  optional Event-message redaction.
- `explain`, `snapshot`, `version`, and shell-completion commands plus kubectl
  plugin naming.
- Draft 2020-12 schemas, six synthetic acceptance scenarios, golden tests,
  fuzz targets, benchmarks, and an optional pinned Kind E2E harness.
- Architecture, privacy, compatibility, troubleshooting, contribution, agent,
  governance, CI, and release-preparation documentation.

### Security

- Upgraded `golang.org/x/net` to v0.55.0 to address reachable
  `GO-2026-5026`; the pinned govulncheck pass reports no known reachable
  vulnerabilities.
- Kept case-insensitive message matching on original byte offsets so untrusted
  Unicode Event and condition text cannot produce an out-of-range slice.
