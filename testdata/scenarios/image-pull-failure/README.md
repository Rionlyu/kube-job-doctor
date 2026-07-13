# image-pull-failure

The admitted Pod is scheduled but its sanitized container status reports ImagePullBackOff.

## Reproduce

```sh
queueflight explain --snapshot testdata/scenarios/image-pull-failure/snapshot.json
```

## Expected diagnosis

- Provenance: `synthetic`
- Outcome: `blocked`
- Stage: `container-startup`
- Primary reason: `ImagePullFailed`
- Confidence: `observed`

The snapshot's allowlisted conditions, relationships, Pod status, and Events are the only evidence used to derive this result.

This fixture is synthetic, was created from QueueFlight-owned sanitized types, and is not a production incident. It contains no customer or production-cluster data.
