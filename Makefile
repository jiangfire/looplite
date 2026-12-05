.PHONY: run build build-mcp test vet fmt coverage clean

GOCACHE ?= /tmp/looplite-gocache
# go.mod requires go >= 1.26.11.

# run starts the platform from source.
run:
	GOCACHE=$(GOCACHE) go run ./cmd/looplite

# build writes the platform binary.
build:
	mkdir -p bin
	GOCACHE=$(GOCACHE) go build -o bin/looplite ./cmd/looplite

# build-mcp writes the MCP exit.
build-mcp:
	mkdir -p bin
	GOCACHE=$(GOCACHE) go build -o bin/looplite-mcp ./cmd/looplite-mcp

# test runs the whole suite.
test:
	GOCACHE=$(GOCACHE) go test -p=16 ./... -count=1 -timeout=4m

vet:
	GOCACHE=$(GOCACHE) go vet ./...

fmt:
	gofmt -l -w ./cmd ./internal ./docs

# coverage reports the statement coverage of the Go packages.
coverage:
	mkdir -p bin
	GOCACHE=$(GOCACHE) go test -p=16 ./... -count=1 -timeout=4m -coverprofile=bin/coverage.out
	go tool cover -func=bin/coverage.out

clean:
	rm -rf bin
