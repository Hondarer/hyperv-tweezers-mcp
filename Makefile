VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# MSBuild would read VERSION from the environment and reject a tag name such as v1.0.0.
unexport VERSION
LDFLAGS := -s -w -X github.com/hondarer/hyperv-tweezers-mcp/internal/version.Version=$(VERSION)

.PHONY: all build tweezers worker worker-test release test vet clean

all: vet test build worker-test

# Build both executables into dist/. tweezers finds the worker next to itself.
build: tweezers worker

tweezers:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o dist/tweezers.exe ./cmd/tweezers

worker:
	dotnet publish worker/tweezers-worker.csproj -c Release -o dist

# Trimming mistakes appear only when the published exe runs, so this runs it. It needs no Hyper-V.
worker-test: worker
	./dist/tweezers-worker.exe --self-test

# Pack both executables into dist/release/ (needs PowerShell 7).
release: build worker-test
	pwsh -NoProfile -File scripts/release.ps1 -Version $(VERSION)

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf dist worker/bin worker/obj
