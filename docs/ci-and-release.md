# CI and release preparation

QueueFlight's GitHub workflows use only repository contents and public upstream
artifacts. They do not receive a kubeconfig, cloud credential, registry token,
SSH key, or production cluster access. Each job starts with `contents: read`
unless a narrower or explicitly documented permission is required.

## Verification workflows

The workflow set keeps these concerns separate:

- formatting, vet, unit tests, race tests, and both binary names;
- pinned staticcheck and govulncheck;
- schemas, goldens, and generated files;
- CodeQL and pull-request dependency review;
- a manually triggered, disposable pinned Kind E2E run;
- a GoReleaser snapshot that cannot publish.

Checkout never persists GitHub credentials. The release dry run has only
`contents: read`, receives no token, validates the GoReleaser configuration,
and passes both `--snapshot` and `--skip=publish`.

## Immutable action pins

Pins were resolved from the official release tags on 2026-07-13.

| Action | Release | Commit |
| --- | --- | --- |
| `actions/checkout` | v7.0.0 | `9c091bb21b7c1d1991bb908d89e4e9dddfe3e0` |
| `actions/setup-go` | v6.5.0 | `924ae3a1cded613372ab5595356fb5720e22ba16` |
| `github/codeql-action` | v4.37.0 | `99df26d4f13ea111d4ec1a7dddef6063f76b97e9` |
| `actions/dependency-review-action` | v5.0.0 | `a1d282b36b6f3519aa1f3fc636f609c47dddb294` |
| `goreleaser/goreleaser-action` | v7.2.3 | `f06c13b6b1a9625abc9e6e439d9c05a8f2190e94` |

The GoReleaser action downloads exactly v2.17.0. The workflow downloads the
official Syft v1.46.0 Linux amd64 archive and verifies its fixed SHA-256 before
use. Kind v0.32.0 and the kubectl v1.36.1 Linux amd64 binary are pinned by
version and a checked-in upstream checksum. The Kubernetes node image, Kueue
manifest/controller image, and synthetic workload image are also content-pinned
in the E2E harness.

## Updating a pin

1. Start from an official action or tool release, not a moving major tag or a
   third-party pin list.
2. Resolve an action tag to its peeled commit and verify that commit against the
   official release. Review runtime and runner requirements.
3. For downloaded tools, record the exact version and the publisher's checksum.
4. Update every use of the SHA, its release comment, this table, and any
   tool-specific checksum in one pull request.
5. Run actionlint, GoReleaser configuration validation, normal repository
   verification, dependency review, and CodeQL before merging.

All pinned actions currently use the Node 24 runtime. GitHub-hosted runners meet
their requirements; a future move to self-hosted runners must first verify the
minimum runner versions documented by each action.

## Release artifacts

`.goreleaser.yaml` builds `queueflight` for Linux, macOS, and Windows on amd64
and arm64 with CGO disabled. It injects the version, full commit, commit date,
and dirty state, normalizes archive timestamps to the commit, creates tarballs
(ZIP on Windows), writes SHA-256 checksums, and asks pinned Syft to create an
SBOM for every archive. Checked-in `CHANGELOG.md` is the release-note source.

The repository deliberately contains no publishing workflow. The automated
release job is a snapshot dry run only; it uploads nothing and creates no tag,
release, package metadata, container image, or package-manager manifest. Follow
the manual [launch checklist](launch-checklist.md) only after reviewing the
exact commit and generated artifacts.

The timestamp normalization applies to the binaries and archive members. Syft
v1.46.0 includes a scan creation time and a generated SPDX namespace in each
SBOM, so SBOM bytes—and therefore the aggregate `checksums.txt` that covers
them—are not promised to match across separate runs. Checksums remain valid for
the artifacts from the run that produced them; this exception must be reviewed
again when Syft is updated.
