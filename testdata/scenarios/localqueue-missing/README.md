# localqueue-missing

A suspended Job has a Workload whose referenced LocalQueue does not exist.

## Reproduce

```sh
job-doctor explain --snapshot testdata/scenarios/localqueue-missing/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `blocked`
- Stage: `queue-resolution`
- Primary reason: `LocalQueueNotFound`
- Confidence: `observed`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from project-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
