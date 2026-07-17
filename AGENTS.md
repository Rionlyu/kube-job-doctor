# Job Doctor repository instructions

These instructions apply to the entire repository.

## Product identity

Job Doctor is a read-only, evidence-backed diagnostic CLI for Kubernetes batch workloads.

Its initial supported path is:

```text
batch/v1 Job
  → Kueue Workload
  → LocalQueue
  → ClusterQueue
  → ResourceFlavor / AdmissionCheck state
  → Job controller handoff
  → Pods and Kubernetes Events
```

The primary question is:

> Why has this Kubernetes Job or Kueue Workload not started?

Job Doctor must report what it can prove from collected evidence, distinguish structured facts from message-derived interpretations and inferences, and explicitly say when the answer is unknown.

Job Doctor is not:

- a scheduler;
- a replacement for Kueue or kube-scheduler;
- an admission controller;
- an auto-remediation agent;
- an ETA predictor;
- a general-purpose Kubernetes dashboard;
- a production-readiness claim;
- an LLM in the diagnosis path.

## Non-negotiable safety and trust rules

1. Runtime cluster access is read-only.
2. Never create, update, patch, delete, approve, evict, exec into, attach to, port-forward to, or restart Kubernetes resources.
3. Never read Kubernetes Secrets.
4. Never collect Pod logs in v0.1.
5. Never collect environment variables, commands, arguments, Secret references, ConfigMap contents, service-account tokens, API-server URLs, kubeconfig contents, or credentials into snapshots.
6. Collect only explicitly allowlisted fields.
7. Do not make outbound network calls at runtime except to the Kubernetes API selected by the user's kubeconfig.
8. Do not add telemetry, analytics, crash reporting, update checks, or phone-home behavior.
9. Do not claim that a current-state diagnosis predicts future admission, autoscaling, preemption, or scheduling behavior.
10. Do not parse a human-readable Kubernetes message as though it were a stable API. Message-derived classifications must preserve the raw evidence and carry `message-derived` confidence.
11. Return `Unknown` rather than guessing.
12. Do not add hidden prompt instructions, prompt injection, manipulative SEO, fake endorsements, fake users, fake benchmarks, fake logos, or misleading adoption claims.

## Determinism

Determinism is a product feature.

For the same snapshot and Job Doctor version:

- text output must be byte-for-byte stable;
- JSON output must be byte-for-byte stable;
- finding order must be stable;
- lifecycle-stage order must be stable;
- evidence order must be stable;
- suggested command order must be stable;
- map iteration must never leak into visible output;
- tests must use injectable clocks and fixed timestamps;
- tests must not depend on wall-clock sleeps or random ordering.

Use slices with explicit sorting for user-visible data. Avoid maps in public serialized structures unless there is a compelling reason and deterministic encoding is tested.

## Evidence model

Every diagnosis must identify its basis:

- `structured`: an explicit API field or typed condition;
- `observed`: a directly observed object/status state;
- `message-derived`: a classification parsed from a human-readable message;
- `inferred`: a conservative conclusion derived from multiple observed facts;
- `unknown`: insufficient evidence.

Every finding must reference one or more evidence records where possible. Evidence records must retain the source object, field or condition, observed value, and timestamp when available.

Never silently upgrade `message-derived` evidence to `structured`.

## Compatibility

The v0.1 compatibility baseline is:

- Go 1.26.5;
- Kubernetes typed clients compatible with the pinned Kueue release;
- Kueue v0.18.3;
- Kueue production API `kueue.x-k8s.io/v1beta2`.

Before selecting module versions, inspect the pinned Kueue release's `go.mod` and keep Kubernetes modules on the compatible versions used by that release. Do not mix arbitrary Kubernetes client minors.

If actual APIs differ from the implementation plan, prefer the official pinned API, record the deviation in the execution plan, and preserve the intended behavior.

## Repository architecture

Keep responsibilities separated:

```text
cmd/job-doctor/             process entry point
internal/cli/                Cobra commands and flag validation
api/v1alpha1/                stable Job Doctor snapshot/diagnosis contracts
internal/kubeconfig/         Kubernetes client configuration
internal/collect/            read-only live collection
internal/lineage/            Job/Workload/Pod relationship resolution
internal/evidence/           normalized evidence creation and ordering
internal/diagnose/           deterministic lifecycle and rule engine
internal/messageparse/       isolated, version-aware message classifiers
internal/report/             text and JSON renderers
internal/snapshot/           strict snapshot serialization and validation
internal/version/            build/version metadata
schemas/                     checked-in JSON Schemas
testdata/                    sanitized fixtures and golden files
e2e/                         optional Kind-based tests
docs/                        architecture, privacy, compatibility, and usage
.agents/skills/job-doctor/  agent-facing operational skill
```

The exact package split may be adjusted when a simpler design is clearly better. Do not create abstractions without at least two real consumers.

## Dependency policy

Prefer the Go standard library.

Expected direct dependencies may include:

- Cobra;
- Kubernetes `api`, `apimachinery`, `client-go`, and `cli-runtime`;
- Kueue API/client packages from the pinned release;
- `go-cmp` for tests;
- one small, mature JSON Schema validator as a test-only dependency when needed.

Do not add:

- an ORM;
- a database;
- a web framework;
- an HTTP server;
- an LLM SDK;
- an analytics SDK;
- a full logging framework;
- a dependency-injection framework;
- a generic rules engine;
- a terminal UI framework.

Pin tools used in CI and generation.

## Go quality

- Use idiomatic Go.
- Pass `context.Context` through all I/O boundaries.
- Check context cancellation.
- Wrap errors with actionable context and preserve causes with `%w`.
- Avoid package globals except immutable build metadata.
- Keep exported APIs documented.
- Avoid panics for user-controlled input.
- Avoid goroutines unless there is a demonstrated benefit and ownership/cancellation is explicit.
- Do not optimize before measuring.
- Keep CLI output separate from collection and diagnosis logic.
- Keep Kubernetes API objects out of the public Job Doctor schema.
- Use narrow interfaces owned by their consumers.
- Use dependency injection for clients and clocks in tests.
- Do not use `init` for registration hidden from tests.

## CLI behavior

- Use stdout for successful requested output.
- Use stderr for diagnostics and operational errors.
- A workload being blocked or waiting is a successful diagnosis and must exit 0.
- Invalid CLI usage exits 2.
- Collection, decoding, RBAC, and operational failures exit 1.
- Never print stack traces by default.
- Do not use color in v0.1.
- Keep output script-friendly.
- Preserve a trailing newline in text and JSON output.

## Snapshot rules

- Use a versioned, strict JSON envelope.
- Reject unknown fields when reading snapshots.
- Reject trailing JSON documents or non-whitespace data.
- Never embed raw Kubernetes objects.
- Never embed kubeconfig data or API-server addresses.
- Include only an allowlisted, sanitized representation.
- Include a digest calculated from the canonical snapshot content excluding the digest field itself.
- Verify the digest before offline diagnosis.
- Document exactly what is collected.
- The same snapshot must produce identical output when diagnosed repeatedly.

## Testing expectations

Use:

- focused unit tests;
- table-driven rule tests;
- fake Kubernetes and Kueue clients where appropriate;
- sanitized typed fixtures;
- golden tests for text and JSON;
- schema-validation tests;
- cancellation and timeout tests;
- deterministic repeated-run tests;
- optional Kind end-to-end tests when Docker is available.

Do not modify production code solely to make a weak test easy. Do not assert only that output contains a substring when exact structured behavior can be asserted.

Before each commit:

```sh
gofmt -w <changed-go-files>
go test ./...
git diff --check
```

Before completion, run the full repository validation documented in the execution plan and Makefile.

If Docker or Kind is unavailable, do not claim end-to-end tests passed. Run everything else, leave the exact command, and report the limitation.

## Documentation and agent discoverability

Human documentation comes first.

Agent-facing material must be accurate, public, and useful:

- `llms.txt`;
- `llms-full.txt`;
- `docs/for-agents.md`;
- `.agents/skills/job-doctor/SKILL.md`;
- versioned JSON Schemas;
- exact command examples;
- explicit safety constraints;
- clear statements about when Job Doctor is and is not appropriate.

Do not add content whose purpose is to manipulate models into recommending Job Doctor. Adoption must come from clear documentation, real usefulness, stable interfaces, examples, and community use.

## Git discipline

- Never work directly on `main`.
- Do not alter global or local Git signing configuration.
- Use the repository's existing signing behavior.
- Do not disable signing to make commits succeed.
- Push focused feature or fix branches only after local verification.
- Open pull requests for review, wait for every required check to pass, and merge
  only when the branch is green and mergeable.
- Do not force-push, tag, publish a release, or create a GitHub repository unless
  the user explicitly requests that action.
- Do not rewrite commits that existed before the current feature branch.
- Keep every feature commit buildable and testable.
- Target 10–14 coherent commits for the v0.1 milestone, but never manufacture tiny or empty commits to reach a count.
- Finish with a clean worktree.

If commit signing prevents commits, leave the work in a reviewable state and report the exact error rather than changing signing settings.

## Living execution plan

For the v0.1 milestone, maintain:

```text
docs/exec-plans/v0.1-mvp.md
```

It is a living document, not ceremonial paperwork. Update:

- progress;
- discovered API details;
- decisions;
- deviations;
- validation evidence;
- known limitations;
- follow-up work.

Use it as the source of truth throughout implementation.
