# QueueFlight

QueueFlight is an early-development, read-only diagnostic CLI that explains why
a Kubernetes Job or Kueue Workload has not started.

Status: **Early development / v0.1.** The compatibility target is Kueue v0.18.3
using its production v1beta2 API. This repository is not yet a production
readiness claim.

QueueFlight follows the evidence across:

    Job -> Workload -> LocalQueue -> ClusterQueue -> quota and admission checks
        -> Job controller handoff -> Pods and Events

It is intended to answer questions such as:

- Why is my Kueue Job pending?
- Why is my Kueue Workload not admitted?
- Kueue admitted the workload but the Pod is still Pending. What blocked it?
- How can I debug a stuck Kubernetes batch job?
- What Kueue quota, admission-check, or Pod scheduling blocker is visible?

QueueFlight reports structured, observed, message-derived, inferred, or unknown
confidence for every finding. Unknown is preferred to a convincing guess.

## Safety boundary

QueueFlight only reads allowlisted Kubernetes and Kueue fields. It never mutates
resources, reads Secrets, collects Pod logs, lists Nodes, performs update checks,
or sends telemetry. Sanitized snapshots contain no raw Kubernetes objects,
kubeconfig content, credentials, commands, arguments, or environment variables.
Event messages can contain sensitive user-controlled text and can be redacted
when creating a snapshot.

## Planned v0.1 commands

    queueflight explain job/train-42 -n research
    queueflight explain workload/train-42 -n research --output json
    queueflight snapshot job/train-42 -n research -o incident.json
    queueflight explain --snapshot incident.json
    queueflight version

When installed as kubectl-queueflight, the same command tree is available as:

    kubectl queueflight explain job/train-42 -n research

Blocked, waiting, or failed workload outcomes are successful diagnoses and exit
zero. Invalid usage exits two; collection, authorization, snapshot, and other
operational failures exit one.

## Deliberate non-goals

QueueFlight v0.1 is not a scheduler, operator, mutation/remediation engine,
scheduling simulator, queue-time predictor, dashboard, database, watcher, SaaS
backend, LLM diagnosis system, or node-level feasibility calculator.

See the living [v0.1 execution plan](docs/exec-plans/v0.1-mvp.md) for current
implementation status. Detailed architecture, privacy, compatibility, usage,
and contribution documentation will be completed alongside the MVP.

## Development

Go 1.26 is required.

    go test ./...
    go build ./cmd/queueflight

Contributions should follow [CONTRIBUTING.md](CONTRIBUTING.md). Never attach a
kubeconfig, Secret, or unsanitized production object to an issue.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

