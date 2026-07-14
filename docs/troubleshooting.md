# Troubleshooting QueueFlight

This guide covers QueueFlight operational errors. A workload outcome such as
`blocked`, `waiting`, or `failed` is not a CLI error; it exits `0` because a
diagnosis was produced.

## Start with version and help

```sh
queueflight version --output json
queueflight explain --help
```

Include the QueueFlight version, Kubernetes server version, Kueue version,
subject, namespace, exact command, and stderr when reporting a problem. Remove
context names, paths, and other local details first.

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | A diagnosis or requested artifact was produced, regardless of workload outcome. |
| `1` | Operational failure: authorization, connectivity, missing subject, unsupported API, timeout, invalid snapshot, or I/O. |
| `2` | Invalid command usage or conflicting flags. |

## Subject and namespace errors

Use exactly one supported subject:

```sh
queueflight explain job/train-42 -n research
queueflight explain workload/train-42-workload -n research
```

Bare names, Pods, custom resources, and API-qualified resource strings outside
the accepted Job/Workload aliases are rejected. Live commands require a
namespace from `-n`, the selected kubeconfig context, or kubeconfig defaults.

Confirm the subject with a read-only request:

```sh
kubectl get job -n research -- train-42
kubectl get workload.kueue.x-k8s.io -n research -- train-42-workload
```

## Authorization failures

QueueFlight includes a safe, verb-correct `kubectl auth can-i get|list ...` hint
when it can derive one. Run the hint as the same identity and context. Compare
your permissions to [`deploy/rbac/read-only.yaml`](../deploy/rbac/read-only.yaml).

Commonly required namespaced resources are Jobs, Workloads, LocalQueues, Pods,
and Events. Cluster-scoped resources are ClusterQueues, ResourceFlavors, and
AdmissionChecks. QueueFlight does not need Secrets, ConfigMaps, Nodes, watch, or
mutation verbs.

Do not “fix” an authorization error by granting `cluster-admin`. Ask the cluster
owner for the smallest appropriate Role/ClusterRole and bindings.

## Kueue API unavailable

QueueFlight v0.1 requires Kueue's production v1beta2 resources. Check:

```sh
kubectl api-resources --api-group=kueue.x-k8s.io
kubectl get --raw /apis/kueue.x-k8s.io/v1beta2
```

An absent API, an older Kueue API, discovery authorization failure, and a
connection failure are different operational errors. QueueFlight does not fall
back to v1beta1 or unstructured objects.

## Timeouts and cancellation

The default per-request timeout is 30 seconds. Set a duration explicitly for
slow API servers:

```sh
queueflight explain job/train-42 -n research --request-timeout 90s
```

`0` disables the per-request timeout, but interrupt signals still cancel the
command. A larger timeout does not turn QueueFlight into a watcher; collection
remains one bounded current-state pass.

## Snapshot rejected

Offline decoding is intentionally strict. Typical failures are:

- an unknown or missing field;
- explicit JSON `null`;
- an extra JSON document or non-whitespace trailer;
- unsupported `apiVersion`, kind, schema, or Kueue API metadata;
- inconsistent resolution/object relationships;
- an invalid timestamp or redaction marker;
- a digest mismatch after editing, reformatting, or truncation;
- a file larger than 64 MiB.

Do not manually replace the digest. Recollect the snapshot or use the synthetic
scenario generator for repository-owned fixtures. A digest proves integrity,
not authenticity.

## Offline command rejects a live flag

This is expected:

```text
queueflight explain --snapshot incident.json -n research
```

Namespace, kubeconfig, context, request timeout, Event redaction, and
`--snapshot-out` are live-collection concerns. Remove them in offline mode.
This early rejection is part of the guarantee that offline mode does not create
a Kubernetes client.

## Existing snapshot output

`queueflight snapshot` refuses to replace an existing path. Choose a new path or
pass `--force` deliberately. Snapshot files are written mode `0600`; a platform
may apply additional filesystem policy.

## A report says `Unknown`

Read its evidence and limitations. Likely causes include a future upstream
reason, missing condition, unrecognized Event wording, unsupported Workload
owner, or inconclusive collection state. Collecting Secrets, Pod logs, or Nodes
is not an acceptable fallback for QueueFlight v0.1.

Use only the report's read-only suggested commands or the documented read-only
kubectl checks. Do not mutate the cluster automatically based on an unknown
finding.

## Message-derived result differs after upgrade

Scheduler and controller messages are not stable APIs. Confirm the raw reason,
message, Kubernetes version, and Kueue version. A parser change needs a sanitized
fixture demonstrating real upstream wording. Do not simply broaden a substring
match; false certainty is worse than `Unknown`.

## Kind E2E was not executed

`make test-e2e` requires Docker, Kind v0.32.0, and kubectl v1.36.1. It creates a
disposable pinned Kubernetes v1.36.1 cluster. A missing tool or unavailable
Docker daemon is reported as “not executed” and is not a pass. See
[`e2e/kind/README.md`](../e2e/kind/README.md).
