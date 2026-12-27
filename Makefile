VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# MSBuild would read VERSION from the environment and reject a tag name such as v1.0.0.
unexport VERSION
LDFLAGS := -s -w -X github.com/hondarer/hyperv-tweezers-mcp/internal/version.Version=$(VERSION)

STAGING := dist/staging
PLACE := go run ./scripts/place $(STAGING) dist

.PHONY: all build tweezers worker staged-tweezers staged-worker worker-test release test vet clean

all: vet test build worker-test

# Build both executables into dist/. tweezers finds the worker next to itself. They are built in dist/staging/ first:
# while an agent uses those in dist/, "place" fails and leaves both as they are.
build: staged-tweezers staged-worker
	$(PLACE) tweezers.exe tweezers-worker.exe

tweezers: staged-tweezers
	$(PLACE) tweezers.exe

worker: staged-worker
	$(PLACE) tweezers-worker.exe

staged-tweezers:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(STAGING)/tweezers.exe ./cmd/tweezers

staged-worker:
	dotnet publish worker/tweezers-worker.csproj -c Release -o $(STAGING) -p:InformationalVersion=$(VERSION)

# Trimming mistakes appear only when the published exe runs, so this runs it. It needs no Hyper-V, and leaves the
# executables in dist/ alone.
worker-test: staged-worker
	./$(STAGING)/tweezers-worker.exe --self-test

# Pack both executables into dist/release/ (needs PowerShell 7).
release: build worker-test
	pwsh -NoProfile -File scripts/release.ps1 -Version $(VERSION)

test:
	go test ./...

vet:
	go vet ./...

# rm deletes executables even while they run. A running server could not start its worker any more.
clean:
	go run ./scripts/place -check dist
	rm -rf dist worker/bin worker/obj
