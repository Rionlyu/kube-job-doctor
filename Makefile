.PHONY: fmt fmt-check vet test build verify

GO ?= go
BINARY ?= bin/queueflight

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

verify: fmt-check vet test build

