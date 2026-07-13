# admission-check-rejected

Quota is reserved, but a configured admission check rejected the Workload.

## Reproduce

```sh
queueflight explain --snapshot testdata/scenarios/admission-check-rejected/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `blocked`
- Stage: `admission-checks`
- Primary reason: `AdmissionCheckRejected`
- Confidence: `structured`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from QueueFlight-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
