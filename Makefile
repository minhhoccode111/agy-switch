BINARY := agy-switch
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build test vet fmt format install clean linter-golangci

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) .

test:
	go test -race ./...

vet:
	go vet ./...

linter-golangci:
	golangci-lint run

format:
	gofmt -w .

fmt: format

install:
	go install -ldflags "$(LDFLAGS)" .

clean:
	rm -rf bin
