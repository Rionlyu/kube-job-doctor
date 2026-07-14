# Privacy and security

QueueFlight is read-only by implementation and product scope. Runtime cluster
traffic goes only to the Kubernetes API selected by the user's kubeconfig. The
binary contains no mutation methods, server, telemetry, analytics, crash
reporting, update check, or other phone-home behavior.

## Exact collection allowlist

QueueFlight copies only the following fields into its own snapshot types.

### Job

- API identity: API version, kind, namespace, name, UID;
- creation time and generation;
- Kueue queue-name label and `spec.managedBy` controller identity;
- suspend, completions, parallelism, and active-deadline values;
- condition type, status, reason, message or targeted-redaction marker, and
  transition time;
- active, ready, succeeded, failed, and terminating counts;
- scheduling-only Pod-template summary listed below.

### Workload

- API identity, creation time, generation, queue name, and active state;
- owner API version, kind, name, UID, and controller bit;
- PodSet name/count and scheduling-only summary;
- condition fields listed above plus observed generation;
- admitted ClusterQueue name;
- PodSet assignment names/counts, resource-to-flavor names, resource usage, and
  topology name;
- admission-check name, state, relevant controller-provided message or
  targeted-redaction marker, transition time, and PodSet names.

### LocalQueue, ClusterQueue, ResourceFlavor, AdmissionCheck

- API identity, queue generation, and referenced object names;
- stop policy, cohort, controller name, and relevant condition fields;
- reservation/resource/flavor names and configured quota quantities;
- node-label keys/values, taints, tolerations, and topology name from referenced
  ResourceFlavors. Values of hostname label keys are digest markers rather than
  node names.

ResourceFlavor configuration is evidence about the flavor, not a Node listing
or proof that any current Node matches it.

### Pod

- API identity, creation time, Job owner identity, phase, and nominated-node
  presence as a boolean (never the node name);
- current `PodScheduled` condition fields;
- container name, ready/restart count, waiting reason, redacted waiting-message
  marker, terminated reason, and exit code;
- scheduler/priority/runtime class names;
- node selector key/value pairs, with hostname values represented by digest
  markers; tolerations, affinity-presence/count summary, topology-spread
  summary, container names, redacted image markers, and resource request/limit
  names and quantities.

### Event

- Event identity and UID-verified involved-object identity;
- type, reason, message or redaction marker, count, observation time, and
  reporting controller.

Only Events linked to the collected subject lineage by involved-object UID are
included.

## Explicitly denied data

The typed collection paths never read or copy raw Kubernetes objects, arbitrary
annotations or labels, Secrets, ConfigMap contents, Pod logs, commands,
arguments, environment variables, `envFrom`, service-account tokens, kubeconfig
paths or contents, Node objects, exec output, or unrelated cluster objects.
Private image fields and hostname label values are always represented by digest
markers.

The snapshot schema uses explicit fields and rejects additional properties and
JSON nulls. Image references, container waiting messages, and kubeconfig context
names are represented by deterministic 16-hex-character SHA-256 markers, not
their raw values.

Controller-provided free text is a separate trust boundary. QueueFlight
automatically hashes messages containing recognizable Secret/ConfigMap terms,
private-image shapes, API endpoints, IP/DNS endpoints, or common credential
labels and formats. This targeted filter cannot soundly prove that arbitrary
opaque text contains no unlabeled credential or organization-sensitive value.
Use full Event redaction and manual review for a shareable incident artifact.

## Event messages require care

Kubernetes Event messages are human-readable, user-controlled text. Controllers
can include workload names, storage details, image errors, policy messages, or
other operationally sensitive values. QueueFlight applies the targeted filter
above, then preserves remaining messages by default because scheduler
classification depends on them.

For a shareable snapshot, prefer:

```sh
queueflight snapshot job/train-42 -n research \
  --redact-event-messages \
  -o incident.json
```

Redaction replaces each nonempty message with a stable digest marker. It can
reduce diagnosis specificity. Always inspect the resulting JSON before sharing;
no automated sanitizer can understand every organization's sensitivity rules.

Typed Job, Workload, queue, Pod conditions and Workload admission-check status
also pass through targeted filtering. The Event redaction flag does not
force-redact those structured status fields. Treat any remaining text as
controller-provided and inspect it before sharing.

Snapshot files are written with mode `0600`. Treat them as potentially
sensitive incident artifacts even after redaction.

## Minimal RBAC

[`deploy/rbac/read-only.yaml`](../deploy/rbac/read-only.yaml) contains an
illustrative namespaced Role and cluster-scoped ClusterRole. They grant only:

- `get`, `list` on Jobs, Pods, Events, Workloads, and LocalQueues in the chosen
  namespace;
- `get`, `list` on ClusterQueues, ResourceFlavors, and AdmissionChecks;
- `get` on the Kueue v1beta2 discovery endpoint and Kubernetes version endpoint.

The manifest intentionally contains no binding because the user or platform
owner must choose the real namespace and identity. It contains no `watch`,
Secrets, ConfigMaps, Nodes, mutation verbs, impersonation, bind, or escalation.

## Suggested commands

Report suggestions are fixed read-only `kubectl get`, `describe`, Event, and
verb-correct `auth can-i get|list` templates. Object values are shell-quoted and
option-like names occur after `--`. QueueFlight never executes a suggested
command.

`kubectl describe pod` can expose data outside the snapshot allowlist when the
user runs it; it is a transparent next step, not collected output. Review your
terminal and ticket-handling policies before copying that output.

## Offline integrity

Snapshots are deterministic JSON with a SHA-256 digest over canonical content
that omits the `digest` property itself. Offline explain verifies the digest,
metadata, structural invariants, timestamps, redaction markers, and
lineage-resolution consistency before diagnosis. The digest detects
modification; it is not a signature and does not authenticate who produced the
file.

See [SECURITY.md](../SECURITY.md) for private vulnerability reporting.
