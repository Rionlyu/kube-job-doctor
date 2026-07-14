# QueueFlight

QueueFlight is a read-only, evidence-backed CLI that explains why a Kubernetes
Job or Kueue Workload has not started.

**Status: Early development / v0.1.** QueueFlight targets Kueue v0.18.3 and its
production `kueue.x-k8s.io/v1beta2` API. It is not yet a production-readiness
claim, and no release artifacts have been published from this repository.

QueueFlight is for platform engineers, batch and ML workload owners, and
support engineers asking:

- “Why is my Kueue Job pending?”
- “Why is my Kueue Workload not admitted?”
- “Kueue admitted the workload but the Pod is still Pending.”
- “Debug a stuck Kubernetes batch job.”
- “Explain Kueue quota, admission-check, and Pod scheduling blockers.”

It follows one supported lifecycle and turns the evidence into the same stable
text or JSON report in live and offline modes:

```text
Kubernetes Job
  → Kueue Workload
  → LocalQueue
  → ClusterQueue
  → ResourceFlavor and AdmissionCheck state
  → Job controller handoff
  → Pods and Kubernetes Events
```

QueueFlight does not reproduce Kueue or kube-scheduler. It reports what the
collected state proves, labels message parsing as version-sensitive, and returns
`Unknown` when the evidence is insufficient.

## Try it

Go 1.26 is required. Until release artifacts exist, build from a reviewed source
checkout:

```sh
make build
./bin/queueflight version
```

The repository includes synthetic, sanitized snapshots, so the first diagnosis
does not need a cluster:

```sh
./bin/queueflight explain \
  --snapshot testdata/scenarios/localqueue-missing/snapshot.json
```

For a live namespaced diagnosis using your selected kubeconfig context:

```sh
./bin/queueflight explain job/train-42 -n research
./bin/queueflight explain workload/train-42-workload -n research --output json
```

Install the same binary as `kubectl-queueflight` to use it as a kubectl plugin:

```sh
make build-kubectl-plugin
kubectl queueflight explain job/train-42 -n research
```

QueueFlight uses the normal kubeconfig loading rules plus `--kubeconfig` and
`--context`. The illustrative [read-only RBAC](deploy/rbac/read-only.yaml)
contains only the `get` and `list` permissions used by v0.1.

## Example report

This is the complete deterministic output for the checked-in synthetic missing
LocalQueue scenario:

```text
QUEUEFLIGHT
  Version:          v0.1.0-fixture
  Source:           snapshot
  Evidence time:    2026-07-13T08:00:00Z
  Snapshot digest:  sha256:b945c50b4924c1b2b4964eeb1a7e1be514db19f3a8031e195f1e5d7715d1218d

SUBJECT
  Kind:       Job
  Namespace:  research
  Name:       train-42
  Outcome:    BLOCKED
  Stage:      queue-resolution
  Related:    1 objects, 0 Pods, 0 Events

LIFECYCLE
  STAGE                 STATE        REASON
  subject               complete     SubjectFound
  workload-creation     complete     WorkloadFound
  queue-resolution      blocked      LocalQueueNotFound
  quota-reservation     waiting      PendingEvaluation
  admission-checks      not-started  -
  controller-handoff    not-started  -
  pod-scheduling        not-started  -
  container-startup     not-started  -
  running               not-started  -
  terminal              not-started  -

PRIMARY DIAGNOSIS
  Finding:      f003
  Reason:       LocalQueueNotFound
  Summary:      The referenced LocalQueue does not exist.
  Explanation:  QueueFlight performed an exact namespaced LocalQueue read.
  Confidence:   observed
  Evidence:     e003

ADDITIONAL FINDINGS
  [f004] WARNING PendingEvaluation (quota-reservation/waiting)
    The Workload is pending Kueue evaluation.
    The QuotaReserved condition is False. Upstream reason: PendingEvaluation; its message is preserved in evidence.
    Confidence: structured
    Evidence: e004

EVIDENCE
  [e001] Job/research/train-42
    Category:          "observation"
    Field:             "object"
    Value:             "present"
    Confidence:        "observed"
    Observed:          "2026-07-13T08:00:00Z"

  [e002] Workload/research/train-42-workload
    Category:          "relationship"
    Field:             "lineage"
    Value:             "verified"
    Confidence:        "observed"
    Observed:          "2026-07-13T08:00:00Z"

  [e003] Job/research/train-42
    Category:          "relationship"
    Field:             "LocalQueue/research-queue"
    Value:             "not found"
    Confidence:        "observed"
    Observed:          "2026-07-13T08:00:00Z"

  [e004] Workload/research/train-42-workload
    Category:          "condition"
    Field:             "status.conditions[type=QuotaReserved]"
    Value:             "False"
    Confidence:        "structured"
    Observed:          "2026-07-13T07:56:00Z"
    Reason:            "PendingEvaluation"
    Message:           "The Workload has not entered a ClusterQueue."

SAFE NEXT COMMANDS
  $ kubectl get jobs.batch -n research -o yaml -- train-42
  $ kubectl get workloads.kueue.x-k8s.io -n research -o yaml -- train-42-workload

LIMITATIONS
  - QueueFlight describes current and recently observed state; it does not predict future admission, autoscaling, preemption, or scheduling.
  - QueueFlight v0.1 does not collect Nodes or claim current node feasibility or resource fragmentation.
```

## What v0.1 diagnoses

The rule engine covers missing or inactive queues, quota waiting and maximum
quota failures, flavor and topology placement failures, admission checks,
controller handoff, absent Pods, Pod scheduling blockers, image pulls,
container startup, running, success, and failure. Current running or terminal
state takes precedence over stale Events.

Scheduler-message subcategories include insufficient resources, untolerated
taints, affinity or selector mismatch, topology-spread mismatch, and volume
binding. QueueFlight applies that version-sensitive parser only when the Pod and
Event identify the built-in scheduler. Matched findings are `message-derived`;
custom-scheduler and unrecognized messages remain observed evidence behind the
generic `PodUnschedulable` result. QueueFlight never claims node feasibility or
resource fragmentation.

See [the diagnosis model](docs/diagnosis-model.md) and
[evidence/confidence semantics](docs/evidence-and-confidence.md) for the stable
reason codes and precedence rules.

## Portable offline snapshots

Collect one strict, digest-verified JSON snapshot:

```sh
./bin/queueflight snapshot job/train-42 \
  -n research \
  --redact-event-messages \
  -o incident.json

./bin/queueflight explain --snapshot incident.json --output json
```

Offline explain rejects live-only flags and never initializes a Kubernetes
client. Snapshot files contain QueueFlight-owned allowlisted summaries, not raw
Kubernetes objects. Typed collection excludes Secrets, logs, kubeconfig data,
commands, arguments, environment variables, ConfigMap contents,
service-account tokens, Nodes, and raw image references. Recognizable sensitive
content in controller text is replaced with a stable digest marker.

Event, condition, and admission-check messages are still controller-provided
free text. Targeted filtering cannot prove an opaque string is harmless;
`--redact-event-messages` hashes every Event message, but does not force-redact
typed status messages. Inspect the complete file yourself. Read
[privacy and security](docs/privacy-and-security.md) before attaching a snapshot
to an issue or support request.

## CLI contract

```text
queueflight explain job/<name>
queueflight explain workload/<name>
queueflight explain --snapshot <file>
queueflight snapshot job/<name> -o <file|->
queueflight snapshot workload/<name> -o <file|->
queueflight version [--output text|json]
queueflight completion bash|zsh|fish|powershell
```

A blocked, waiting, failed, running, or successful workload still exits `0`:
the diagnosis was produced successfully. Authorization, connection, subject,
snapshot, timeout, and write failures exit `1`; invalid command usage exits `2`.

## Deliberate boundaries

QueueFlight v0.1 is not a scheduler, Kubernetes operator, mutation or
remediation engine, scheduler simulator, queue-time predictor, dashboard,
database, cluster watcher, SaaS backend, LLM diagnosis system, or node-level
feasibility calculator. It does not support Ray, JobSet, Kubeflow, DRA, or
MultiKueue integrations in this release.

These boundaries are product behavior, not missing marketing checkboxes. See
[product principles](docs/product-principles.md) and the explicitly
non-committed [roadmap](docs/roadmap.md).

## Contributing a diagnosis scenario

Each checked-in scenario contains a synthetic `snapshot.json`, expected
`diagnosis.json`, expected `diagnosis.txt`, and provenance README. Start with
[contributing sanitized scenarios](docs/contributing-scenarios.md), then run:

```sh
make generate
make test-golden
make test-schema
```

Never submit a kubeconfig, Secret, credential, raw production object dump, Pod
log, command, argument, environment variable, or unreviewed Event message.

## Development and documentation

```sh
make verify       # every required non-Docker check
make benchmark    # local engineering signal; not a public performance claim
make test-e2e     # creates a disposable Kind cluster when prerequisites exist
```

- [Architecture](docs/architecture.md)
- [Compatibility](docs/compatibility.md)
- [CI and release preparation](docs/ci-and-release.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Contributing](CONTRIBUTING.md)
- [Security policy](SECURITY.md)
- [Living v0.1 execution plan](docs/exec-plans/v0.1-mvp.md)

QueueFlight is licensed under Apache-2.0. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).
