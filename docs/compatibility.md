# Compatibility

QueueFlight v0.1 freezes one narrow compatibility baseline:

| Component | Baseline |
| --- | --- |
| Go language/toolchain declaration | Go 1.26 (`go 1.26.0`) |
| Kueue | v0.18.3 |
| Kueue API | `kueue.x-k8s.io/v1beta2` |
| Kubernetes Go modules | v0.36.1 |
| Cobra | v1.10.2 |
| Snapshot/report API | `queueflight.dev/v1alpha1` |

The Kubernetes module versions come from Kueue v0.18.3's own module baseline;
they were not selected independently. QueueFlight imports the generated Kueue
v1beta2 typed client from that release.

## Supported subjects and APIs

The only subjects in v0.1 are namespaced `batch/v1` Jobs and
`kueue.x-k8s.io/v1beta2` Workloads. Job traversal supports Kueue's built-in Job
integration and verifies controller ownership before following related objects.
An explicit custom `Job.spec.managedBy` makes controller handoff unsupported;
QueueFlight can still diagnose Pods it directly observes for that Job.

There is no v1beta1 fallback. If the v1beta2 API or required resources are
absent, QueueFlight returns an operational compatibility error rather than
silently querying a different contract.

QueueFlight reads core/v1 Pods and Events, batch/v1 Jobs, and Kueue v1beta2
Workloads, LocalQueues, ClusterQueues, ResourceFlavors, and AdmissionChecks.

## Cluster versions

The baseline is built and type-checked against Kubernetes v0.36.1 libraries.
The optional E2E harness pins Kubernetes v1.36.1 because it is in Kueue
v0.18.3's tested matrix and the default for Kueue's common Kind tests. Kueue's
matrix also includes Kubernetes 1.34.8 and 1.35.5, but QueueFlight does not claim
those combinations passed locally unless the E2E harness was actually run.

Client/server version skew outside the pinned baseline may work according to
Kubernetes compatibility guarantees, but it is not a QueueFlight v0.1 support
claim. Include exact QueueFlight, Kubernetes, and Kueue versions in bug reports.

## Message parsers

Kueue condition messages and kube-scheduler Event wording can change without a
typed API change. QueueFlight classifies only inspected fragments, labels the
result `message-derived`, marks evidence version-sensitive, and falls back to a
broader reason or `Unknown` for unrecognized wording.

The kube-scheduler parser runs only when the Pod scheduler and Event reporting
controller identify the supported built-in scheduler. Custom or missing
identities retain the generic structured `PodUnschedulable` classification.

A new cluster version therefore cannot make an unfamiliar message look like
structured evidence. It may reduce specificity until a tested parser fixture is
added.

## Public document versioning

`WorkloadSnapshot` and `Diagnosis` use `queueflight.dev/v1alpha1` and checked-in
Draft 2020-12 JSON Schemas. The snapshot also records Kueue API and Kubernetes
server versions without recording an API-server address.

Within v1alpha1, consumers should expect additive reason codes only when the
schema is updated and tested. Incompatible field or semantic changes require a
new document version. Snapshot decoding is intentionally strict and
case-sensitive: unknown fields, duplicate fields, unsupported versions,
explicit nulls, and trailing documents fail.

## Support policy

For v0.1, a supported report means:

1. the subject and owner path are among the explicit built-in types;
2. the Kueue v1beta2 resources are installed and readable;
3. collected data satisfies the v1alpha1 snapshot contract;
4. a rule has structured, observed, conservatively inferred, or recognized
   message evidence.

RayJob, JobSet, Kubeflow Trainer, DRA, MultiKueue, ProvisioningRequest, and
generic custom owners are not supported in v0.1. Unsupported scope is reported;
it is not handled through unstructured-object guessing.
