.PHONY: fmt fmt-check vet test test-race test-golden test-schema test-e2e lint vulncheck llms-check build build-kubectl-plugin benchmark generate verify

GO ?= go
BINARY ?= bin/queueflight
KUBECTL_PLUGIN_BINARY ?= bin/kubectl-queueflight
STATICCHECK_VERSION ?= v0.7.0
GOVULNCHECK_VERSION ?= v1.6.0

fmt:
	@files="$$(find . -name '*.go' -not -path './vendor/*')"; \
	if [ -n "$$files" ]; then gofmt -w $$files; fi

fmt-check:
	@test -z "$$(gofmt -l .)"

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

test-golden:
	$(GO) test -count=1 ./internal/testfixture
	$(GO) run ./internal/testfixture/cmd/generate --root . --check

test-schema:
	$(GO) test -count=1 ./schemas

test-e2e:
	./hack/e2e-kind.sh

lint:
	$(GO) run honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION) ./...

vulncheck:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

llms-check:
	./hack/generate-llms-full.sh --check

build:
	@mkdir -p "$$(dirname $(BINARY))"
	$(GO) build -trimpath -o $(BINARY) ./cmd/queueflight

build-kubectl-plugin:
	@mkdir -p "$$(dirname $(KUBECTL_PLUGIN_BINARY))"
	$(GO) build -trimpath -o $(KUBECTL_PLUGIN_BINARY) ./cmd/queueflight
benchmark:
	$(GO) test -run '^$$' -bench . -benchtime=1x \
		./internal/diagnose ./internal/messageparse ./internal/report ./internal/snapshot

generate:
	$(GO) generate ./...
	$(GO) run ./internal/testfixture/cmd/generate --root . --write
	./hack/generate-llms-full.sh --write

verify: fmt-check vet test test-race test-golden test-schema lint vulncheck llms-check build build-kubectl-plugin
