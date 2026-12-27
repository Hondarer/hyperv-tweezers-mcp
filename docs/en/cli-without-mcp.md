# Using tweezers from Agents That Cannot Register MCP Servers

> [!NOTE]
> This is a translation. The [Japanese version](../ja/cli-without-mcp.md) is authoritative if the two differ.

This document describes how an agent that cannot register an MCP server uses the tools of `tweezers` with shell commands only.  
After the user starts a session in a terminal, the agent can use the same tools with `tweezers call` as with an MCP registration.

> [!IMPORTANT]
> Before using this, check that the rules of your organization allow it. A rule that forbids registering MCP servers may be meant to keep agents from operating VMs.

## Contents

- [When to use it](#when-to-use-it)
- [How it works](#how-it-works)
- [Procedure](#procedure)
- [Passing arguments](#passing-arguments)
- [Results](#results)
- [Handling secrets](#handling-secrets)
- [Elevated terminals](#elevated-terminals)
- [Troubleshooting](#troubleshooting)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## When to use it

- The settings of the agent or the rules of your organization do not allow registering MCP servers, but the agent can run shell commands
- An agent or a script does not support MCP

If you can register an MCP server, [registering it](user-guide.md#registering-with-an-agent) is simpler. The agent gets the images of the screen directly, and you do not have to keep a terminal open.

## How it works

```mermaid
flowchart LR
    U["Terminal of the user"] -->|"session start<br/>(sets the permissions)"| S["Session"]
    A["Shell of the agent"] -->|"tools / call"| C["One process per call"]
    C -->|"Unix domain socket"| S
    S --> H["Hyper-V"]
    H --> V["VM"]
```

Figure: Structure when used from a shell

The user decides which VMs and operations are permitted when starting the session. `tools` and `call` have no options to change that. The permission checks and the [audit log](reference.md#audit-log) are the same as with MCP.

> [!WARNING]
> The permissions prevent mistakes. They do not confine the agent. An agent that can run commands on the host can also start `tweezers` itself or operate Hyper-V directly. Limit commands on the host with the approval in the agent.

## Procedure

### Starting a session

The user runs this in a terminal of their own, such as Windows Terminal. The options are the [startup options](reference.md#options).

```shell
tweezers session start --allow-vm my-test-vm --allow-input
```

CodeBlock: Starting a session

It prints the permitted VMs and operations and keeps running. It does not start if standard input is not a terminal. This keeps an agent from starting one by mistake.

To give VMs different permissions, start several sessions and name them with `--session`.

### Looking at the tools

The agent reads how to use the tools with these commands.

```shell
tweezers tools
tweezers tools --schema vm_mouse
tweezers tools --instructions
tweezers call tweezers_help topic=shell
```

CodeBlock: Printing the list of tools, an input schema and the guidance

### Calling tools

```shell
tweezers call vm_list
tweezers call vm_screenshot vm=my-test-vm
tweezers call vm_key vm=my-test-vm key=win+r
tweezers call vm_type vm=my-test-vm text=@command.txt
tweezers call vm_exec vm=my-test-vm script=@check.ps1 --field stdout
```

CodeBlock: Examples of calling tools

To leave the procedure to an agent, use the skill [`tweezers-cli`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-cli/SKILL.md).

### Ending the session

Press Ctrl+C in the terminal of the session, or close the terminal. `tweezers session stop` ends it too. The images of the screen in the [folder of the session](reference.md#session-files) are deleted then.

## Passing arguments

Table: Forms of arguments

| Form | Content |
| --- | --- |
| `KEY=VALUE` | A text, an integer, or `true` or `false`. Converted to what the input schema of the tool asks for |
| `KEY=@FILE` | The contents of a UTF-8 file. Write `@@` for a value that starts with `@` |
| `KEY=@-` | The contents of standard input. Only once per call |
| `--json FILE` | A JSON object with all arguments. `-` is standard input. `KEY=VALUE` replaces the same key |

- `text` of `vm_type` and `script` of `vm_exec` are not taken as `KEY=VALUE`. They may hold a password, and other programs can see command lines.
- A byte order mark at the start of a file or of standard input is removed. For `text`, one line ending at the end is removed too.
- If an argument is wrong, the reason is printed and the tool is not called. The reason does not contain the value.

> [!NOTE]
> By default, Windows PowerShell 5.1 turns characters other than ASCII into `?` when it pipes text to a program. Save a text or a script with such characters as a UTF-8 file and pass it with `text=@FILE` or `script=@FILE`.

## Results

Table: Forms of results

| Result of the tool | Output |
| --- | --- |
| JSON | Printed on one line |
| Text | Printed as it is |
| Image of the screen | Saved as a PNG file, and a line `image: PATH` is printed |

```text
my-test-vm: 1024x768 pixels
image: C:\Users\USER\AppData\Local\tweezers\sessions\default.images\0001.png
```

CodeBlock: Example of the result of vm_screenshot

With `--field KEY`, only that value of the result is printed, a text without quotes, and nothing if there is no value. It works for tools that return a text or an image too ([Form of the results](tools.md#form-of-the-results)). For an image, the file is saved as well, and the line `image: PATH` goes to standard error.

Images are saved with consecutive numbers in the folder of the session, which only you can use, and are deleted when the session ends. With `--image FILE`, the image is saved to that file, which replaces an existing file and is not deleted at the end. If the agent cannot read files outside its working folder, have it save the image there with `--image`.

The [exit code](reference.md#exit-codes) tells whether the call succeeded. Errors of tools are printed to standard error. For the outcome of a script of `vm_exec`, see `failed` and `exit_code` in the result.

### Results of waiting

If the VM does not reach the state in time, `vm_wait` ends with exit code 3. Repeat it until the exit code is 0 or 1. It returns no number: run the same command again.

```shell
tweezers call vm_power vm=my-test-vm action=start
tweezers call vm_wait vm=my-test-vm until=exec --field reached
tweezers call vm_copy_to vm=my-test-vm host_path=C:\work\to-vm\setup.msi guest_path=C:\Temp\setup.msi
```

CodeBlock: Example of waiting for the start and then copying a file

For Linux guests, start the path in the guest with `/`, and add `sudo=true` to run a script as administrator.

```shell
tweezers call vm_copy_to vm=my-linux-vm host_path=C:\work\to-vm\app.tar.gz guest_path=/home/user/app.tar.gz
tweezers call vm_exec vm=my-linux-vm script=@install.sh sudo=true --field stdout
```

CodeBlock: Example of copying a file to a Linux guest and running a script as administrator

### Creating and using a VM

In a session that [permits creating VMs](reference.md#permitting-the-creation-of-vms), a VM can be created, and deleted after its use.

```shell
tweezers call vm_create name=build-1 template=win11-clean
tweezers call vm_power vm=build-1 action=start
tweezers call vm_wait vm=build-1 until=exec --field reached
tweezers call vm_exec vm=build-1 script=@build.ps1 --field stdout
tweezers call vm_delete vm=build-1
```

CodeBlock: Example of creating a VM from a template, running a script and deleting the VM

### Results of long operations

An operation that takes longer than 50 seconds [returns a number and goes on](tools.md#long-operations). The JSON with the number is printed then, and the exit code is 3. Get the result with the number.

```shell
tweezers call vm_exec vm=my-test-vm script=@long.ps1 timeout_seconds=600 --field operation
tweezers call vm_operation_status operation=7f3a91c2-12 wait=true --field stdout
```

CodeBlock: Example of getting the number and the result of a long operation

- While the operation goes on, `vm_operation_status` ends with exit code 3 too. Repeat it until the exit code is 0 or 1.
- If the value for `--field` is not there yet, nothing is printed to standard output, the JSON of the result is printed to standard error, and the exit code is 3. This tells it apart from an empty output.
- The numbers and results are lost when the session ends. A running `vm_exec` or copy is stopped.

## Handling secrets

- Do not write passwords in the conversation with the agent or in a command. The shell of an agent may keep a whole command, including a here-document, on its own command line or in its history.
- If the agent has to sign in, type the password yourself on the screen of the VM, or create a file yourself, have the agent pass it with `text=@FILE`, and delete it afterwards.
- Images saved with `--image` stay. Do not use it when the screen shows secrets.

## Elevated terminals

If you are not in Hyper-V Administrators, start the session in a terminal opened as administrator. The agent does not need to be elevated. An elevated session cannot copy files.

> [!WARNING]
> While an elevated session runs, every program that runs as the same user can operate the permitted VMs without elevation. If you can, [join Hyper-V Administrators](user-guide.md#requirements) and use it without elevation.

If you elevate with another administrator account, the session belongs to that account and the original user cannot use it.

## Troubleshooting

Table: Symptoms and remedies

| Symptom | Remedy |
| --- | --- |
| `no such session is running` | The user starts a session. Check the name in `--session` or `TWEEZERS_SESSION` too |
| `standard input is not a terminal here` | Run it in the terminal of the user, not in the shell of the agent. If this appears in the terminal of Git Bash, use Windows Terminal |
| `is running already` | Use the running session, or end it with `tweezers session stop` |
| `is not taken from the command line` | Pass `text` and `script` with `@FILE`, `@-` or `--json` |
| `other users can use` | Set `TWEEZERS_SESSION_DIR` to a folder that only you can use |
| The exit code is 3 | The operation goes on. [Get the result with its number](#results-of-long-operations). For `vm_wait`, [wait again](#results-of-waiting) |
| Characters in a result of `vm_exec` are garbled | Run `[Console]::OutputEncoding = [Text.Encoding]::UTF8` in PowerShell before the call |

For errors of the tools, see the [User Guide](user-guide.md#troubleshooting).

## Verified scope

Table: Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Conversion and checks of arguments, output of results, saving and deleting images, exit codes | Verified | Automated tests |
| Permission checks and audit log are the same as with MCP | Verified | Automated tests |
| Starting a session, and ending it with Ctrl+C, by closing the terminal and with `session stop` | Verified | Runs on Windows 11 |
| Operating VMs (`vm_list`, `vm_screenshot`, `vm_type`, `vm_key`, `vm_mouse`, `vm_power`, `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` and `vm_exec`, including `@FILE`, `@-`, `--json` and `--image`) | Verified | Real machine (Windows 11 host, not elevated; Windows 11 guest, generation 2). Input was checked on the sign-in screen |
| Number of a `vm_exec` that takes longer than 50 seconds, exit code 3, result with `vm_operation_status`, `--field` of the tools that return an image | Verified | Automated tests and a real machine (Windows 11 host, not elevated; Windows guest, generation 2) |
| Exit code 3 when `vm_wait` does not reach the state in time | Verified | Automated tests |
| `vm_info`, `vm_dvd`, `vm_configure`, `vm_network`, `vm_copy_to` and `vm_copy_from` with `tweezers call` | Unverified | On a real machine they were called through MCP ([Tools Reference](tools.md#verified-scope)) |
| `vm_exec` with `tweezers call` in a Linux guest | Unverified | Same as above |
| `vm_create` and `vm_delete` with `tweezers call` | Unverified | Same as above |
| `vm_operation_cancel` | Verified | Automated tests. On a real machine it was called through MCP ([Tools Reference](tools.md#verified-scope)) |
| Using an elevated session from a shell that is not elevated | Verified | Same as above. Listing VMs, reading the screen, saving images, refusal of what is not permitted, and deletion of the images at the end |

## Limitations

- A session cannot run in the background. Keep the terminal open while you use it.
- Images accumulate until the session ends. When you use it for long, start the session again from time to time.
- Images left by a session that was killed are deleted at the next start of any session.
- A program that pretends to be a terminal can start a session.
- For the limitations of the tools, see the [Tools Reference](tools.md#limitations).
