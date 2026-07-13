.PHONY: fmt fmt-check vet test build build-kubectl-plugin verify

GO ?= go
BINARY ?= bin/queueflight
KUBECTL_PLUGIN_BINARY ?= bin/kubectl-queueflight

fmt:
	@files="$$(find . -name '*.go' -not -path './vendor/*')"; \
	if [ -n "$$files" ]; then gofmt -w $$files; fi

fmt-check:
	@test -z "$$(gofmt -l .)"

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

build:
	@mkdir -p "$$(dirname $(BINARY))"
	$(GO) build -trimpath -o $(BINARY) ./cmd/queueflight

build-kubectl-plugin:
	@mkdir -p "$$(dirname $(KUBECTL_PLUGIN_BINARY))"
	$(GO) build -trimpath -o $(KUBECTL_PLUGIN_BINARY) ./cmd/queueflight

verify: fmt-check vet test build
