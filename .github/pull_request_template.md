## Summary

<!-- Describe the user-visible problem and the bounded change. -->

## Evidence and safety

<!-- Explain how new findings are derived and which sanitized fields are collected. -->

- [ ] The change preserves QueueFlight's read-only boundary.
- [ ] New or changed findings link evidence and use the correct confidence.
- [ ] Message-derived classifications remain version-sensitive.
- [ ] Snapshots contain only explicitly allowlisted fields and no raw Kubernetes objects.
- [ ] Offline paths do not initialize a Kubernetes client.
- [ ] Documentation and public schemas are updated when contracts change.

## Validation

<!-- List commands run and any checks that could not be executed. -->

- [ ] `make verify`
- [ ] Relevant deterministic fixtures, goldens, fuzz seeds, or E2E scenarios were added or updated.
- [ ] `git diff --check` passes.
