# Roadmap

QueueFlight is in early development. The only committed scope is the v0.1
Job/Workload lifecycle documented in the README and execution plan.

The following are possible, non-committed future directions. Listing them is
not a promise, schedule, support claim, or indication that design work is
complete:

- a local history recorder for comparing explicitly captured snapshots;
- adapters that understand individual AdmissionCheck controllers;
- ProvisioningRequest evidence;
- Dynamic Resource Allocation (DRA) evidence;
- RayJob integration;
- JobSet integration;
- Kubeflow Trainer integration;
- Kubernetes Workload or PodGroup integrations;
- OTLP export of normalized diagnoses;
- an MCP wrapper around the existing read-only CLI contract;
- a multi-cluster hosted product using user-approved sanitized data.

Any proposal must first answer:

1. What user question does it answer that v0.1 cannot?
2. Which structured evidence proves the result?
3. What new data would be collected, retained, or transmitted?
4. Can unknown remain a valid outcome?
5. Does it preserve deterministic offline diagnosis?
6. Does it introduce mutation, prediction, or hidden automation?
7. Can the core diagnostic behavior remain open and independently testable?

Queue-time prediction, scheduler replacement, node-level scheduling simulation,
automatic remediation, and opaque LLM diagnosis are not implied by this list.
