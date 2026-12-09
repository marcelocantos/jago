# Shared by several roles: add targets, do not rewrite others'.
# A go.work in the parent directory does not list this module.
export GOWORK := off

.PHONY: all build test vet

all: build

build:
	go build ./...

vet:
	go vet ./...

test:
	go test ./...
