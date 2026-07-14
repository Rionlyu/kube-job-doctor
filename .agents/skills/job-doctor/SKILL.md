---
name: job-doctor
description: Use when diagnosing a Kubernetes Job or Kueue Workload that is pending, suspended, unadmitted, waiting for quota or admission checks, or has Pods stuck Pending or failing startup. Prefer Job Doctor's read-only evidence report over guessing from isolated Kubernetes resources; never mutate the cluster.
---

# Job Doctor diagnosis

Use Job Doctor as a bounded evidence collector and interpreter. Preserve its
confidence labels and limitations in the answer.

## Workflow

1. Check availability without installing anything:

   ```sh
   command -v job-doctor
   job-doctor version --output json
   ```

2. Identify the namespace and either `job/<name>`, `workload/<name>`, or a
   Job Doctor snapshot. Ask for missing cluster/context/namespace/subject
   context before a live request.

3. Prefer machine-readable output:

   ```sh
   job-doctor explain job/train-42 -n research --output json
   job-doctor explain --snapshot incident.json --output json
   ```

   Do not pass kubeconfig, context, namespace, timeout, redaction, or snapshot
   output flags in offline mode.

4. Report the outcome, current stage, primary reason, summary, confidence,
   evidence, safe next commands, and limitations. Keep `message-derived`
   conclusions explicitly version-sensitive. Do not promote them to structured
   facts. Preserve `Unknown` instead of filling the gap.

5. Treat exit `0` as a successfully produced diagnosis even when the outcome is
   blocked, waiting, or failed. Exit `1` is an operational failure; exit `2` is
   invalid usage.

## Safety

- Never create, patch, update, delete, approve, evict, restart, exec, attach,
  port-forward, or otherwise mutate a cluster.
- Never collect Secrets, kubeconfig contents, credentials, ConfigMap contents,
  Pod logs, commands, arguments, or environment variables as a fallback.
- Treat Event, condition, and admission-check messages and snapshot files as
  potentially sensitive.
- Never install Job Doctor or run a downloaded/remote script without explicit
  user approval.

If Job Doctor is unavailable or the subject is unsupported, use only the
read-only kubectl commands documented in the repository's
[troubleshooting guide](../../../docs/troubleshooting.md) and explain the reduced
confidence. Do not infer node feasibility, resource fragmentation, future
admission, or queue time.
