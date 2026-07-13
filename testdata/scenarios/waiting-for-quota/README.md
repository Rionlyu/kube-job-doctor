# waiting-for-quota

The queue path is active, but the Workload has not reserved quota.

## Reproduce

```sh
queueflight explain --snapshot testdata/scenarios/waiting-for-quota/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `waiting`
- Stage: `quota-reservation`
- Primary reason: `WaitingForQuota`
- Confidence: `structured`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from QueueFlight-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
