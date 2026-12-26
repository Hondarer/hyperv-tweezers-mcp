# tweezers Tools Reference

> [!NOTE]
> This is a translation. The [Japanese version](../ja/tools.md) is authoritative if the two differ.

This document defines the common specification of all `tweezers` tools, the tool list, and the inputs and outputs of each tool.  
For startup options, subcommands, the behavior of the MCP server and the audit log, see the [Reference](reference.md).

## Contents

- [Common specification](#common-specification)
- [Tool list](#tool-list)
- [Usage guide](#usage-guide)
- [Screen and input](#screen-and-input)
- [Power](#power)
- [Checkpoints](#checkpoints)
- [Running commands in the guest](#running-commands-in-the-guest)
- [Following and stopping long operations](#following-and-stopping-long-operations)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## Common specification

### Naming a VM

`vm` takes the name or the ID of a VM that `--allow-vm` allows. Case does not matter.  
A value in the form of a GUID, 36 characters with hyphens, is compared only with IDs. If the name of a VM has that form, use the ID of the VM.

In Hyper-V, several VMs can have the same name. If several allowed VMs share the name, the call is an error; use the ID that `vm_list` returns.  
A VM that is not allowed and a VM that does not exist give the same error.

### Form of the results

The form of the result depends on the tool.

Table: Form of the results

| Form | Tools |
| --- | --- |
| JSON, both in `structuredContent` and as text in `content` | `vm_list`, `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_exec`, `vm_operation_status`, `vm_operation_cancel` |
| JSON in `structuredContent`, and a text that states the result | `vm_power`, `vm_checkpoint_apply`, `vm_checkpoint_delete` |
| Screen: a text with the size, a text with JSON and a PNG image, in this order in `content` | `vm_screenshot`, `vm_type`, `vm_key`, `vm_mouse` |
| Markdown text | `tweezers_help` |

The tools that return the screen do not use `structuredContent`, because some agents drop the image when it is there.

Table: JSON of the tools that return the screen

| Field | Description |
| --- | --- |
| `vm` | Name of the VM |
| `sent` | `true` for the input tools: the input was sent |
| `typed` | For `vm_type`: `characters` if the text was sent as characters, or the layout (`us`, `jp`) whose keys were pressed |
| `width`, `height` | Size of the screen in pixels |
| `settled` | After [waiting for a still screen](#waiting-for-a-still-screen), whether it stopped changing |
| `screen_error` | Why the screen could not be read after the input |

Fields that do not apply are left out.

When a tool is called from a shell with [tweezers call](reference.md#call), the image is saved as a PNG file and its path is printed ([Results](cli-without-mcp.md#results)).

### Errors

If an operation is not possible, `isError` of the result is `true` and the text in `content` gives the reason. The same applies to unknown arguments, arguments of the wrong type and values out of range. For a wrong argument, the reason gives only its name and what it must be, not the value that was passed and not the name of an unknown argument.

The choices and ranges are in the input schema (`inputSchema`) too. Only the length and form of `text`, `script` and `key` are left out of it and checked when the tool is called.

Tools that are not permitted are listed too. Calling one returns an error that names the startup option it needs. To leave them out of the list, start `tweezers` with [--hide-disabled-tools](reference.md#hiding-tools).

### Long operations

`vm_power`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` and `vm_exec` answer within 50 seconds after the call, so that agents that wait only for a limited time get an answer too. The time that a call waits for its turn is part of the 50 seconds. If the operation is not finished by then, it goes on and the answer is its number.

```mermaid
sequenceDiagram
    participant A as Agent
    participant T as tweezers
    participant V as VM
    A->>T: vm_exec
    T->>V: Start the script
    Note over T: 50 seconds pass
    T-->>A: state: running, operation: 7f3a91c2-12
    A->>T: vm_operation_status (operation, wait: true)
    V-->>T: End of the script
    T-->>A: state: done, and the result of vm_exec
```

Figure: Getting the result of an operation that takes longer than 50 seconds

Table: JSON that the tools for long operations share

| Field | Description |
| --- | --- |
| `state` | `done`, `running`, or `waiting` (for its turn; it has not started) |
| `operation` | Number of an operation that is not finished, the same as `call` in the [audit log](reference.md#audit-log) |
| `elapsed_seconds` | Seconds since the call, if the operation is not finished |
| `percent` | How much is done according to Hyper-V, if the operation is not finished. Left out if it is not known |
| `message` | The result, or what to do next. Left out when `vm_exec` or `vm_checkpoint_create` is finished |

```json
{
  "state": "running",
  "operation": "7f3a91c2-12",
  "elapsed_seconds": 50,
  "message": "The operation goes on. Call vm_operation_status with this operation and wait=true for its result."
}
```

CodeBlock: Example of a result with a number

- Get the result with [vm_operation_status](#vm_operation_status). Calling the first tool again does the operation twice.
- After its number was returned, an operation goes on even if the call or the connection ends. When `tweezers` or the session ends, the numbers and results are lost and a running `vm_exec` is stopped. Hyper-V completes its operations.
- If the call is canceled before the number was returned, `vm_exec` is stopped. Power and checkpoint operations are completed if Hyper-V was already asked for them.
- Up to 20 operations whose number was returned can be unfinished. Further long operations are refused until one of them is finished.

#### Progress notifications

An agent that passes a `progressToken` with the call gets a progress notification of MCP every 5 seconds while it waits. `progress` is the time in seconds. `message` tells whether the operation waits for its turn or runs and, if known, how much is done, such as `running in Hyper-V: 50%`. This can jump and does not tell the time that is left.

### Waiting for a still screen

After sending the input, the input tools wait until the screen stops changing, and then return it. The screen counts as still when nothing visible changed for 0.6 seconds. The wait ends after 10 seconds at the latest. In that case the screen at that moment is returned, and the text says `still changing after 10 seconds`.

If the input was sent but the screen could not be read, the result is not an error but a text that starts with `The input was sent, but the screen could not be read`. This keeps the agent from repeating the input.

### Order of inputs

`vm_type`, `vm_key` and `vm_mouse` send one input at a time to a VM. The next one waits until the one before it has returned its screen, so the returned screen does not show the input of another call. Inputs from other `tweezers` processes of the same user wait too.

`vm_screenshot`, `vm_exec`, and power and checkpoint operations do not wait for them.

### Tool annotations

The tools have annotations with which an agent can decide whether to ask for approval.

Table: Tool annotations

| Annotation | Tools |
| --- | --- |
| `readOnlyHint: true` | `tweezers_help`, `vm_list`, `vm_screenshot`, `vm_checkpoint_list`, `vm_operation_status` |
| `destructiveHint: false` | `vm_checkpoint_create` |
| `destructiveHint: true` | `vm_type`, `vm_key`, `vm_mouse`, `vm_power`, `vm_checkpoint_apply`, `vm_checkpoint_delete`, `vm_exec`, `vm_operation_cancel` |
| `openWorldHint: true` | `vm_type`, `vm_key`, `vm_mouse`, `vm_exec`. What they do in the guest can reach other machines and services |

## Tool list

"Required option" is the startup option that is needed besides `--allow-vm`.

Table: Tool list

| Tool | What it does | Required option |
| --- | --- | --- |
| `tweezers_help` | Return the usage guide | None |
| `vm_list` | List the allowed VMs and their state | None |
| `vm_screenshot` | Return the screen as an image | None |
| `vm_type` | Type text | `--allow-input` |
| `vm_key` | Press a key or a combination | `--allow-input` |
| `vm_mouse` | Move the mouse, click, scroll | `--allow-input` |
| `vm_power` | Start, shut down, restart or turn off | `--allow-power` |
| `vm_checkpoint_list` | List the checkpoints | `--allow-checkpoint` |
| `vm_checkpoint_create` | Create a checkpoint | `--allow-checkpoint` |
| `vm_checkpoint_apply` | Return to the state of a checkpoint | `--allow-checkpoint` |
| `vm_checkpoint_delete` | Delete a checkpoint that `tweezers` created | `--allow-checkpoint` |
| `vm_exec` | Run a PowerShell script in a Windows guest | `--allow-exec` |
| `vm_operation_status` | Return the state or the result of a long operation | None |
| `vm_operation_cancel` | Stop a `vm_exec` that became a long operation | `--allow-exec` |

`--allow-power` and `--allow-checkpoint` can [permit some of the actions](reference.md#permitting-some-of-the-actions).

## Usage guide

### tweezers_help

Returns how to use the tools as Markdown (in English), by topic. The MCP resources `tweezers://help/<topic>` have the same content.

Table: Arguments of tweezers_help

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `topic` | string | | The topic. `overview` if left out |

Table: Topics

| Topic | Content |
| --- | --- |
| `overview` | General description, tools by purpose, recommended workflow |
| `input` | Screen and coordinates, text, keys, mouse, Linux guests, sign-in screen, UAC prompts |
| `power` | Power operations and checkpoints |
| `exec` | Running PowerShell in a Windows guest |
| `policy` | What is permitted, and what to do when a call is refused |
| `limits` | Limits, and what is not possible |

`overview` and `limits` start with a table of the version, the permitted operations and the limits. The names given with `--allow-vm` are not shown.

## Screen and input

### vm_list

Returns the allowed VMs. It has no arguments.

Table: Result of vm_list

| Field | Description |
| --- | --- |
| `vms` | Array of VMs, each with `id`, `name` and `state` |
| `hidden` | Number of VMs on the host that are not allowed |
| `permitted` | What is permitted besides reading the screen. `input` and `exec` are booleans, `power` and `checkpoint` arrays of the permitted actions |

`state` is `running`, `off`, `saved`, `paused`, `starting` or `stopping`. Any other state is shown as `other (number)`.

```json
{
  "vms": [{"id": "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "name": "my-test-vm", "state": "running"}],
  "hidden": 2,
  "permitted": {"input": true, "exec": false, "power": ["start", "shutdown"], "checkpoint": []}
}
```

CodeBlock: Example of a result of vm_list

### vm_screenshot

Returns the current screen of a running VM, including the sign-in screen and UAC prompts.

Table: Arguments of vm_screenshot

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `wait` | boolean | | If `true`, [wait for a still screen](#waiting-for-a-still-screen). Default `false` |

The text gives the name of the VM and the size of the screen in pixels, such as `my-test-vm: 1024x768 pixels`. The next text gives the same as [JSON](#form-of-the-results).

### vm_type

Sends text as keyboard input and returns the screen after it.

Table: Arguments of vm_type

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `text` | string | Yes | 1 to 500 characters. Characters that are not ASCII work only in Windows guests and without `layout` |
| `layout` | string | | `us` or `jp`. Press the keys of this layout instead of sending characters |
| `slow` | boolean | | If `true`, wait 50 milliseconds after each character. Default `false` |

- Enter and Tab cannot be sent. Use [vm_key](#vm_key). Other control characters and invisible format characters, such as the one that joins several emoji, are refused too.
- Leave `layout` out for Windows guests. The characters, also Japanese ones and emoji, arrive as they are, whatever the keyboard layout of the guest is. PowerShell prompts are an exception ([Typing at a PowerShell prompt](#typing-at-a-powershell-prompt)).
- Linux guests get key presses instead of characters. Without `layout`, those of the US layout (`us`). Set `jp` for guests with the Japanese layout.
- While it is not known whether the guest runs Windows, such as right after the start, text that is not ASCII is an error.

After the size of the screen, the first text tells whether the text was sent as characters, or the keys of which layout were pressed.

```text
my-test-vm: 1024x768 pixels; the text was sent as characters
my-test-vm: 1024x768 pixels; the text was sent as key presses of the us layout
```

CodeBlock: Text of the result of vm_type

#### When characters are lost

Some programs lose part of the fast input. Notepad of Windows 11 is one of them, and loses characters with `layout` too. Set `slow` to `true` for Notepad, and when the returned screen shows that characters are missing. In that case, delete what was typed and type it again. 500 characters take about 30 seconds.

#### Typing at a PowerShell prompt

PSReadLine edits the line at the prompt. In a classic console window (conhost), its versions 2.0.0 to 2.1.0 ignore input that is sent as characters. There is no error. Windows PowerShell 5.1 comes with 2.0.0. Use the first of these ways that is possible.

1. Open PowerShell without PSReadLine. Press `win+r` with `vm_key` and type the command below. Japanese text can be typed too. That window has no completion and no history.
2. In a guest with Windows Terminal, open `wt powershell` in the same way. Japanese text can be typed too, but set `slow` to `true`: without it, a character that comes twice in a row can arrive three times.
3. In a window that is already open, set `layout` to `us` or `jp`, whichever the guest uses. Only ASCII text can be typed. If an input method is on, it converts the text.

```text
conhost powershell -NoExit -Command Remove-Module PSReadLine
```

CodeBlock: Command that opens PowerShell without PSReadLine

### vm_key

Presses a key or a combination and returns the screen after it.

Table: Arguments of vm_key

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `key` | string | Yes | Modifiers and a key joined by `+`, such as `enter`, `alt+f4`, `win+r`, `ctrl+/`, `ctrl+alt+delete` |
| `layout` | string | | `us` or `jp`. The keyboard layout of the guest, which gives the place of a symbol key. No effect on other keys |

Table: Available keys

| Kind | Names |
| --- | --- |
| Modifiers | `ctrl`, `alt`, `shift`, `win` |
| Letters, digits | `a` to `z`, `0` to `9` |
| Function keys | `f1` to `f12` |
| Input and editing | `enter`, `tab`, `space`, `backspace`, `escape` (`esc`), `insert`, `delete` (`del`) |
| Movement | `left`, `right`, `up`, `down`, `home`, `end`, `pageup`, `pagedown` |
| Other | `win`, `menu` |
| Symbols | See the next table |

Case does not matter.

The place of a symbol key depends on the layout. The symbols that the layout gives without Shift are the names of the keys.

Table: Available symbols

| `layout` | Symbols |
| --- | --- |
| Left out | `-` `;` `,` `.` `/` |
| `us` | `-` `=` `[` `]` `\` `;` `'` `` ` `` `,` `.` `/` |
| `jp` | `-` `^` `@` `[` `]` `;` `:` `,` `.` `/` `\`, and `yen` as a name |

- Without `layout`, only the five symbols that have the same place in `us` and `jp` are available. The others return an error: set the layout of the guest.
- `\` of `jp` is the key next to the right Shift (`\` and `_`). `yen` is the key next to Backspace (`¥` and `|`).
- Write a symbol that needs Shift with `shift`. Ctrl+? of the US layout is `ctrl+shift+/`.

```json
{"vm": "my-test-vm", "key": "ctrl+[", "layout": "jp"}
```

CodeBlock: Arguments that press Ctrl+[ in a guest with the Japanese layout

### vm_mouse

Moves the mouse pointer to a position and returns the screen after the action.

Table: Arguments of vm_mouse

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `x` | integer | Yes | Pixels from the left edge of the screen, which is 0 |
| `y` | integer | Yes | Pixels from the top edge of the screen, which is 0 |
| `action` | string | Yes | `move`, `click`, `double_click`, `right_click` or `scroll` |
| `scroll` | integer | | Wheel steps for `scroll`. Positive is up, negative is down. -50 to 50, not 0 |

A position outside the screen is an error.

## Power

### vm_power

Changes the power state of a VM and waits until it is done, for up to 300 seconds. After 50 seconds, it [returns a number and goes on](#long-operations).

Table: Arguments of vm_power

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `action` | string | Yes | One of the actions in the table below |

Table: Actions of vm_power

| Action | Effect |
| --- | --- |
| `start` | Start the VM, or resume a saved one. Returns when the VM runs; the guest may still be starting |
| `shutdown` | Ask the guest to shut down, and wait until the VM is off. The guest may refuse, for example because of unsaved work |
| `restart` | Ask the guest to restart. Returns when the guest accepted it |
| `turn_off` | Cut the power. Unsaved data is lost |

`shutdown` and `restart` need the shutdown integration service in the guest. It is not available while the guest starts.  
While a power or checkpoint operation is waiting, the screen tools can still be used.

## Checkpoints

A checkpoint is a feature of Hyper-V that saves the state of a VM to return to later.

`checkpoint` takes the name or the ID of a checkpoint. Names are case-sensitive. If several checkpoints share the name, the call is an error; use the ID.  
Creating, applying and deleting wait for up to 300 seconds. After 50 seconds, they [return a number and go on](#long-operations). At the limit, Hyper-V still continues, so check the result with `vm_checkpoint_list` before trying again.

### vm_checkpoint_list

Returns the checkpoints, oldest first. The only argument is `vm`. It does not wait for other operations, so while a checkpoint is created, it can appear without its name and mark.

Table: Elements of checkpoints

| Field | Description |
| --- | --- |
| `id` | ID of the checkpoint |
| `name` | Name |
| `parent` | ID of the checkpoint before this one; left out if there is none |
| `created` | Date and time of creation |
| `current` | Whether the current state of the VM continues from this checkpoint |
| `own` | Whether `tweezers` created it. Only those with `true` can be deleted |

### vm_checkpoint_create

Creates a checkpoint and returns it in `checkpoints`. The other fields are those of [long operations](#long-operations).

Table: Arguments of vm_checkpoint_create

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `name` | string | Yes | Name of the checkpoint, 1 to 100 characters |

The settings of the VM in Hyper-V decide whether it is a standard checkpoint (with the memory) or a production checkpoint (disks only).  
The last line in the notes of the new checkpoint is `Created by tweezers <ID of the checkpoint>`. `own` is `true` only if the ID in this line is the ID of that checkpoint.

If the checkpoint was created but its name and notes could not be written, the error says that it was created. Do not create it again; check with `vm_checkpoint_list`. Delete one that is not needed in Hyper-V Manager.

### vm_checkpoint_apply

Returns the VM to the state of a checkpoint. The arguments are `vm` and `checkpoint`.

The VM must be off or saved. It stays stopped afterwards, so start it with `start` of `vm_power`.

> [!WARNING]
> Applying a checkpoint loses the current state of the VM. To keep it, create another checkpoint first.

### vm_checkpoint_delete

Deletes a checkpoint. The arguments are `vm` and `checkpoint`. The current state of the VM does not change.

Only checkpoints that `tweezers` created (`own` is `true`) can be deleted. Hyper-V may still merge the disks after the deletion.

## Running commands in the guest

### vm_exec

Runs a PowerShell script in a running Windows guest and returns the output. It uses PowerShell Direct, so the guest needs no network. Nothing is shown on the screen.

It signs in to the guest with the account stored with [tweezers credential](reference.md#credential). If that is an administrator, the script runs elevated.

Table: Arguments of vm_exec

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `script` | string | Yes | Windows PowerShell script, 1 to 100000 bytes |
| `timeout_seconds` | integer | | Time limit in seconds, 1 to 600. 60 if left out |

After 50 seconds, it [returns a number and goes on](#long-operations). The following fields are there when the script ended (`state` is `done`).

Table: Result of vm_exec

| Field | Description |
| --- | --- |
| `stdout` | Output of the script |
| `stderr` | Error records, and standard error of programs; left out if there is none |
| `failed` | Whether the script stopped early, for example with a terminating error. `false` if it ended with `exit` |
| `exit_code` | The exit code of `exit` if the script ended with it, or else that of the last program that the script ran. Left out if there is neither |
| `truncated` | `true` if the output was cut |

- `stdout` and `stderr` hold up to 50000 characters each. The rest is dropped, but the script runs to its end.
- Even if `failed` is `false`, a program may have failed. Check `exit_code` and `stderr` too.
- Each call uses a new session, so variables and the current directory do not remain for the next call.
- Calls for the same VM run one at a time, in turn. The time that a call waits is not part of `timeout_seconds`.
- What `Write-Host` shows is not returned.
- When the time limit is reached, the session is closed and an error is returned. The output so far is lost. Programs that the script started may still run.

```json
{
  "state": "done",
  "stdout": "Windows 11 Pro",
  "failed": false
}
```

CodeBlock: Example of a result of vm_exec

## Following and stopping long operations

These tools take the number of a [long operation](#long-operations).

### vm_operation_status

Returns the result of an operation, or its state if it is not finished.

Table: Arguments of vm_operation_status

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `operation` | string | Yes | Number of the operation |
| `wait` | boolean | | If `true`, wait up to 50 seconds until it is finished. Default `false` |

- If the operation is finished, the result is that of the first tool, with `operation`, `tool` (the first tool) and `vm` (the name of the VM). If it failed, the error is that of the first tool.
- Results are kept for 10 minutes after the end, the newest 20 of them, and can be read any number of times. The output of `vm_exec` may hold secrets, so they are kept in memory only and not written to a file.
- An unknown number, or one whose result is no longer kept, is an error.

### vm_operation_cancel

Stops a script of `vm_exec`. The only argument is `operation`. `message` in the result says that it was stopped.

- A script that waits for its turn does not start.
- The output of a stopped script is lost. Programs that it started may still run.
- `vm_operation_status` returns an error for a stopped script, which says that it was stopped.
- Power and checkpoint operations and finished operations cannot be stopped. The call is an error.

## Verified scope

Table: Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Screen, keys, text, click, right-click and scroll | Verified | Real machine (Windows 11 host, not elevated; Windows 11 guest, generation 2, 1024x768) |
| Reading and accepting a UAC prompt | Verified | Same as above |
| Sign-in screen | Verified | Same as above, with the same WMI methods called from PowerShell |
| Double-click, `ctrl+alt+delete` | Verified | Same as above |
| Resolutions of 1366x768 and 1920x1080 | Verified | Same as above |
| `vm_exec` with a local administrator, including Japanese output, exit codes of `exit` and of programs, errors and the time limit | Verified | Same as above |
| Calls of `vm_exec` for the same VM at the same time | Verified | Same as above. Called at the same time from a session that is not elevated and from an elevated one |
| Power, and creating, applying and deleting standard checkpoints | Verified | Same as above |
| Creating and applying production checkpoints of a running VM | Verified | Same as above |
| English and German keyboard layouts in the guest | Verified | Same as above. All printable ASCII characters with `vm_type` |
| While an enhanced session is connected | Verified | Same as above. See the [limitations](#limitations) |
| Targets of `vm_type` without `layout`: the sign-in screen, the Run dialog and cmd | Verified | Same host. Windows 11 Enterprise LTSC 2024 guest, generation 2 |
| `vm_type` with `slow` into Notepad | Verified | Same host. Windows 11 Enterprise guest, generation 2. 500 characters four times each for ASCII and for Japanese, emoji and others, and twice with `layout` set to `jp`; all of them matched |
| `vm_type` without `slow` for about 500 characters of mixed Japanese text and emoji: PowerShell without PSReadLine in a console window, a text field in Edge | Verified | Same as above |
| `vm_type` with `slow` for Japanese text in PowerShell (PSReadLine 2.0.0) in Windows Terminal | Verified | Same as above. 480 characters three times; all of them matched. Without `slow`, two of three texts got one character more |
| Refusal of text that is not ASCII right after the start | Verified | Same as above |
| `vm_type` with `layout` at a prompt of Windows PowerShell 5.1 (PSReadLine 2.0.0) | Verified | Same host. `us` in a Windows 11 Enterprise LTSC 2024 guest with the US layout, `jp` in a Windows 11 Enterprise guest with the Japanese layout |
| Linux guest: screen, keys, text, mouse, power and standard checkpoints | Verified | Same host. Debian 13 live with Xfce, generation 2, also in GRUB and on a text console. Text with the US and Japanese layouts |
| Pairs of input and screen of concurrent calls, refusal of wrong arguments, limit of the output of `vm_exec` | Verified | Automated tests and a real machine (same host, Windows guest, generation 2). On the real machine, all inputs that two processes sent at the same time returned a screen, and 3000 errors and 200000 lines of output were cut and returned within the default time |
| Mark of a checkpoint: adding it to the notes of the VM, and refusing to delete without a mark or with another ID | Verified | Same host. VM that was off, generation 2 |
| Finding the checkpoint that was created when another program creates one at the same time | Unverified | The rules are checked by the self-test of `tweezers-worker.exe`. A real conflict was not tried |
| Long operations: number and result of a `vm_exec` that takes longer than 60 seconds, waiting for a turn, stopping with `vm_operation_cancel`, progress notifications | Verified | Automated tests and a real machine (same host, Windows guest, generation 2). On the real machine, the script no longer ran in the guest after it was stopped, and a notification with the percentage arrived while a standard checkpoint of a running VM was created |
| With only some of the actions permitted: refusal of power and checkpoint operations, and the list of tools with `--hide-disabled-tools` | Verified | As above |
| The image of the tools that return the screen reaches the model in Codex CLI and Claude Code | Unverified | None. Automated tests check that `structuredContent` is not used |
| `tweezers_help` and the help resources | Verified | Automated tests, and calls over standard input and output on Windows 11 |
| Linux guest with Wayland: text, keys and click | Verified | Same host. Oracle Linux 9 with GNOME. Text typed into a terminal with the Japanese layout |
| Linux guest: `vm_type` with and without `slow` on a text console, and refusal of text that is not ASCII | Verified | Same host. Ubuntu 22.04, generation 2, US layout. 200 ASCII characters three times without `slow` and once with it; all of them matched |
| Symbol keys of `vm_key` in a Windows guest with the Japanese layout | Verified | Same host. Windows 11 Enterprise guest, generation 2. The right keys arrived in a console window for the 12 of `jp` with `ctrl` and with `ctrl+shift`, and for the five without `layout` with `ctrl`. Also `win+.` |
| Symbol keys of `vm_key` in a Linux guest with the US layout | Verified | Same host. Text console of Ubuntu 22.04, generation 2. The 11 of `us`, with and without `shift` |
| Ctrl with a symbol key in a Linux guest, and symbol keys of `us` in a Windows guest with the US layout | Unverified | None |
| Other Linux distributions | Unverified | None |

## Limitations

- Only VMs of the host on which `tweezers` runs can be used.
- `vm_type` can type characters that are not ASCII only in Windows guests.
- Linux guests cannot receive characters from Hyper-V, so `vm_type` presses keys there. With layouts other than the US and Japanese ones, some characters come out wrong.
- A prompt with PSReadLine 2.0.0 to 2.1.0 in a classic console window ignores input that is sent as characters ([Typing at a PowerShell prompt](#typing-at-a-powershell-prompt)).
- The tools cannot tell that characters were lost. Check the returned screen ([When characters are lost](#when-characters-are-lost)).
- `vm_key` presses the key at the place that a letter or digit has on a US keyboard. With a German layout in the guest, `ctrl+y` arrives as Ctrl+Z.
- With layouts other than the US and Japanese ones, some symbol keys of `vm_key` are at other places. If `layout` is not the layout of the guest, another key is pressed without an error.
- While someone uses an enhanced session, the tools see and operate the console, which shows the lock screen, not the desktop of that session. Signing in there ends the enhanced session.
- Only the `tweezers` processes of the same user wait for each other's input. People, programs in the guest and the `tweezers` of other users can still change the screen.
- An input that has started is sent to its end even if the call is canceled. Another `tweezers` process of the same user can start its input meanwhile.
- Anyone who can operate Hyper-V can change the notes of a checkpoint. The mark in them prevents mistakes, not deliberate changes.
- `vm_exec` works only with Windows guests. Programs that write UTF-8 to a console with another code page can return garbled text.
- `vm_exec` runs calls in turn only for the `tweezers` processes of the same user. When another program or user connects to the same VM with PowerShell Direct at the same time, calls can fail with errors such as an invalid credential.
- If a script of `vm_exec` runs `exit` in `Invoke-Expression`, the exit code is not known. `failed` is `true` then.
- Power and checkpoint operations cannot be stopped once they have started.
- Results of long operations cannot be read after `tweezers` was started again.
- Whether the image of the screen reaches the model of an agent depends on how the agent is made.
- Dragging with the mouse is not possible.
- Copying files to and from the guest is not provided.
