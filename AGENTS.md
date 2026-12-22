# AGENTS.md

Instructions for coding agents working in this repository.

## Structure

- `cmd/tweezers`, `internal/`: the MCP server in Go. It holds the tools, the VM allowlist, the input permission and the audit log.
- `worker/`: `tweezers-worker`, a trimmed single-file .NET 10 executable that calls the Hyper-V WMI provider. It checks no permissions.
- The two talk with one JSON message per line. `internal/worker/protocol.go` and `worker/Protocol.cs` must match; raise the protocol version in both `protocol.go` and `Program.cs` when a change is not compatible.

## Build and test

- `make build` writes both executables to `dist/`. Run `go vet ./...` and `go test ./...` before reporting a change as complete.
- After a change in `worker/`, run `make worker-test`. Trimming mistakes do not fail the build; they appear only when the published exe runs.
- Tests do not use Hyper-V. Send input only to a VM that the user named for testing.

## Rules

- Never write typed text to the audit log, to an error message or to standard error. It may be a password.
- Check the policy in Go before a request reaches the worker, and record input before it is sent.
- Write comments, tool descriptions and error messages in English.
- Write text files as UTF-8 without a BOM and with LF line endings. Scripts for Windows PowerShell 5.1 (`.ps1`) have a BOM.
- `README.md` holds both languages. Change both sections in the same commit.

