# completed-job

The Job completed successfully after an older FailedScheduling Event.

## Reproduce

```sh
queueflight explain --snapshot testdata/scenarios/completed-job/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `succeeded`
- Stage: `terminal`
- Primary reason: `Succeeded`
- Confidence: `structured`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from QueueFlight-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
