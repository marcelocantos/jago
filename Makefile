# Shared by several roles: add targets, do not rewrite others'.
.PHONY: all build test vet

all: build

build:
	go build ./...

vet:
	go vet ./...

test:
	go test ./...
