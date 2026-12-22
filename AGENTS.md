# AGENTS.md

Instructions for coding agents working in this repository.

## Structure

- `cmd/tweezers`, `internal/`: the MCP server in Go. It holds the tools, the VM allowlist, the permissions and the audit log.
- `worker/`: `tweezers-worker`, a trimmed single-file .NET 10 executable that calls the Hyper-V WMI provider. It checks no permissions.
- `internal/guest`: runs `exec.ps1` in the Windows PowerShell 5.1 of the host for PowerShell Direct, one process per call. `internal/cred` keeps the guest accounts.
- The two executables talk with one JSON message per line. `internal/worker/protocol.go` and `worker/Protocol.cs` must match; raise the protocol version in both `protocol.go` and `Program.cs` when a change is not compatible.

## Build and test

- `make build` writes both executables to `dist/`. Run `go vet ./...` and `go test ./...` before reporting a change as complete.
- `make release VERSION=v1.2.3` packs the archive that the release workflow uploads when a GitHub release is published.
- After a change in `worker/`, run `make worker-test`. Trimming mistakes do not fail the build; they appear only when the published exe runs.
- Tests do not use Hyper-V. Operate only a VM that the user named for testing, and never change its existing checkpoints.

## Rules

- Never write typed text, scripts or passwords to the audit log, to an error message or to standard error. Text and scripts may hold a password. Never put them on a command line either.
- Check the policy in Go before a request reaches the worker, and record an operation before it is done.
- Write comments, tool descriptions and error messages in English.
- Write text files as UTF-8 without a BOM and with LF line endings. Scripts for Windows PowerShell 5.1 (`.ps1`) have a BOM.
- `README.md` holds both languages. Change both sections in the same commit.

