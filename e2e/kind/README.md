# QueueFlight Kind end-to-end tests

These tests are optional because they create and delete a disposable Kind
cluster. The ordinary `go test ./...` run reports them as skipped unless
`QUEUEFLIGHT_E2E=1` is set.

Run the pinned harness from the repository root:

```sh
./hack/e2e-kind.sh
```

The harness requires a running Docker daemon and these exact client versions:

- Kind `v0.32.0`;
- kubectl `v1.36.1`.

It uses
`kindest/node:v1.36.1@sha256:3489c7674813ba5d8b1a9977baea8a6e553784dab7b84759d1014dbd78f7ebd5`.
Kueue v0.18.3 tests Kubernetes 1.34.8, 1.35.5, and 1.36.1, and defaults its
common Kind tests to 1.36.1. Kind v0.32.0 publishes the selected 1.36.1 image
for both amd64 and arm64.

The official Kueue v0.18.3 `manifests.yaml` release asset is downloaded over
HTTPS and accepted only when its SHA-256 digest is
`d605eec48cc2c557ba5f3f66111af1f1265368dab1497eacc2292a140b023737`.
After verification, the harness replaces the manifest's controller tag with
the same release's multi-platform image digest
`sha256:f0a6e65d300269ef525a07fdde8ce73df551856d881d1f0aadcf440dc6ea0b5a`.
Scenario Pods use the multi-platform agnhost 2.53 digest
`sha256:99c6b4bb4a1e1df3f0b3752168c89358794d02258ebebc26bf21c29399011a85`.
To avoid a network download, set `QUEUEFLIGHT_KUEUE_MANIFEST` to a local copy
with that exact digest.

The scenarios cover:

1. an admitted Job whose Pod reaches Running;
2. a Job whose referenced LocalQueue is absent;
3. a Job waiting while another admitted Job consumes all queue quota;
4. an admitted Job whose Pod requests an extended resource absent from every
   node, producing a real kube-scheduler `FailedScheduling` event.

The harness never uses the current kubectl context. It gives Kind a temporary
kubeconfig, passes that path to every kubectl and QueueFlight invocation,
removes common cloud-credential variables from child-process environments,
uses a unique cluster and namespace, and deletes the cluster on exit. Failure
diagnostics contain only synthetic resources from that disposable cluster and
do not fetch Pod logs or Secrets.

Ordinary `go test ./...` skips cluster creation while the opt-in variable is
unset. With opt-in enabled, the Go test prints an explicit skip reason if Docker
or a required tool is unavailable. The documented `./hack/e2e-kind.sh` entry
point instead exits nonzero with a “not executed” message when preflight fails;
this prevents an explicit E2E request from looking like a pass. Once execution
starts, a mismatched Kind or kubectl version is a failure because it no longer
represents the pinned environment.

Upstream references:

- <https://github.com/kubernetes-sigs/kueue/blob/v0.18.3/Makefile-test.mk>
- <https://github.com/kubernetes-sigs/kueue/releases/tag/v0.18.3>
- <https://github.com/kubernetes-sigs/kind/releases/tag/v0.32.0>
