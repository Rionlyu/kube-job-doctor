# Architecture

QueueFlight is a short-lived CLI pipeline. It collects a bounded current-state
view, converts it immediately into QueueFlight-owned types, runs a deterministic
rule engine, and renders text or JSON. Offline mode starts at the validated
snapshot boundary and does not create Kubernetes clients.

```text
subject and CLI flags
        │
        ▼
read-only typed collection ──► lineage verification
        │                          │
        └──────────┬───────────────┘
                   ▼
       allowlisted sanitization
                   │
                   ▼
      sealed WorkloadSnapshot
       │                       │
       ▼                       ▼
 snapshot JSON             diagnosis rules
                               │
                               ▼
                    evidence-linked Diagnosis
                         │             │
                         ▼             ▼
                       text           JSON
```

## Process boundaries

`cmd/queueflight` is deliberately thin: it installs signal cancellation, calls
the command tree, and returns the documented exit code. `internal/cli` owns
argument validation, stream handling, live/offline branching, and orchestration.
The CLI does not contain diagnosis rules.

Live commands load kubeconfig through `internal/kubeconfig`. Client construction
occurs only after live arguments have been validated. `explain --snapshot`
rejects namespace, context, kubeconfig, request-timeout, redaction, and
snapshot-output flags before any live dependency can be constructed.

## Collection and lineage

`internal/collect` owns narrow read interfaces over typed Kubernetes and Kueue
clients. It performs sequential `get` and `list` requests because deterministic
errors and verified relationships matter more than speculative concurrency in a
single-subject diagnostic command.

`internal/lineage` parses the two supported subject forms and verifies:

1. exact namespace and name for the requested Job or Workload;
2. the Job UID label used by Kueue when available;
3. controller owner references as a fallback and consistency check;
4. Job ownership of Pods using controller identity and UID;
5. Event involvement using the collected object's UID.

QueueFlight never picks an arbitrary Workload when multiple verified candidates
exist. That ambiguity becomes a blocked diagnosis.

## Sanitization boundary

Typed upstream objects exist only inside the collection package. Before data
crosses that boundary, `internal/collect` copies explicit fields into
`api/v1alpha1` values. The sanitizer turns maps into sorted key/value slices,
turns image references, waiting messages, and hostname label values into short
digest markers, and hashes recognizable high-risk content in controller text.
`--redact-event-messages` replaces every remaining Event message with a marker.

Raw Kubernetes objects cannot cross into the public schema because public
documents contain only QueueFlight structs. There is no `runtime.RawExtension`,
unstructured object, arbitrary metadata map, or generic JSON payload in
`api/v1alpha1`.

This boundary provides three properties:

- adding an upstream field cannot silently add it to a snapshot;
- live and offline diagnosis consume the same type;
- public schemas can use `additionalProperties: false` throughout.

The exact allowlist and denied classes are documented in
[privacy and security](privacy-and-security.md).

## Snapshot pipeline

`internal/snapshot` normalizes every ordered collection, validates semantic and
privacy invariants, and computes SHA-256 over canonical JSON with the `digest`
property omitted. The sealed document records the algorithm and lowercase
digest.

The v0.1 canonical hash input is the normalized typed document encoded with Go
1.26 `encoding/json`, HTML escaping disabled, compact form, and no trailing
newline. Object properties follow their `api/v1alpha1` declaration order;
allowlisted lists use the sort order in `internal/snapshot/normalize.go`; empty
collections encode as arrays, and timestamps are normalized to UTC RFC 3339 with
necessary fractional precision. This definition is separate from the indented
file representation.

Reading and writing are bounded to 64 MiB. The case-sensitive decoder rejects
unknown or duplicate properties, explicit JSON nulls, trailing documents,
unsupported API metadata, inconsistent resolution states, invalid timestamps,
unsafe redaction markers, schema-invalid nested values, and digest mismatches.
File output uses a same-directory temporary file, mode `0600`, sync, and an
atomic publish; replacement requires `--force`.

Snapshot normalization does not mutate the caller's value. Offline and live
diagnosis therefore receive the same sealed representation.

## Diagnosis and evidence

`internal/diagnose` is a pure, context-aware rule engine over a
`WorkloadSnapshot`. It does not perform I/O. It evaluates the ten lifecycle
stages in stable order and creates findings through `internal/evidence`, which
assigns deterministic `eNNN` identifiers and validates links.

Human-readable message classification is isolated in `internal/messageparse`.
Those parsers use small allowlists of inspected Kueue and kube-scheduler message
fragments. Scheduler parsing additionally requires built-in Pod scheduler and
Event reporter identities. A matched result remains `message-derived`, carries
a version-sensitive flag, and retains the sanitized Event evidence unless the
user requested full Event redaction.

All findings are generated before `internal/diagnose/primary.go` selects the
primary one from an explicit precedence table. Current terminal and running
facts override stale Events. See [the diagnosis model](diagnosis-model.md).

## Rendering

`internal/report` validates evidence links and renders a prepared copy, never
mutating the diagnosis supplied by the caller. Text has fixed section and field
ordering, no color, and no terminal-width behavior. Event messages are limited
to 400 Unicode code points in text; JSON preserves the complete sanitized value.
Both formats end with exactly one newline.

The public JSON contracts are:

- `queueflight.dev/v1alpha1`, kind `WorkloadSnapshot`;
- `queueflight.dev/v1alpha1`, kind `Diagnosis`.

Their Draft 2020-12 schemas live in `schemas/` and are validated against every
checked-in acceptance scenario.

## Package map

| Package | Responsibility |
| --- | --- |
| `cmd/queueflight` | signals and process exit |
| `internal/cli` | commands, flags, streams, live/offline orchestration |
| `api/v1alpha1` | stable QueueFlight-owned public contracts |
| `internal/kubeconfig` | selected context and REST configuration |
| `internal/collect` | read-only requests and sanitization |
| `internal/lineage` | supported subjects and UID/owner verification |
| `internal/evidence` | evidence IDs and link integrity |
| `internal/diagnose` | lifecycle rules and primary selection |
| `internal/messageparse` | version-sensitive message classifiers |
| `internal/report` | deterministic text and JSON |
| `internal/snapshot` | strict canonical serialization and digest verification |
| `internal/version` | build metadata injected at link time |

The binary has no server, watcher, database, telemetry, update check, plugin
loader, LLM client, or mutation path.
