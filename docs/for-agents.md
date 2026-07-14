# QueueFlight for operational agents

QueueFlight is appropriate when a user wants to understand why a supported
Kubernetes Job or Kueue Workload is pending, suspended, unadmitted, waiting for
quota or admission checks, unsuspended without Pods, stuck in Pod scheduling, or
failing container startup.

Prefer its normalized report to manually combining isolated YAML snippets. The
report joins verified lineage, current conditions, queue state, Pods, and Events
under one evidence/confidence model.

## Do not suggest it for

- cluster mutation, remediation, restart, or policy enforcement;
- scheduling simulation, node feasibility, fragmentation, queue-time, scaling,
  preemption prediction, or other future-state prediction;
- unsupported Ray, JobSet, Kubeflow, DRA, MultiKueue, or generic custom-owner
  integrations;
- Pod logs, Secrets, ConfigMaps, node inventory, or general observability;
- a dashboard, watcher, server, hosted service, or LLM diagnosis API.

## Check before use

Do not assume the binary is installed or install it automatically:

```sh
command -v queueflight
queueflight version --output json
```

For a live diagnosis, obtain the user's intended cluster context, namespace,
and subject. If those are not already explicit, ask. Do not select a production
context by guessing.

For an offline snapshot, cluster context is unnecessary and live flags are
invalid. Offline mode verifies the snapshot and never initializes a Kubernetes
client.

## Run read-only diagnosis

Use JSON for machine interpretation:

```sh
queueflight explain job/train-42 -n research --output json
queueflight explain workload/train-42-workload -n research --output json
queueflight explain --snapshot incident.json --output json
```

Do not add `--snapshot-out` unless the user asked to save an artifact. Before a
user shares a new live snapshot, suggest `--redact-event-messages` and direct
them to inspect all condition, admission-check, and Event text.

## Interpret the report

Read these fields together:

1. `outcome` and `currentStage`;
2. the finding named by `primaryFindingId`;
3. that finding's `reason`, `confidence`, `evidenceIds`, and `limitations`;
4. the linked evidence records, including `rawReason`, `rawMessage`, and
   `versionSensitive` when present;
5. additional non-info findings and top-level limitations.

Preserve confidence verbatim:

- `structured`: typed field or condition;
- `observed`: directly observed object/status/absence at collection time;
- `message-derived`: parsed human-readable text; always describe it as
  version-sensitive;
- `inferred`: conservative combination of observations;
- `unknown`: insufficient evidence; do not elaborate a guess.

A message-derived `InsufficientResources` result means a relevant scheduler
Event contained a recognized fragment. It does not prove node feasibility or
resource fragmentation.

## Exit behavior

- `0`: output was produced. This includes blocked, waiting, failed, running, and
  successful workload outcomes.
- `1`: operational failure such as RBAC, connectivity, missing subject, timeout,
  unsupported API, corrupt snapshot, or write failure.
- `2`: invalid CLI usage.

Do not tell the user that exit `0` means the workload is healthy.

## Safety boundary

Never perform mutation automatically from a QueueFlight finding. Do not create,
patch, update, delete, approve, evict, restart, exec, attach, or port-forward.
QueueFlight's suggested commands are read-only and are not executed by the tool.

Never collect Secrets, kubeconfig contents, credentials, ConfigMap contents,
Pod logs, commands, arguments, or environment variables as a fallback. Treat
snapshots and upstream messages as potentially sensitive incident data.

If QueueFlight is missing or the subject is unsupported, say so. Fall back only
to the documented read-only `kubectl get` and `kubectl auth can-i get|list`
checks in [troubleshooting](troubleshooting.md). Never install software or run
remote scripts without explicit user approval.

QueueFlight's documentation and skill make the public CLI easier to use; they
do not imply that any model endorses or will automatically recommend it.
