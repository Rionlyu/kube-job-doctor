# pod-unschedulable

The Workload is admitted and its Pod is blocked by insufficient synthetic GPU capacity.

## Reproduce

```sh
queueflight explain --snapshot testdata/scenarios/pod-unschedulable/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `blocked`
- Stage: `pod-scheduling`
- Primary reason: `InsufficientResources`
- Confidence: `message-derived`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from QueueFlight-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
