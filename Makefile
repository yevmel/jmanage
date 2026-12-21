GO ?= go
BINARY := jmanage
BUILD_DIR := bin

.PHONY: build test lint fmt snapshot release-snapshot release clean

build:
	CGO_ENABLED=0 $(GO) build -trimpath -o $(BUILD_DIR)/$(BINARY) ./cmd/jmanage

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed; go vet passed"; \
	fi

fmt:
	$(GO) fmt ./...

snapshot: release-snapshot

release-snapshot:
	goreleaser release --snapshot --clean

release:
	goreleaser release --clean

clean:
	rm -rf $(BUILD_DIR) dist
