# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test
GOGET=$(GOCMD) get

# Binary name
BINARY_NAME=dedupphoto

# Source files
SOURCES=$(wildcard *.go)

# Versions of the check tools, kept here so CI and local runs match.
STATICCHECK=honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOCOGNIT=github.com/uudashr/gocognit/cmd/gocognit@v1.3.0
GOVULNCHECK=golang.org/x/vuln/cmd/govulncheck@v1.11.0

all: check build

# Every check CI runs. Run it before each commit.
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	$(GOCMD) vet ./...
	$(GOCMD) run $(STATICCHECK) ./...
	$(GOCMD) run $(GOCOGNIT) -over 15 .
	$(GOTEST) -race ./...
	$(GOCMD) run $(GOVULNCHECK) ./...

build:
	$(GOBUILD) -o /tmp/$(BINARY_NAME) -v

test:
	$(GOTEST) -v ./...

clean:
	$(GOCLEAN)
	rm -f $(BINARY_NAME)

run:
	$(GOBUILD) -o /tmp/$(BINARY_NAME) -v ./...
	/tmp/$(BINARY_NAME) $(ARGS)

.PHONY: all check build test clean run