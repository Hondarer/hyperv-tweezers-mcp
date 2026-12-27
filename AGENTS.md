# AGENTS.md

Instructions for coding agents working in this repository. [docs/en/development.md](docs/en/development.md) describes the source layout and the design rules in detail (the [Japanese version](docs/ja/development.md) is authoritative).

## Structure

- `cmd/tweezers`, `internal/`: the MCP server in Go. It holds the tools, the VM allowlist, the permissions and the audit log.
- `worker/`: `tweezers-worker`, a trimmed single-file .NET 10 executable that calls the Hyper-V WMI provider. It checks no permissions.
- `internal/session` keeps the tools running for `tweezers call` (`internal/cli`), which agents without MCP use from a shell. The user starts the session and sets the permissions.
- `internal/guest`: runs `exec.ps1` in the Windows PowerShell 5.1 of the host for PowerShell Direct, one process per call, and connects to Linux guests with SSH. `internal/cred` keeps the guest accounts.
- `internal/vmfolder`: creates, checks and deletes the folders of the VMs that `vm_create` made. `internal/worker/mark.go` reads the mark in their notes.
- `internal/tools/help/*.md`: the text of `tweezers_help` and of the MCP resources, one file per topic. When a tool, an option or a limit changes, change it there too.
- The two executables talk with one JSON message per line. `internal/worker/protocol.go` and `worker/Protocol.cs` must match; raise the protocol version in both `protocol.go` and `Program.cs` when a change is not compatible.

## Build and test

- `make build` puts both executables into `dist/`. It fails and changes neither while one of them is in use, and so does `make clean`; ask the user to end what uses them, and do not stop it yourself. Run `go vet ./...` and `go test ./...` before reporting a change as complete.
- `make release VERSION=v20261223.0.0` packs the archive that the release workflow uploads when a GitHub release is published.
- After a change in `worker/`, run `make worker-test`. It works while `dist/` is in use. Trimming mistakes do not fail the build; they appear only when the published exe runs.
- `go test` also checks the documents: links, tool names, option names and the help topics.
- Tests do not use Hyper-V. Operate only a VM that the user named for testing, and never change its existing checkpoints.

## Rules

- Never write typed text, scripts or passwords to the audit log, to an error message or to standard error. Text and scripts may hold a password. Never put them on a command line either. `internal/tools/secret.go` lists the arguments that `tweezers call` refuses there.
- An elevated session must not write files, and must not follow links when it deletes images: programs that are not elevated can change its folder.
- Delete files of a VM only with `internal/vmfolder`: only in the folder that the mark of the VM names, only the kinds of files that Hyper-V creates, and never through a link. Never delete a VM without the mark.
- Check the policy in Go before a request reaches the worker, and record an operation before it is done.
- Write comments, tool descriptions and error messages in English.
- Write text files as UTF-8 without a BOM and with LF line endings. Scripts for Windows PowerShell 5.1 (`.ps1`) have a BOM.
- `README.md` holds both languages. Change both sections in the same commit.

## Documentation policy

Documents describe the current, final specification. History belongs in `docs/prompts/`.

This applies to `docs/ja/`, `docs/en/`, `README.md`, `docs/README.md`, and every `SKILL.md`.

### Language

- `docs/ja/` is authoritative and `docs/en/` is its translation, with the same headings, tables and code blocks. Edit the Japanese version first and reflect the same change in `docs/en/` in the same commit.
- `README.md` and `docs/README.md` hold both languages, English first.
- `SKILL.md`, `SECURITY.md`, this file and the help of the MCP server are in English only. Records in `docs/prompts/` are in Japanese only.

### What documents contain

- **Use cases**: what the feature is for and when to use it.
- **Procedures**: the steps, options, and commands to use it now.
- **Verified scope**: what has been verified, with the method (automated test, CI, real machine) and the environment (OS, product versions). List unverified items explicitly.
- **Limitations**: what is out of scope and known constraints.

### Section template

Each document in `docs/ja/` and `docs/en/` ends with `## 検証済みの範囲` (`## Verified scope`) and `## 制限` (`## Limitations`) instead of scattering verification notes across the body.

- **Verified scope**: use a three-column table (`対象 | 状態 | 方法と環境` in Japanese; `Target | Status | Method and environment` in English). Write only `検証済` / `未検証` (`Verified` / `Unverified`) in the status column.
- **Limitations**: use a bulleted list of out-of-scope items and known constraints.

### Style

The Japanese text, the notation and the captions follow the rules of [Hondarer/pub_markdown](https://github.com/Hondarer/pub_markdown) (docsfw). The rules are maintained there; this is a summary.

- Captions are separate lines, with a blank line between them and what they describe: `Table: ...` before a table, `Figure: ...` after a Mermaid diagram, `CodeBlock: ...` after a code block. A code fence holds only the name of the language.
- Use half-width parentheses, colons, letters and digits. Put a space between Japanese and Latin text, and between the words of a compound in katakana.
- Do not number headings. Draw file trees with ASCII characters, not with box-drawing characters.
- Details: [writing](https://github.com/Hondarer/pub_markdown/blob/main/docs/japanese-technical-writing-guideline.md), [notation](https://github.com/Hondarer/pub_markdown/blob/main/docs/text_style_jp.md), [table captions](https://github.com/Hondarer/pub_markdown/blob/main/docs/table-caption.md), [captions of figures and code blocks](https://github.com/Hondarer/pub_markdown/blob/main/docs/codeblock-caption.md).

If you have a copy of that repository, run `python bin/text_style_jp.py --dry-run FILE` on each Japanese document that you changed, and look at what it reports before you apply it with `--in-place`. CI does not run it.

### Links

- `README.md` and `docs/` are packed into the release archive. Their relative links may only point to files in it: `README.md`, `LICENSE`, `SECURITY.md`, `docs/README.md`, `docs/ja/` and `docs/en/`. Write the path of any other file as code, or link to it with its GitHub URL.
- Documents do not link to records in `docs/prompts/`; records may link to documents.

### What documents do not contain

- Dates of work, who confirmed what, or chronological narratives ("then", "subsequently").
- Log excerpts, timestamps, and investigation steps.
- Corrections of earlier text or descriptions of superseded behavior.

Dates and numbers that are part of the specification stay: supported versions, measured values with their environment, and example values.

### Updating

- When a result changes, rewrite the specification in place. Do not append a dated section.
- Record the history of a task in `docs/prompts/current/yymmdd-<topic>-<kind>.md`. `<kind>` is `overview`, `discussion`, `lightadr`, `design`, `backlog`, or `validation`.
- Move the records of a task from `docs/prompts/current/` to `docs/prompts/past/` when every item of its backlog has been resolved or carried over to another backlog. Approval of the deliverables alone is not the condition.
- Records in `docs/prompts/past/` are snapshots. Do not update them to match the current state. The only exception is a link that the link check (`internal/doclinks`, run by `go test`) reports: point it to the current file or heading, or turn it into inline code when the target cannot be found.
- Records in `docs/prompts/` are not the source of truth. When you look up a specification or rule, prefer the documents and treat the records as history.
