# Launch checklist

This file records external, manual tasks. They were not performed by the v0.1
implementation run and must not be inferred from files in this repository.

## Identity and repository

- [ ] Verify project-name and trademark conflicts with appropriate searches and
      advice.
- [ ] Confirm control of `jobdoctor.dev` before freezing or publishing the
      `jobdoctor.dev/v1alpha1` API group and schema identifiers. If that domain
      will not be controlled by the project, replace the API group before v0.1.
- [ ] Create the GitHub repository under the intended owner.
- [ ] Set the repository description to:

  ```text
  Read-only, evidence-backed diagnostics for stuck Kubernetes Jobs and Kueue Workloads.
  ```

- [ ] Add only accurate topics:

  ```text
  kubernetes
  kueue
  batch
  mlops
  gpu
  scheduling
  troubleshooting
  observability
  golang
  kubectl-plugin
  ```

  These are descriptive terms, not ownership or automatic-discoverability
  claims.

- [ ] Enable GitHub Discussions if maintainers are prepared to moderate them.
- [ ] Confirm `CODEOWNERS`, issue forms, pull-request template, license, notice,
      citation metadata, and Contributor Covenant attribution render correctly.

## Security and governance

- [ ] Enable GitHub private vulnerability reporting.
- [ ] Configure branch protection/rulesets for signed commits, required reviews,
      and required status checks.
- [ ] Review Actions permissions and keep the default token read-only unless a
      documented job needs more.
- [ ] Configure Dependabot or another reviewed dependency-update process.
- [ ] Verify no workflow receives production kubeconfig, cloud, registry, or SSH
      credentials.
- [ ] Run CodeQL, govulncheck, dependency review, schema/generated checks, and an
      independent branch review on the exact release commit.

## Release readiness

- [ ] Run every command in the execution plan's required verification section.
- [ ] Run the pinned Kind E2E harness on both amd64 and arm64 when practical;
      record actual execution rather than treating a skip as a pass.
- [ ] Inspect archives, checksums, SBOMs, version output, completions, and the
      kubectl-plugin-named binary from the GoReleaser snapshot.
- [ ] Update `CHANGELOG.md` with reviewed release notes and replace development
      citation metadata only when the release date is real.
- [ ] Create the first signed tag and GitHub release manually after review.
- [ ] Do not publish package-manager metadata, container images, or download URLs
      until the corresponding immutable artifacts exist.
- [ ] Consider Krew submission only after stable public artifacts and upgrade
      behavior exist.

## Adoption hygiene

- [ ] Verify documentation links against the published repository.
- [ ] Ask early users for sanitized, consented feedback; do not invent users,
      logos, testimonials, benchmarks, or adoption claims.
- [ ] Keep `llms.txt`, `llms-full.txt`, the public skill, and JSON Schemas
      accurate, but do not claim that models endorse, train on, or automatically
      recommend Job Doctor.
