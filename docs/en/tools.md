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
- [State and waiting](#state-and-waiting)
- [Power](#power)
- [Checkpoints](#checkpoints)
- [Changing the configuration](#changing-the-configuration)
- [Creating and deleting VMs](#creating-and-deleting-vms)
- [Running commands in the guest](#running-commands-in-the-guest)
- [Copying files](#copying-files)
- [Following and stopping long operations](#following-and-stopping-long-operations)
- [Diagnosis](#diagnosis)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## Common specification

### Naming a VM

`vm` takes the name or the ID of a VM that `--allow-vm` allows. Case does not matter. With `--allow-create`, it also takes [VMs that tweezers created](#mark-of-the-created-vms).  
A value in the form of a GUID, 36 characters with hyphens, is compared only with IDs. If the name of a VM has that form, use the ID of the VM.

In Hyper-V, several VMs can have the same name. If several allowed VMs share the name, the call is an error; use the ID that `vm_list` returns.  
A VM that is not allowed and a VM that does not exist give the same error.

### Form of the results

The form of the result depends on the tool.

Table: Form of the results

| Form | Tools |
| --- | --- |
| JSON, both in `structuredContent` and as text in `content` | `vm_list`, `vm_info`, `vm_wait`, `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_dvd`, `vm_configure`, `vm_network`, `vm_create`, `vm_delete`, `vm_exec`, `vm_copy_to`, `vm_copy_from`, `vm_operation_status`, `vm_operation_cancel`, `tweezers_doctor` |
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
| `width`, `height` | Size of the whole screen in pixels |
| `image` | Number of the image, for [waiting for the next change](#waiting-for-the-next-change) |
| `settled` | After [waiting for a still screen](#waiting-for-a-still-screen), whether it stopped changing |
| `changed` | For `vm_screenshot` with `changed_since`, whether the screen changed |
| `region` | For `vm_screenshot` with a region, its `x`, `y`, `width` and `height` |
| `screen_error` | Why the screen could not be read after the input |

Fields that do not apply are left out.

When a tool is called from a shell with [tweezers call](reference.md#call), the image is saved as a PNG file and its path is printed ([Results](cli-without-mcp.md#results)).

### Errors

If an operation is not possible, `isError` of the result is `true` and the text in `content` gives the reason. The same applies to unknown arguments, arguments of the wrong type and values out of range. For a wrong argument, the reason gives only its name and what it must be, not the value that was passed and not the name of an unknown argument.

The choices and ranges are in the input schema (`inputSchema`) too. Only the length and form of `text`, `script` and `key` are left out of it and checked when the tool is called.

Tools that are not permitted are listed too. Calling one returns an error that names the startup option it needs. To leave them out of the list, start `tweezers` with [--hide-disabled-tools](reference.md#hiding-tools).

### Long operations

The following tools answer within 50 seconds after the call.

- `vm_power`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete`
- `vm_dvd`, `vm_configure`, `vm_network`
- `vm_create`, `vm_delete`
- `vm_exec`, `vm_copy_to`, `vm_copy_from`

This way, agents that wait only for a limited time get an answer too. The time that a call waits for its turn is part of the 50 seconds. If the operation is not finished by then, it goes on and the answer is its number.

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
| `percent` | How much is done, if the operation is not finished. For a copy, it is calculated from the bytes sent; for the others, Hyper-V reports it. Left out if it is not known |
| `message` | The result, or what to do next. Left out when a finished operation returns its result in other fields |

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
- After its number was returned, an operation goes on even if the call or the connection ends. When `tweezers` or the session ends, the numbers and results are lost and a running `vm_exec` or copy is stopped. Hyper-V completes its operations.
- If the call is canceled before the number was returned, `vm_exec` and copies are stopped. Operations on power, checkpoints and the configuration, and creating and deleting VMs, are completed if Hyper-V was already asked for them.
- Up to 20 operations whose number was returned can be unfinished. Further long operations are refused until one of them is finished.

#### Progress notifications

An agent that passes a `progressToken` with the call gets a progress notification of MCP every 5 seconds while it waits. `progress` is the time in seconds. `message` tells whether the operation waits for its turn or runs and, if known, how much is done, such as `running in Hyper-V: 50%` or `copying: 50%`. This can jump and does not tell the time that is left.

### Waiting for a still screen

After sending the input, the input tools wait until the screen stops changing, and then return it. The screen counts as still when nothing visible changed for 0.6 seconds. The wait ends after 10 seconds at the latest. In that case the screen at that moment is returned, and the text says `still changing after 10 seconds`.

If the input was sent but the screen could not be read, the result is not an error but a text that starts with `The input was sent, but the screen could not be read`. This keeps the agent from repeating the input.

#### Waiting for the next change

The tools that return the screen put the number of the image in `image` of the JSON. Pass this number to `vm_screenshot` in `changed_since` to wait until the screen differs from that image and is still again. Use this to wait on the screen for the end of something that takes long. With the number of the image after an operation, changes between the calls are noticed too.

- If nothing changes in time, `changed` is `false` and the screen at that moment is returned.
- Very small changes, such as a blinking cursor, are ignored.
- The newest 8 images can be used. An unknown number is an error; take a new screenshot then.

### Order of inputs

`vm_type`, `vm_key` and `vm_mouse` send one input at a time to a VM. The next one waits until the one before it has returned its screen, so the returned screen does not show the input of another call. Inputs from other `tweezers` processes of the same user wait too.

An input that has started is sent to its end even if the call is canceled, because stopping it could leave a key pressed. The next input waits until it has ended. With `slow`, 500 characters take about 30 seconds.

`vm_screenshot`, `vm_exec`, copies, operations on power, checkpoints and the configuration, and creating and deleting VMs do not wait for them.

### Tool annotations

The tools have annotations with which an agent can decide whether to ask for approval.

Table: Tool annotations

| Annotation | Tools |
| --- | --- |
| `readOnlyHint: true` | `tweezers_help`, `tweezers_doctor`, `vm_list`, `vm_info`, `vm_wait`, `vm_screenshot`, `vm_checkpoint_list`, `vm_operation_status` |
| `destructiveHint: false` | `vm_checkpoint_create`, `vm_create` |
| `destructiveHint: true` | `vm_type`, `vm_key`, `vm_mouse`, `vm_power`, `vm_checkpoint_apply`, `vm_checkpoint_delete`, `vm_dvd`, `vm_configure`, `vm_network`, `vm_delete`, `vm_exec`, `vm_copy_to`, `vm_copy_from`, `vm_operation_cancel` |
| `openWorldHint: true` | `vm_type`, `vm_key`, `vm_mouse`, `vm_exec`, `vm_network`, `vm_create`. What they do in the guest can reach other machines and services |

## Tool list

"Required option" is the startup option that is needed besides `--allow-vm`.

Table: Tool list

| Tool | What it does | Required option |
| --- | --- | --- |
| `tweezers_help` | Return the usage guide | None |
| `vm_list` | List the allowed VMs and their state | None |
| `vm_info` | Return the state and configuration of a VM | None |
| `vm_wait` | Wait until a VM has a given state | None |
| `vm_screenshot` | Return the screen as an image; wait until it changes | None |
| `vm_type` | Type text | `--allow-input` |
| `vm_key` | Press a key or a combination | `--allow-input` |
| `vm_mouse` | Move the mouse, click, scroll, drag | `--allow-input` |
| `vm_power` | Start, shut down, restart, turn off, save, pause or resume | `--allow-power` |
| `vm_checkpoint_list` | List the checkpoints | `--allow-checkpoint` |
| `vm_checkpoint_create` | Create a checkpoint | `--allow-checkpoint` |
| `vm_checkpoint_apply` | Return to the state of a checkpoint | `--allow-checkpoint` |
| `vm_checkpoint_delete` | Delete a checkpoint that `tweezers` created | `--allow-checkpoint` |
| `vm_dvd` | Insert and eject ISO files | `--allow-iso` |
| `vm_configure` | Change the number of virtual processors and the memory | `--max-cpu`, `--max-memory` |
| `vm_network` | Change the connection of a network adapter | `--allow-switch` |
| `vm_create` | Create a VM from a template or an ISO file | `--allow-create` |
| `vm_delete` | Delete a VM that `tweezers` created, with its disks | `--allow-create` |
| `vm_exec` | Run a script in the guest (PowerShell in Windows, bash or sh in Linux) | `--allow-exec` |
| `vm_copy_to` | Copy a file from the host to the guest | `--allow-copy-to` |
| `vm_copy_from` | Copy a file from the guest to the host | `--allow-copy-from` |
| `vm_operation_status` | Return the state or the result of a long operation | None |
| `vm_operation_cancel` | Stop a `vm_exec` or a copy that became a long operation | The option of the first tool |
| `tweezers_doctor` | Look for problems in the settings and the environment | None |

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
| `exec` | Running commands in a guest |
| `files` | Copying files to and from a guest |
| `linux` | What differs for commands and copies in Linux guests (SSH, `sudo`, paths, errors) |
| `wait` | State of a VM, waiting for a state or a change of the screen, diagnosis |
| `configure` | ISO files, virtual processors, memory and network |
| `create` | Creating VMs from templates and ISO files, and deleting them |
| `policy` | What is permitted, and what to do when a call is refused |
| `limits` | Limits, and what is not possible |
| `shell` | `tweezers call`, for agents that cannot use MCP |

`overview` and `limits` start with a table of the version, the permitted operations and the limits. The names given with `--allow-vm` are not shown.

## Screen and input

### vm_list

Returns the allowed VMs. It has no arguments.

Table: Result of vm_list

| Field | Description |
| --- | --- |
| `vms` | Array of VMs, each with `id`, `name` and `state`. For a VM that `tweezers` created, also `created` (`true`), and `template` (the name of the template) if it was created from one |
| `hidden` | Number of VMs on the host that are not allowed |
| `permitted` | What is permitted besides reading the screen, as in the table below |

Table: Content of permitted

| Field | Description |
| --- | --- |
| `input`, `exec` | Whether it is permitted |
| `power`, `checkpoint` | Array of the permitted actions |
| `copy_to`, `copy_from`, `iso` | Array of the permitted folders of the host |
| `copy_limit_mb` | Largest file that can be copied, in MB |
| `max_cpu`, `max_memory_mb` | Upper limits for the number of virtual processors and the memory in MB. 0 if changing them is not permitted |
| `switches` | Array of the permitted virtual switches |
| `create` | Whether `vm_create` and `vm_delete` are permitted |
| `templates` | Array of the names of the templates for `vm_create`. The paths of the files are not returned |
| `max_vms` | Largest number of created VMs on the host |
| `max_disk_gb` | Largest disk of a VM that is created from an ISO file, in GB |
| `create_max_cpu`, `create_max_memory_mb` | Upper limits of `vm_create` for the number of virtual processors and the memory in MB |

If `create` is `false`, the limits for creating VMs are 0.

`state` is `running`, `off`, `saved`, `paused`, `starting` or `stopping`. Any other state is shown as `other (number)`.

```json
{
  "vms": [{"id": "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "name": "my-test-vm", "state": "running"}],
  "hidden": 2,
  "permitted": {
    "input": true, "exec": false, "power": ["start", "shutdown"], "checkpoint": [],
    "copy_to": ["C:\\work\\to-vm"], "copy_from": [], "copy_limit_mb": 1024,
    "iso": [], "max_cpu": 0, "max_memory_mb": 0, "switches": [],
    "create": false, "templates": [], "max_vms": 0, "max_disk_gb": 0, "create_max_cpu": 0, "create_max_memory_mb": 0
  }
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
| `changed_since` | string | | Number of an earlier image. [Wait until the screen differs from it](#waiting-for-the-next-change) |
| `timeout_seconds` | integer | | Seconds to wait for a change with `changed_since`, 1 to 50. 10 if left out |
| `x`, `y`, `width`, `height` | integer | | The region to return, in pixels. Give all four together. A region that reaches outside the screen is an error |

The text gives the name of the VM and the size of the screen in pixels, such as `my-test-vm: 1024x768 pixels`. The next text gives the same as [JSON](#form-of-the-results).

With a region, only that part is returned, in its original size. Together with `changed_since`, only changes in it count. The position for [vm_mouse](#vm_mouse) is the position in the image plus `x` and `y` of the region. The first text also gives the values to add.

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
| `action` | string | Yes | `move`, `click`, `double_click`, `right_click`, `scroll` or `drag` |
| `to_x`, `to_y` | integer | | End of the `drag`. Required for `drag` |
| `scroll` | integer | | Wheel steps for `scroll`. Positive is up, negative is down. -50 to 50, not 0 |

A position outside the screen is an error.

`drag` presses the left button at `x` and `y`, moves to the end within about 0.5 seconds, and releases the button.

## State and waiting

### vm_info

Returns the state and configuration of a VM. The only argument is `vm`. It changes nothing.

Table: Result of vm_info

| Field | Description |
| --- | --- |
| `state`, `generation`, `version` | State, generation and configuration version |
| `started`, `uptime_seconds` | When the VM started, and for how many seconds it has run. Only while it runs |
| `cpu` | Number of virtual processors |
| `memory` | `mode` (`dynamic` or `static`), `startup_mb`, `minimum_mb`, `maximum_mb` and `assigned_mb` (assigned now) |
| `heartbeat` | Heartbeat of the integration services, such as `ok`, `no_contact` or `off` |
| `services` | Names of the integration services, and whether they are enabled |
| `networks` | ID and name of each network adapter, whether it is connected, and ID and name of the virtual switch |
| `disks` | Type of each virtual disk, its largest size and the size it uses on the host, in bytes |
| `dvds` | ID and state of each DVD drive: `empty`, `allowed` (an ISO of a permitted folder, with its `path`) or `other` |
| `checkpoints` | Type of the checkpoints, and the setting for creating them automatically |
| `reported_by_guest` | `kernel` (`windows`, `linux` or `other`), name and version of the operating system, computer name and IP addresses |
| `unavailable` | Names of the items that could not be read |

- Programs in the guest can change the values in `reported_by_guest`. Do not use them for decisions about safety.
- The paths of the disks, the paths of ISO files that are not permitted and the notes of the VM are not returned.
- `reported_by_guest` cannot be read while the VM is off. For some guests it holds only `kernel`.

### vm_wait

Waits until a VM has a given state.

Table: Arguments of vm_wait

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `until` | string | Yes | The state to wait for (table below) |
| `since` | string | | `started` before the restart. Required for `restarted`, and not possible for the others |
| `timeout_seconds` | integer | | Seconds to wait, 1 to 50. 50 if left out |

Table: Values of until

| Value | Reached when |
| --- | --- |
| `running`, `off` | The VM has this state |
| `heartbeat` | The VM runs, and the heartbeat of the integration services is normal |
| `restarted` | The VM started after `since`, and the heartbeat is normal |
| `screen` | The screen can be read and has not changed for 0.6 seconds |
| `exec` | `vm_exec` and copies work: PowerShell Direct (Windows) or SSH (Linux) can connect with the stored account. Needs `--allow-exec`, `--allow-copy-to` or `--allow-copy-from` |

`reached` in the result is `true` if the VM got to the state, and `false` if it did not in time. `false` is not an error; call the tool again to wait longer. The result also has the last `state`, `heartbeat` and `started`.

If the guest refuses the sign-in, `exec` returns an error at once, because repeating it could lock the account. It does the same if no account is stored, or if the key of a Linux server is not stored or is another one. A Windows guest also refuses a correct account while it shuts down or restarts. After a restart, wait for `restarted` or `heartbeat` first.

Wait for the end of a restart as follows.

1. Call `vm_power` with `restart`. `started` in the result is when the VM had started before the restart.
2. Call `vm_wait` with `until` set to `restarted` and `since` set to that value. Repeat it until `reached` is `true`.

```json
{"vm": "my-test-vm", "until": "restarted", "since": "2026-12-23T09:15:02+09:00"}
```

CodeBlock: Arguments that wait for the end of a restart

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
| `start` | Start the VM. A saved VM continues where it was. Returns when the VM runs; the guest may still be starting |
| `shutdown` | Ask the guest to shut down, and wait until the VM is off. The guest may refuse, for example because of unsaved work |
| `restart` | Ask the guest to restart. Returns when the guest accepted it. Pass `started` of the result to [vm_wait](#vm_wait) to wait for the end |
| `turn_off` | Cut the power. Unsaved data is lost |
| `save` | Save the memory to the disk of the host and stop the VM. `start` continues |
| `pause` | Stop the VM and keep its memory in the host |
| `resume` | Let a paused VM continue |

`shutdown` and `restart` need the shutdown integration service in the guest. It is not available while the guest starts.  
While a VM is paused, reading the screen, input, `start`, `shutdown` and `restart` are errors. Use `resume` first.  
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

## Changing the configuration

These tools change the configuration of an existing VM. They run as [long operations](#long-operations) and wait for up to 300 seconds. They cannot be stopped once they have started.

### vm_dvd

Inserts an ISO file into a DVD drive, or ejects it.

Table: Arguments of vm_dvd

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `action` | string | Yes | `insert` or `eject` |
| `iso` | string | | Absolute path on the host of the ISO file to insert. Required for `insert`, and not possible for `eject` |

- Files with the extension `.iso` in the folders permitted with [--allow-iso](reference.md#options) can be inserted. Links are checked by the path they lead to.
- `insert` takes a drive that holds an ISO of a permitted folder, or else an empty drive. In the first case, it replaces the ISO. Drives with other ISO files are not used.
- If the VM has no drive, one is added and `drive_added` in the result is `true`. The drive stays after the ejection. A VM of generation 1 must be off for this.
- `eject` ejects all ISO files of the permitted folders. If there is none, the call is an error.

> [!NOTE]
> When an ISO is inserted, Hyper-V adds entries to the access rights of the file so that the VM can read it.

### vm_configure

Changes the number of virtual processors and the memory of a VM that is off. It does not work while the VM runs, is paused or is saved.

Table: Arguments of vm_configure

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `cpu` | integer | | Number of virtual processors, up to `--max-cpu` |
| `memory_mode` | string | | `dynamic` or `static` |
| `memory_startup_mb` | integer | | Memory at the start in MB. The fixed size for `static` |
| `memory_minimum_mb`, `memory_maximum_mb` | integer | | Minimum and maximum of dynamic memory in MB. Not possible for `static` |

- What is left out stays as it is. If nothing is given, the call is an error.
- The arguments for the memory need `--max-memory`, and all given values must be within it. The values are multiples of 2, with minimum <= startup <= maximum.
- To change to `static`, give `memory_startup_mb`. To change to `dynamic`, give all three values.

`before` and `after` in the result hold all these values before and after the change. To return, call the tool again with the values in `before`. If a value in `before` is above the limit, the tool cannot return to it. Use Hyper-V Manager then.

```json
{
  "state": "done",
  "before": {"cpu": 4, "memory_mode": "dynamic", "memory_startup_mb": 4096, "memory_minimum_mb": 512, "memory_maximum_mb": 8192},
  "after": {"cpu": 2, "memory_mode": "static", "memory_startup_mb": 2048}
}
```

CodeBlock: Example of a result of vm_configure

### vm_network

Connects a network adapter to a virtual switch, or disconnects it. The VM can be running or off.

Table: Arguments of vm_network

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `action` | string | Yes | `connect` or `disconnect` |
| `switch` | string | | Name or ID of the virtual switch to connect to. Required for `connect`, and not possible for `disconnect` |
| `adapter` | string | | Name or ID of the adapter, from [vm_info](#vm_info). Can be left out if there is only one |

- Both the new switch and the one that the adapter is connected to must be permitted with [--allow-switch](reference.md#options). An adapter cannot be disconnected from a switch that is not permitted either.
- `before` and `after` in the result hold the names of the switches. They are left out while the adapter is disconnected.
- Other settings of the adapter, such as the VLAN, stay as they are.

## Creating and deleting VMs

These tools create a VM, and delete it when it is no longer needed. They need [--allow-create](reference.md#permitting-the-creation-of-vms), and an elevated `tweezers` cannot use them. Both run as [long operations](#long-operations) and cannot be stopped once they have started.

### Mark of the created VMs

`vm_create` writes the following lines to the notes of the VM that it created.

```text
Created by tweezers 01234567-89ab-cdef-0123-456789abcdef
Folder: fedcba98-7654-3210-fedc-ba9876543210
Template: win11-clean
```

CodeBlock: Example of the notes of a created VM

Only if the ID in the first line is the ID of the VM is it taken as a VM that `tweezers` created. VMs that got another ID by copying or importing are not included. `Folder` is the name of the folder of the VM, and `Template` the name of the template it was created from.

With `--allow-create`, VMs with this mark can be used in the same way as VMs that `--allow-vm` allows. This includes VMs that other servers and sessions created. Input, power, `vm_exec` and the others need their own permissions. Without `--allow-create`, the mark has no effect on what is permitted.

The mark of a VM that is still being created starts with `Creating by tweezers`. A VM with this mark can be neither used nor deleted.

### vm_create

Creates a new VM from a template or an ISO file. The created VM is off. Start it with `start` of [vm_power](#vm_power).

Table: Arguments of vm_create

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `name` | text | ○ | Name of the new VM, up to 100 characters. The name of another VM on the host and a name in the form of an ID are refused |
| `template` | text | | Name of a template, one of `templates` in `permitted` |
| `iso` | text | | Absolute path of an ISO file in a folder that [--allow-iso](reference.md#options) permits |
| `disk_mode` | text | | Only with a template. `differencing` (differencing disk, the default) or `full` (full copy) |
| `disk_gb` | integer | | Only with an ISO file. Size of the empty disk in GB. The default is 64 |
| `generation` | integer | | Generation, 1 or 2 (default). It must fit the operating system of the template |
| `secure_boot` | text | | Certificates for Secure Boot: `windows` (default), `linux` or `off`. Generation 1 takes only `off` |
| `tpm` | boolean | | Add a virtual TPM. Only for generation 2. The setup of Windows 11 needs it. The default is `false` |
| `cpu` | integer | | Number of virtual processors. The default is 2 |
| `memory_mb` | integer | | Size of the fixed memory in MB, a multiple of 2. The default is 4096 |
| `switch` | text | | Name or ID of a virtual switch that [--allow-switch](reference.md#options) permits. Without it, the VM is not connected |

- Give either `template` or `iso`, not both.
- If a limit is below the default of `disk_gb`, `cpu` or `memory_mb`, the default is the limit. A value above the limit is an error.
- The VM starts from the disk, and then from the ISO file. An empty disk cannot start, so the VM first starts from the ISO file, and from the disk after the operating system is installed.
- Automatic checkpoints are turned off. The other settings are the defaults of Hyper-V.
- If it fails, the incomplete VM and its files are deleted. If they cannot be deleted, the error tells where they remain.

The result has `id`, `name`, `template`, `generation`, `cpu`, `memory_mb`, `disk_mode`, `disk_gb`, `tpm` and `switch`. Those that do not apply are left out.

```json
{
  "state": "done",
  "id": "01234567-89ab-cdef-0123-456789abcdef", "name": "build-1", "template": "win11-clean",
  "generation": 2, "cpu": 2, "memory_mb": 4096, "disk_mode": "differencing", "tpm": true
}
```

CodeBlock: Example of a result of vm_create

#### Disk of a template

Table: Values of disk_mode

| Value | What is created | Condition |
| --- | --- | --- |
| `differencing` | A disk that holds only the changes from the template. It is created at once and takes little space | The file of the template is read-only. The template is not changed or moved while a VM uses it |
| `full` | A full copy that is independent of the template | The free space is at least the size of the file of the template |

If the template changes, its differencing disks break. Hyper-V does not always notice the change, so no differencing disk is created for a template that is not read-only. A template that is a differencing disk itself is refused in both ways.

### vm_delete

Deletes a VM that `tweezers` created, with its disks and checkpoints. This cannot be undone. The only argument is `vm`.

- A VM that is running, paused or saved is turned off without a question and deleted. `--allow-power` is not needed.
- A VM without the [mark](#mark-of-the-created-vms) cannot be deleted, even if `--allow-vm` allows it.
- If the VM was moved out of its folder, or if the folder holds a read-only file or a template, the call is refused and nothing is deleted.
- Only virtual disks and files of Hyper-V in the folder of the VM are deleted. Templates, ISO files and disks outside the folder are not.
- The account stored for the VM is deleted too. The account of the template stays.

Table: Result of vm_delete

| Field | Description |
| --- | --- |
| `message` | That the VM was deleted |
| `account_removed` | Whether an account stored for the VM was deleted. `false` if there was none |
| `left` | Path of the folder, if unexpected files remain in it. Left out if nothing remains |

## Running commands in the guest

### vm_exec

Runs a script in a running guest and returns the output. Nothing is shown on the screen.

Table: Kind of guest and how the script runs

| Guest | Runs in | Connection |
| --- | --- | --- |
| Windows | Windows PowerShell | PowerShell Direct. The guest needs no network |
| Linux | bash, or sh if there is none | SSH. It tries a [Hyper-V socket](operations.md#setting-up-a-hyper-v-socket) first, and the network if that does not connect |

The number that Hyper-V reports for the kernel tells the kind (`kernel` of [vm_info](#vm_info)). Other kinds, and guests whose kind is not known, are an error. It is not known right after the start, and while the integration service Key-Value Pair Exchange (`key_value`) is disabled.

It signs in to the guest with the account stored with [tweezers credential](reference.md#credential). In Windows, the script runs elevated if that is an administrator.

Table: Arguments of vm_exec

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `script` | string | Yes | Windows PowerShell script, or shell script for Linux, 1 to 100000 bytes |
| `sudo` | boolean | | If `true`, run as administrator with `sudo`. Only for Linux. Default `false` |
| `timeout_seconds` | integer | | Time limit in seconds, 1 to 600. 60 if left out |

After 50 seconds, it [returns a number and goes on](#long-operations). The following fields are there when the script ended (`state` is `done`).

Table: Result of vm_exec

| Field | Description |
| --- | --- |
| `stdout` | Output of the script |
| `stderr` | Standard error of programs, and error records of PowerShell; left out if there is none |
| `failed` | Whether the script stopped early, for example with a terminating error. `false` if it ended with `exit`. In Linux, whether a signal ended the shell |
| `exit_code` | The exit code of `exit` if the script ended with it, or else that of the last program that the script ran. Left out if there is neither. In Linux, the exit code of the script |
| `shell` | What ran the script: `powershell`, `bash` or `sh` |
| `truncated` | `true` if the output was cut |

- `stdout` and `stderr` hold up to 50000 characters each. The rest is dropped, but the script runs to its end.
- Even if `failed` is `false`, a program may have failed. Check `exit_code` and `stderr` too.
- Each call uses a new session, so variables and the current directory do not remain for the next call.
- Calls for the same VM, including [copies of files](#copying-files), run one at a time, in turn. The time that a call waits is not part of `timeout_seconds`.
- What `Write-Host` of PowerShell shows is not returned.
- When the time limit is reached, the session is closed and an error is returned. The output so far is lost. Programs that the script started may still run.

```json
{
  "state": "done",
  "stdout": "Windows 11 Pro",
  "failed": false,
  "shell": "powershell"
}
```

CodeBlock: Example of a result of vm_exec

#### Scripts in Linux

- The script runs in bash or sh, whatever the login shell of the account is. Its standard input is empty, and there is no terminal.
- bash starts without reading `.bashrc` and other startup files. Environment variables that the login shell set from such files are passed on.
- If a program in the background keeps the output open, the result comes only when that program ends. Separate it, for example with `program >/dev/null 2>&1 &`.
- `sudo` uses the stored password. Without a stored password, it works only if `sudo` asks for none. `sudo` is tried first, and if it does not work, the script is not sent and the call is an error.
- At the time limit and when it is stopped, `tweezers` signs in over another connection and stops the script with the programs that it started. Programs separated with `setsid` or started as a service remain. If the script could not be stopped, the error says so.

## Copying files

These tools copy one file to or from a running guest. The account and the connection are the same as for [vm_exec](#vm_exec).

Table: Arguments of vm_copy_to and vm_copy_from

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `vm` | string | Yes | Name or ID of the VM |
| `host_path` | string | Yes | Absolute path of the file on the host, in a permitted folder |
| `guest_path` | string | Yes | Absolute path of the file in the guest, starting with a drive in Windows, such as `C:\Temp\setup.msi`, and with `/` in Linux, such as `/home/user/setup.sh` |
| `overwrite` | boolean | | If `true`, replace a file of the same name at the destination. By default `false`, and such a file is an error |

`bytes` in the result is the size, and `sha256` the hash.

```json
{"state": "done", "bytes": 1048576, "sha256": "30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58"}
```

CodeBlock: Example of a result of a copy

- The folder at the destination is not created. If it does not exist, the call is an error. To copy a folder, put it in a zip file.
- The destination is written under a temporary name and gets its own name only after the SHA-256 matched. A partial file never appears under that name.
- [--copy-limit](reference.md#options) sets the largest size.
- After 50 seconds, it [returns a number and goes on](#long-operations). There is no limit for the whole time, but a copy that makes no progress for 60 seconds is ended.
- After a failure or a stop, the temporary file is deleted. If the connection to the guest was lost, it can remain in the guest. The error gives its name then.
- An elevated `tweezers` refuses to copy, so that files are not read or written with elevated rights.

Linux guests differ as follows.

- `~` and variables in `guest_path` are not replaced. A path with a line break is refused.
- Files are read and written with the rights of the stored account, without `sudo`. For a place that only the administrator can write, copy to the home folder, and move the file with `sudo` of `vm_exec`.
- A copied file gets the default permissions of the account. The permissions and the owner of a file that it replaces are not kept. A program needs `chmod +x`.

### vm_copy_to

Copies a file of the host to the guest. `host_path` is a file in a folder permitted with [--allow-copy-to](reference.md#options).

### vm_copy_from

Copies a file of the guest to the host. `host_path` is the full path of the new file, including its name, in a folder permitted with [--allow-copy-from](reference.md#options).

Files that another program in the guest is writing, such as logs, can be copied if that program shares them. The copy has the size that the file had at the start.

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

Stops a script of `vm_exec` or a copy of a file. The only argument is `operation`, and the permission of the first tool is needed. `message` in the result says that it was stopped.

- A script or copy that waits for its turn does not start.
- The output of a stopped script is lost. Programs that it started may still run.
- After a copy was stopped, the file at the destination is as it was before.
- `vm_operation_status` returns an error for a stopped operation, which says that it was stopped.
- Operations on power, checkpoints and the configuration, creating and deleting VMs, and finished operations cannot be stopped. The call is an error.

## Diagnosis

### tweezers_doctor

Checks the settings and the environment of the running `tweezers`, and returns the problems and their remedies. It has no arguments. It changes nothing and does not try to sign in to a guest. The command [tweezers doctor](reference.md#doctor) checks the same.

Table: Elements of checks

| Field | Description |
| --- | --- |
| `item` | What was checked |
| `status` | `ok`, `warning` or `error` |
| `detail` | What was found |
| `fix` | The remedy; empty if there is none |

It also returns the values of `--allow-vm` and `--allow-switch` that were not found. It does not return the names of VMs that are not allowed.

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
| The input of another process waits until a canceled input has ended | Verified | Automated tests and a real machine (same host, Windows guest, generation 2). On the real machine, an input of 100 characters with `slow` was canceled, and a process was ended during its input |
| Lines and positions in the errors of scripts with `exit`, errors of `Write-Error`, the exit code of `exit` without a value | Verified | Automated tests and a real machine (same host, Windows guest, generation 2) |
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
| `vm_info` | Verified | Automated tests and a real machine (Windows 11 host, not elevated; Windows guest, generation 2), with the VM running and off. `kernel` also with Debian 13 and Ubuntu 26.04 |
| All states of `vm_wait`, including `exec` right after the start and after a restart, and ending with a wrong password | Verified | Same as above |
| `drag` of `vm_mouse`; region and `changed_since` of `vm_screenshot` | Verified | Same as above. Text in the box of the sign-in screen was selected by dragging |
| `save`, `pause` and `resume` of `vm_power`, and refusal of operations while paused | Verified | Same as above |
| Inserting, replacing and ejecting with `vm_dvd`, and adding a drive | Verified | Same as above, with the VM running and off |
| Changing the number of virtual processors and the memory, static and dynamic, with `vm_configure`, and changing them back | Verified | Same as above |
| Switching, disconnecting and connecting again with `vm_network` | Verified | Same as above. Switching with the VM off; disconnecting and connecting again also while it ran |
| Copying files in both directions: Japanese names, refusing to replace, a log in use, the number of a copy that takes longer than 50 seconds, stopping, equal contents | Verified | Same as above, with a file of 330 MB, at 3 to 7 MB/s |
| `vm_exec` in Linux guests: Japanese output, exit codes, the limit of the output, signals, the script not in the list of processes, the time limit and canceling, `sudo` with and without a question for the password | Verified | Automated tests and a real machine (Windows 11 host, not elevated; Debian 13 and Ubuntu 26.04, generation 2, Default Switch), with a password over a Hyper-V socket and over the network, with a private key over the network |
| Copying files in both directions in Linux guests: a file of 20 MiB, a name with spaces, quotation marks and Japanese characters, refusing to replace, a place that cannot be written | Verified | Same environment. With a password, over a Hyper-V socket and over the network |
| `exec` of `vm_wait` in Linux guests: after a restart that changes the IP address, and when the sign-in is refused | Verified | Same environment |
| `vm_exec` and copies in Linux of the Red Hat family, Ubuntu 24.04 and earlier, Linux without systemd, and with virtual switches other than Default Switch | Unverified | None |
| Creating a Linux VM from a template, `vm_exec` and deleting it: differencing disk and full copy | Verified | Automated tests and a real machine (Windows 11 host, not elevated; Debian 13, generation 2, `secure_boot` `linux`, Default Switch). The account of the template was used over the Hyper-V socket |
| Creating a Windows VM from a template, `vm_exec` and deleting it: differencing disk, with a virtual TPM | Verified | Same host. Windows 11 Pro generalized with `sysprep`, generation 2, `secure_boot` `windows`, Default Switch |
| Creating a Windows VM with a full copy | Unverified | Checked with a Linux VM |
| Creating a VM from an ISO file and installing the operating system | Verified | Same host. Debian 13 (generation 2, `secure_boot` `linux`) and Windows 11 Pro (generation 2, with a virtual TPM). For generation 1, only starting from the ISO file of Debian 13 |
| `vm_delete`: a running VM, a VM with a checkpoint, `left` when there is an unexpected file, and refusing a VM without the mark or with a read-only file | Verified | Automated tests and a real machine (same host). After the deletion, no folder remained and the template was unchanged |
| Refusing a differencing disk of a template that is not read-only and a template that is a differencing disk, and the limit of the number of VMs | Verified | Same as above |
| Cleaning up when a creation fails halfway | Verified | Automated tests. A failure halfway on a real machine was not tried |
| Refusing the creation on a host that is not prepared for virtual TPMs | Unverified | None |
| `tweezers_doctor` | Verified | Automated tests. The command that checks the same was run on a real machine |
| Refusing copies, and creating and deleting VMs, in an elevated process | Verified | Automated tests |
| `vm_info`, `vm_dvd` and `vm_network` with a VM of generation 1 | Unverified | None |
| `vm_info` and `vm_network` with a VM that has physical disks or several network adapters | Unverified | None |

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
- An input that has started cannot be stopped by canceling the call.
- Anyone who can operate Hyper-V can change the notes of a checkpoint. The mark in them prevents mistakes, not deliberate changes.
- `vm_exec` and copies work only with Windows guests, and with Linux guests that run an SSH server on port 22. They do not work with a VM whose integration service Key-Value Pair Exchange is disabled.
- Connections to Linux guests do not support other ports, SSH certificates, ssh-agent, jump hosts, or servers that combine several ways to sign in.
- If `tweezers` is killed, a script that runs in a Linux guest does not stop.
- With `vm_exec` in Windows guests, programs that write UTF-8 to a console with another code page can return garbled text.
- `vm_exec` runs calls in turn only for the `tweezers` processes of the same user. When another program or user connects to the same Windows VM with PowerShell Direct at the same time, calls can fail with errors such as an invalid credential.
- If a script of `vm_exec` runs `exit` in `Invoke-Expression`, the exit code is not known. `failed` is `true` then.
- Operations on power, checkpoints and the configuration, and creating and deleting VMs, cannot be stopped once they have started.
- Results of long operations cannot be read after `tweezers` was started again.
- Whether the image of the screen reaches the model of an agent depends on how the agent is made.
- Dragging uses the left button only.
- Each call copies one file. The dates, attributes and access rights of the file are not copied.
- Without `overwrite`, `vm_copy_from` needs a folder on a file system with hard links, such as NTFS. On exFAT, set `overwrite` to `true`.
- `started` is calculated from the uptime and can be a few seconds off. It also becomes newer when a saved VM is started, and it can move after a pause. `restarted` of `vm_wait` does not tell these from a restart.
- Copying existing VMs, exporting and importing VMs, creating templates, adding and extending disks, changing the boot order, setting up nested virtualization and creating virtual switches are not provided.
- People and programs that can operate Hyper-V can change the mark in the notes of a VM. Without the mark, `tweezers` does not treat the VM as one that it created.
- The account of a template connects to a Linux guest only over a Hyper-V socket.
