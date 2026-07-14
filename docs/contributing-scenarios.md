# Contributing sanitized diagnosis scenarios

Scenario contributions make diagnosis behavior reviewable without requiring
access to anyone's cluster. Every accepted scenario must be synthetic or
carefully sanitized, deterministic, schema-valid, and accompanied by the
expected diagnosis.

## Before collecting anything

Never attach or commit:

- kubeconfig files or API-server addresses;
- tokens, certificates, cloud credentials, or SSH material;
- Secret manifests or service-account tokens;
- ConfigMap contents;
- Pod logs;
- raw Kubernetes object dumps;
- commands, arguments, or environment variables;
- private registry names or raw image references;
- real customer, user, cluster, tenant, project, or incident identifiers.

Event, condition, and admission-check messages can contain user-controlled or
controller-provided sensitive text. QueueFlight hashes recognizable high-risk
patterns automatically. `--redact-event-messages` force-redacts Events, not
typed condition or admission-check messages. Inspect all remaining text.

If you cannot confidently review an artifact, do not share it. A prose issue
with synthetic field names is safer than an uncertain snapshot.

## Preferred workflow

1. Reproduce the behavior in a disposable cluster when possible.
2. Use obviously synthetic names such as `research`, `train-42`, and
   `example.invalid`.
3. Collect with Event messages redacted:

   ```sh
   queueflight snapshot job/train-42 -n research \
     --redact-event-messages \
     -o incident.json
   ```

4. Read the complete JSON manually. Search for organization names, URLs,
   registry names, paths, IP addresses, usernames, policy text, and identifiers.
5. Prefer rebuilding the case with QueueFlight-owned fixture constructors over
   editing a production-derived file.
6. State the exact expected outcome, stage, reason, confidence, and evidence.

Do not edit a sealed snapshot and invent a new digest. Repository scenarios are
generated from typed constructors so canonicalization and the digest are
reproducible.

## Repository layout

Each scenario under `testdata/scenarios/<name>/` contains exactly:

```text
README.md
snapshot.json
diagnosis.json
diagnosis.txt
```

The README states synthetic provenance, the expected diagnosis tuple, a local
reproduction command, and the absence of production data. JSON and text files
are generated; the scenario constructor and independent hardcoded expectation
are the review sources.

Add the constructor to `internal/testfixture/scenarios.go`, add an independent
expected tuple to `internal/testfixture/golden_test.go`, then regenerate:

```sh
make generate
make test-golden
make test-schema
```

`make test-golden` runs the generator in check-only mode. CI never silently
rewrites stale goldens.

## What reviewers check

- the scenario is one narrow behavior, not a bundle of unrelated failures;
- the subject and owner UIDs prove the intended lineage;
- resolution states match presence or absence of sanitized objects;
- current terminal/running state handles stale Events correctly;
- every finding links existing evidence;
- message-derived classifications preserve the relevant wording and are marked
  version-sensitive;
- no raw image, waiting-message, context, command, argument, environment, log,
  Secret, credential, or production identifier appears;
- the snapshot digest and both renderings are deterministic;
- the two public schemas accept the checked-in documents.

If a real Event phrase is necessary to test a parser, reduce it to the smallest
representative sanitized sentence and explain its upstream version. Never add a
broad parser fixture only because it makes a desired diagnosis pass.

## Diagnosis-gap issues

Use the diagnosis-gap issue template. Include QueueFlight, Kubernetes, and Kueue
versions; expected and actual diagnosis; and a sanitized snapshot only when you
have reviewed it. Confirm explicitly that no Secrets are attached. Never attach
a kubeconfig or raw Secret manifest.
