.PHONY: check fmt vet lint test spec

check: fmt vet lint test

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w ." && exit 1)

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -race ./...

# Copy the API contract from a checkout of the monorepo:
#   make spec MONOREPO=/path/to/checkout
spec:
	@test -n "$(MONOREPO)" || (echo "usage: make spec MONOREPO=/path/to/checkout" && exit 1)
	scripts/sync-spec.sh "$(MONOREPO)"
