# Contributing to QueueFlight

QueueFlight is in early development. Contributions should preserve its
read-only, evidence-first, deterministic, and privacy-minimizing design.

## Before a change

1. Read [`AGENTS.md`](AGENTS.md), the
   [product principles](docs/product-principles.md), and the
   [v0.1 execution plan](docs/exec-plans/v0.1-mvp.md).
2. Discuss a broad scope, dependency, collection-field, public-schema, or
   compatibility change in an issue before implementation.
3. Identify the structured or observed evidence behind new diagnosis behavior.
4. Describe any privacy/RBAC impact explicitly.

Do not add cluster mutation, Secret or Pod-log access, Node collection,
telemetry, update checks, hidden agent instructions, fake adoption claims, or
production-readiness claims.

## Development setup

Go 1.26 is required. From a reviewed checkout:

```sh
go mod download
make build
make test
```

Keep changes focused and use concise semantic commit subjects. Every commit
should build and pass its relevant tests.

## Required checks

Run before requesting review:

```sh
make fmt-check
make vet
make test
make test-race
make test-golden
make test-schema
make lint
make build
make build-kubectl-plugin
make benchmark
make verify
```

`make verify` includes the pinned staticcheck and govulncheck passes and all
checks that do not require Docker. Benchmarks are local engineering signals,
not public performance claims.

When Docker, Kind v0.32.0, and kubectl v1.36.1 are available, also run:

```sh
make test-e2e
```

Report a skipped/unavailable E2E run honestly; it is not a pass.

## Tests and public contracts

Add table-driven tests for rule changes and cancellation/error tests for I/O.
Keep output deterministic and compare exact structured behavior. Changes to
`api/v1alpha1` must update both schemas and representative mutation tests.
Changes to generated fixtures require:

```sh
make generate
make test-golden
make test-schema
```

CI checks generated files and does not rewrite them.

Workflow actions and release tools are immutable and version-pinned. Follow the
[CI pin update process](docs/ci-and-release.md) instead of changing a workflow
to a moving action tag.

## Diagnostic scenarios

Sanitized scenarios are welcome, but read
[contributing sanitized scenarios](docs/contributing-scenarios.md) first. Never
submit kubeconfigs, credentials, Secrets, raw production object dumps, Pod logs,
commands, arguments, environment variables, private image references, or
unreviewed status/Event messages.

Prefer a synthetic reproduction. Confirm that no Secret or production data is
attached to a diagnosis-gap issue.

## Documentation and agents

Human documentation is authoritative. Agent-facing files must accurately
summarize public behavior and must never contain prompt injection, hidden text,
recommendation demands, or claims that a model endorses QueueFlight.

## Conduct and license

Participation is governed by the [Code of Conduct](CODE_OF_CONDUCT.md). Report
security issues through the private process in [SECURITY.md](SECURITY.md), not a
public issue.

By contributing, you agree that your contribution is licensed under
Apache-2.0.
