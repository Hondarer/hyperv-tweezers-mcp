# tweezers Development Guide

> [!NOTE]
> This is a translation. The [Japanese version](../ja/development.md) is authoritative if the two differ.

This guide covers building `tweezers`, its source layout, the design rules, testing and releasing.

## Contents

- [Development environment](#development-environment)
- [Building](#building)
- [Source layout](#source-layout)
- [Design rules](#design-rules)
- [Adding a tool](#adding-a-tool)
- [Changing the help](#changing-the-help)
- [Testing](#testing)
- [CI](#ci)
- [Releases](#releases)
- [Dependencies](#dependencies)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## Development environment

Table: Tools for development

| Tool | Purpose |
| --- | --- |
| Go 1.26 or later | Building and testing `tweezers.exe` |
| .NET 10 SDK | Building `tweezers-worker.exe` |
| GNU Make | Running the build steps |
| PowerShell 7 | Creating the zip for a release |

Run the `Makefile` from a shell that has `sh`, such as Git Bash. Building and testing do not need Hyper-V.

## Building

Table: Targets of make

| Target | What it does |
| --- | --- |
| `make` | Static checks, tests, the build and the self-test of `tweezers-worker.exe` |
| `make build` | Build `tweezers.exe` and `tweezers-worker.exe` and put them into `dist/` |
| `make tweezers`, `make worker` | Build only one of them and put it into `dist/` |
| `make test` | Run the Go tests |
| `make vet` | Run the static checks for Go |
| `make worker-test` | Build `tweezers-worker.exe` in `dist/staging/` and run its self-test. It is not put into `dist/` |
| `make release VERSION=v20261223.0.0` | Write the zip for a release and `SHA256SUMS` to `dist/release/` |
| `make clean` | Delete the build outputs. While an executable in `dist/` is in use, it fails and deletes nothing |

The executables are built in `dist/staging/` and put into `dist/` after a check that neither of them is in use. While an agent or a session uses those in `dist/`, the build fails and replaces neither: if only one were new, different versions would run together. End the agents and sessions that use them, and run it again. The error tells the PIDs and the start times of the processes that use them.

`VERSION` is the version in both executables. `tweezers version` prints it, and [tweezers doctor](reference.md#doctor) compares the two. Without it, the result of `git describe` is used.

## Source layout

```text
cmd/tweezers/          command line, start of the server, register, session, credential, doctor
internal/audit/        audit log
internal/cli/          use from a shell (tools and call)
internal/cred/         Windows Credential Manager
internal/doclinks/     checks of the documents (tests only)
internal/doctor/       diagnosis (shared by the command and the tool)
internal/guest/        scripts and copies in guests (PowerShell Direct and SSH)
internal/job/          job object that ends the child processes together
internal/keys/         reading key names
internal/policy/       permission checks
internal/session/      socket and files of the sessions
internal/tools/        MCP tools and help
internal/tools/help/   text of the help (English, one file per topic)
internal/version/      version
internal/vmfolder/     creating, checking and deleting the folders of the created VMs
internal/vmlock/       taking turns with a VM (shared by the processes of a user)
internal/worker/       communication with tweezers-worker
worker/                tweezers-worker (C#)
scripts/place/         puts the built executables into dist/
scripts/release.ps1    creates the zip for a release
```

CodeBlock: Source layout

Hyper-V is operated by the .NET program `tweezers-worker.exe`, which uses the management interface of Hyper-V (WMI) through `System.Management`.

The two executables send each other one JSON object per line over standard input and output. Each request gets one response, but a slow operation sends lines such as `{"id":7,"progress":50}` before it. The types in `internal/worker/protocol.go` and `worker/Protocol.cs` must match. After an incompatible change, raise the version in both `protocol.go` and `worker/Program.cs`.

`internal/guest/guests.go` asks `tweezers-worker` for the kernel of the guest, and chooses PowerShell Direct for Windows and SSH for Linux. The layers above do not see the difference.

To copy a file to or from a Windows guest, `internal/guest/copy.go` runs `copy.ps1` in the Windows PowerShell 5.1 of the host. The file goes over standard input and output in parts of about 1 MB, each a line of Base64. Each line waits for its answer, so neither side holds a long queue.

`internal/guest/ssh.go` connects to Linux guests over a Hyper-V socket or TCP. Scripts, paths and passwords all go through standard input. The fixed commands that run in the guest are in `shell.go` (scripts) and `shellcopy.go` (copies), in a form that means the same in every login shell.

## Design rules

- **Check permissions in Go**: a request goes to `tweezers-worker` only after the check in `internal/policy`. `tweezers-worker` checks no permissions.
- **Record first, then operate**: what cannot be written to the audit log is not done.
- **Keep secrets inside**: never write typed text, scripts, copied contents or passwords to the audit log, errors, standard error or a command line. Do not quote the value of a wrong argument in an error either. `internal/tools/secret.go` lists the arguments that may hold a password, and `call` does not take them from the command line.
- **Check the arguments before the SDK**: errors of the Go SDK quote the values that were passed and the names of unknown arguments. `internal/tools/args.go` compares the arguments with the input schema before the tool runs, returns an error without values and records it. `call` uses the same code.
- **An elevated session writes no files**: programs that are not elevated can change the folder of the sessions. `call` writes the images, and the session deletes only images, with `os.Root`, which follows no links.
- **An elevated process copies no files**: files of the host must not be read or written with elevated rights. If it cannot be determined whether the process is elevated, copying is refused too.
- **Stay in the permitted folders**: copies read and write with `os.Root`. For an ISO, the path of the opened file is asked from Windows and checked. Both keep links from leading outside.
- **Check first, then give the name**: the receiver of a copy writes under a temporary name and compares the SHA-256 before it renames the file.
- **Know the other end before sending a password**: SSH signs in only over a Hyper-V socket, or after the server showed the stored key. Each call signs in once. After a refusal, no other way is tried, so that the host is not locked out.
- **Stop Linux scripts over another connection**: signals of SSH do not reach a script that runs with `sudo`, and closing the connection does not stop a script.
- **Only the diagnosis tells wrong values of permissions**: that a value of `--allow-vm` was not found is returned only by `tweezers_doctor` and `tweezers doctor`. The other tools and the help do not tell VMs that are not allowed from VMs that do not exist.
- **List tools that are not permitted too**: the error of a call tells which option is needed. They are left out only if the user adds `--hide-disabled-tools`.
- **Answer within 50 seconds**: some agents give up after 60. A tool that can take longer does its work with `run` of `internal/tools/operations.go`, which returns a number and lets the work go on.
- **No `structuredContent` for the tools that return the screen**: some agents drop the image when it is there. The JSON is a text in `content`.
- **Do not delete what was there before**: only checkpoints and VMs with the mark of `tweezers` can be deleted.
- **Put the ID in the mark**: when a VM is copied, its notes are copied too. A mark with another ID is ignored, so that a copied VM is not deleted. The ID is not known before the VM is created, so it is created with a preliminary mark, which is replaced after all settings are done. A VM with the preliminary mark cannot be used.
- **Choose the files to delete by their kind**: only `internal/vmfolder` deletes files of VMs. It deletes only virtual disks and files of Hyper-V in the folder of the VM, and follows no links. If there is a read-only file or a template, the deletion is refused before the VM is removed, because the user may use the disk of a created VM as a template.
- **Keep the parent disk unchanged**: if the parent of a differencing disk changes, the VM breaks. Hyper-V does not always notice this, so templates that are not read-only or are differencing disks themselves are refused.
- **Create one VM at a time**: if another process created one between the count and the creation, the limit would be exceeded. `internal/vmlock` makes the processes of a user take turns.
- **Do not send the account of a template over a network**: the key of the server of a new VM is not stored. In Linux guests, the account is used only over a Hyper-V socket, where the other end is certain.
- **Write in English**: comments, tool descriptions, errors and the help are in English. `AGENTS.md` in the repository defines how to write documents.

## Adding a tool

1. If needed, add an operation to `worker/`, and change `internal/worker/protocol.go` and `worker/Protocol.cs`.
2. Register the tool in `internal/tools/` with `addTool`, with its input type, description and annotations. Describe the arguments in the `jsonschema` tags, and pass choices and ranges to `addTool` (`oneOf`, `between` and others), using the constants of the code. Give no choices or ranges for arguments that may hold a secret: the connecting program might show an error that quotes the value.
3. Check the permission and record the call with `admit`. If a new permission is needed, add an option to `internal/policy` and `cmd/tweezers/main.go`. Tell in `offers` of `internal/tools/tools.go` which permission the tool needs.
4. Add tests for a call that is not permitted, for wrong arguments and for a record that cannot be written.
5. Add it to the table in `internal/tools/help/overview.md` and to the topics it belongs to.
6. Change `docs/ja/tools.md`, `docs/ja/reference.md` and `README.md`, and reflect the change in the translation in the same commit.

`go test` fails if a tool name or an option name is missing in the documents or the help.

## Changing the help

`tweezers_help` and the MCP resources return the same files in `internal/tools/help/`.

- `internal/tools/help.go` builds the table of limits from the constants in the code. Copies in the text would differ after a change of a constant.
- The values of `--allow-vm` are left out. They would tell names that `vm_list` does not return, such as those of VMs that do not exist. Checking the values is the task of `tweezers_doctor`.
- To add a topic, add the file, and add the topic to `helpTopics`, to the description of the argument `topic`, and to the table of topics in `overview.md`.
- Keep a topic within 19300 bytes.

## Testing

```shell
go vet ./...
go test ./...
make worker-test
```

CodeBlock: Checks to run after a change

Table: What the tests cover

| Target | Content |
| --- | --- |
| `cmd/tweezers` | Output and exit codes of the command line; output of `register`; tool and option names in the documents |
| `internal/tools` | Permissions, records and argument checks of the tools; the input schemas; the order of concurrent inputs; numbers, results and stopping of long operations; progress notifications; waiting; regions of the screen; changes of the configuration; paths of ISO files; the help |
| `internal/doctor` | The items of the diagnosis, and that the names of VMs that are not allowed do not appear |
| `internal/session` | Starting and ending sessions, permissions of the folder, deleting images |
| `internal/cli` | Permissions and audit log through a session, conversion of arguments, saving images, exit codes, no secrets in errors |
| `internal/doclinks` | Links in the documents |
| `internal/cred` | Storing, reading and deleting in Windows Credential Manager |
| `internal/guest` | Output, errors and exit codes of scripts, and the limit of the output. For copies: equal contents, replacing, the limit, stopping, and deleting temporary files. Scripts run in another process on the host instead of a guest. For SSH, a server for tests is used: the order of the addresses, the check of the server key, the number of sign-ins, what `sudo` receives, and stopping |
| `internal/policy` | Comparing the names and IDs of VMs, permitting some of the actions, folders, switches and limits, permitting created VMs and templates |
| `internal/vmfolder` | Creating and checking the folders of the created VMs, choosing the files to delete, following no links |
| `internal/vmlock` | Waiting for calls of the same process and of another one |
| `internal/worker` | Communication with `tweezers-worker`, progress lines, order of the requests, time limits, canceled calls, conversion of the screen |
| `scripts/place` | Replacing both, telling whether they are in use, the processes named in the error, and leaving both as they were when one is in use or a step fails |
| `make worker-test` | WMI calls of the published `tweezers-worker.exe`, telling the kind of the guest, finding the checkpoint that was created, comparing screens, and handling the configuration and DVD drives |

The build of `tweezers-worker.exe` removes code that is not used (trimming). If it removes too much, the build still succeeds and only running it fails. Always run `make worker-test` after a change in `worker/`.

There are no automated tests that use Hyper-V. For a check on a real machine, operate only the VM chosen for testing, and do not change its existing checkpoints. To return the VM to its earlier state, create a new checkpoint first, and apply and delete it at the end.

### Checks of the documents

`internal/doclinks` checks the relative links and the links to headings in every Markdown file. It fails in these cases.

- The file or heading of a link does not exist.
- A document links to `docs/prompts/`.
- A relative link in `README.md` or `docs/` points to a file that is not in the zip of a release.

`docs/prompts/` holds the records of discussions and decisions. The current specification is in `docs/ja/`, which includes the original of this document.

## CI

`.github/workflows/ci.yml` runs the static checks, the tests, the build of both executables and the self-test on Windows, for pushes to `main` and for pull requests. The parallel job `race` runs the same tests with `go test -race`, which looks for data races between concurrent operations.

To run `go test -race ./...` yourself, you need a C compiler such as gcc of mingw-w64, and the environment variable `CGO_ENABLED=1`.

## Releases

Versions have the form `vYYYYMMDD.N.N`. The date is the day of the release in Japan time. Raise the numbers after it for further releases on the same day, or to show a difference in content.

1. Check that the CI of `main` succeeded.
2. Publish a release on GitHub with a new tag on a commit of `main`. Write the notes in English and then in Japanese, with incompatible changes at the top.
3. `.github/workflows/release.yml` tests, builds, and attaches the zip and `SHA256SUMS` to the release.
4. Check the attached files.

```shell
sha256sum -c SHA256SUMS
gh attestation verify hyperv-tweezers-mcp-<version>-windows-amd64.zip --repo Hondarer/hyperv-tweezers-mcp
```

CodeBlock: Checking the release files

The workflow has two jobs. The build job has no write access. The upload job takes the result of the build, creates the build provenance attestation and attaches the files to the release.

Table: Content of the zip

| Path | Content |
| --- | --- |
| `tweezers.exe`, `tweezers-worker.exe` | Executables |
| `README.md`, `LICENSE`, `SECURITY.md` | Overview, license, how to report a vulnerability |
| `docs/README.md`, `docs/ja/`, `docs/en/` | Documents |
| `licenses/` | Licenses of the dependencies in the executables |

To create the zip locally, run `make release VERSION=v20261223.0.0`.

## Dependencies

Table: Direct dependencies

| Dependency | Purpose |
| --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | Official Go SDK for MCP |
| `github.com/google/jsonschema-go` | Input schemas and checking the arguments. The Go SDK uses it too |
| `github.com/Microsoft/go-winio` | Connecting to Hyper-V sockets |
| `golang.org/x/crypto` | SSH connections and reading private keys |
| `golang.org/x/sys` | Calls of the Windows API (credentials, elevation, paths of files, table of IP addresses) |
| `golang.org/x/term` | Entering passwords, telling whether there is a terminal |
| `System.Management` (NuGet) | WMI calls |

`.github/dependabot.yml` checks the Go modules, GitHub Actions and NuGet packages every week and creates pull requests for updates. Review the difference and wait for the CI to succeed before merging.

## Verified scope

Table: Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Build, tests and self-test | Verified | CI (`windows-latest`) and Windows 11 |
| `make build`, `make worker-test` and `make clean` while the executables in `dist/` are in use | Verified | Automated tests and Windows 11 |
| Looking for data races | Verified | CI (`windows-latest`). Not checked on a local machine |
| Creating a release and its build provenance | Verified | GitHub Actions |
| Building on systems other than Windows | Unverified | None |

## Limitations

- The tests run only on Windows, because some packages use the Windows API.
- There are no automated tests that operate Hyper-V.
