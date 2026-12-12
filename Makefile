VERSION ?= 0.2.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo local)
LDFLAGS := -s -w -X github.com/dsdashun/wsctl/internal/cli.Version=$(VERSION) -X github.com/dsdashun/wsctl/internal/cli.Commit=$(COMMIT)

.PHONY: build install test check-docs parity build-all clean

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o wsctl ./cmd/wsctl

install:
	CGO_ENABLED=0 go install -ldflags "$(LDFLAGS)" ./cmd/wsctl

test:
	go test -count=1 -race ./...

check-docs: build
	./wsctl check --strict

parity: build
	python3 scripts/parity_check.py --wsctl ./wsctl --repo ../data-platform-workspace --today 2026-12-02

build-all:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/wsctl-linux-amd64 ./cmd/wsctl
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dist/wsctl-darwin-arm64 ./cmd/wsctl
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o dist/wsctl-windows-amd64.exe ./cmd/wsctl

clean:
	rm -rf wsctl dist
