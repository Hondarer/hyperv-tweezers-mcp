---
name: tweezers-connect
description: Set up or check tweezers (an MCP server that operates Hyper-V virtual machines from the Windows host) and prepare the command that registers it with an agent. Use for requests such as "set up tweezers for my test VM", "let the agent operate this Hyper-V VM", "register tweezers with Claude Code", "allow tweezers to run commands in the VM", or "tweezers does not find my VM".
---

# Preparing a tweezers connection

Check the requirements on the Hyper-V host, agree with the user on the VMs and permissions, prepare the registration command, and check the connection. Run everything on the Windows host, in PowerShell.

## Rules

- Propose only the permissions that the purpose needs. Do not add an `--allow-*` option, or a VM, that the user did not confirm.
- Never ask for the password of a guest, and never put one in the conversation, a file or a command line. The user runs `tweezers credential set` in their own terminal.
- Do not start, stop or change a VM in this skill, and do not elevate. If a step needs an administrator, show the command and let the user run it.
- Do not register tweezers or change the settings of an agent without the user's consent.

## Procedure

### Find the executables

`tweezers.exe` and `tweezers-worker.exe` must be in the same folder and come from the same release.

1. Look where the user says they are, then in `dist/` of the repository.
2. If they are missing, ask the user to choose: download the zip from the [releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases), or build them with `make build` in the repository (needs Go 1.26 or later, the .NET 10 SDK and GNU Make).
3. After a download, compare the hash with `SHA256SUMS` before extracting.
4. Check that it runs:

```powershell
& 'C:\path\to\tweezers.exe' version
```

Use a folder that stays. An agent that uses tweezers keeps the files open, so they cannot be replaced while it runs.

### Check the membership

The user must be in Hyper-V Administrators (`S-1-5-32-578`) or run the agent elevated as a member of Administrators.

```powershell
whoami /groups | Select-String 'S-1-5-32-578'
```

If this prints nothing, recommend Hyper-V Administrators, because no elevation is needed then. The user runs this as administrator and signs in again:

```powershell
Add-LocalGroupMember -SID 'S-1-5-32-578' -Member 'DOMAIN\user'
```

### Agree on the VM

Show the VMs, and ask which ones the agent may use:

```powershell
Get-VM | Select-Object Name, Id, State
```

- Recommend a VM for testing that may break or that can be restored.
- Use the ID instead of the name if several VMs share the name. An ID also keeps working after the VM is renamed.

### Agree on the permissions

Ask what the agent shall do, and propose the options for it.

Table: Permissions

| Purpose | Option | Tell the user |
| --- | --- | --- |
| Look at the screen | none | What the screen shows is passed to the agent. |
| Use the keyboard and mouse | `--allow-input` | The agent can accept UAC prompts, which gives it administrator rights in the VM. |
| Start and stop the VM | `--allow-power` | Turning off loses unsaved data. |
| Create, apply and delete checkpoints | `--allow-checkpoint` | Applying one loses the current state of the VM. It needs `--allow-power` too, to stop the VM first. |
| Run scripts in a guest (PowerShell in Windows, bash or sh in Linux) | `--allow-exec` | Scripts run with the rights of the stored account, in Linux also as root if it may use `sudo`. |
| Copy files to a guest | `--allow-copy-to DIR` | Close to `--allow-exec`: a file can be placed where the guest runs it. Files of this folder and the folders below it can go to the VM. |
| Copy files from a guest | `--allow-copy-from DIR` | Files from the VM are placed in this folder. Check them before opening them. |
| Insert and eject ISO files | `--allow-iso DIR` | The ISO files of this folder can be used in the VM. |
| Change processors or memory | `--max-cpu N`, `--max-memory SIZE` | The VM can use this much of the host. A limit below the present value keeps the tools from returning to it. |
| Switch the network | `--allow-switch NAME` | The VM can reach the network of this switch. Give both the present switch and the new one. |

| Create VMs, and use and delete them | `--allow-create` with `--allow-template NAME=PATH` or `--allow-iso DIR` | The agent can use and delete every VM that tweezers created, also in another server or session. New VMs use disk space and memory of the host. |

For `--allow-create`, agree on the limits too: `--max-vms` (4 by default), `--max-disk` (64GB, for VMs from ISO files), `--max-cpu` and `--max-memory` (2 processors and 4 GB without them; with them, the existing VMs in `--allow-vm` can be changed too). The file of a template must be read-only. To prepare one, see [Preparing a template](../../../docs/en/user-guide.md#preparing-a-template).

Recommend empty folders made for this purpose, not a drive or the user folder, and different ones for the two directions. The folders must exist. `--copy-limit SIZE` changes the largest file, 1GB by default.

`--allow-power` and `--allow-checkpoint` can permit only some of the actions, for example `--allow-power=start,shutdown` and `--allow-checkpoint=list,create`. The actions are `start`, `shutdown`, `restart`, `turn_off`, `save`, `pause` and `resume`, and `list`, `create`, `apply` and `delete`. Propose this when the purpose does not need the others. Without a value, the option permits all.

Offer `--hide-disabled-tools` if the agent should not see tools that it cannot use. It then no longer learns from an error which option is missing.

Offer `--audit-log FILE` to record the tool calls. Its folder must exist.

### Store the account

Only for `--allow-exec`, `--allow-copy-to` and `--allow-copy-from`. Ask the user to run this in their own terminal and to tell you when it is done:

```powershell
& 'C:\path\to\tweezers.exe' credential set my-test-vm
```

For a template, the user runs `credential set --template NAME` once instead, and the VMs that are created from it use this account.

Recommend an account that is valid only in this VM. `tweezers credential list` shows the VMs and user names without the passwords.

For a Linux guest, the VM must run and have an SSH server on port 22, because the command also stores the key of that server. If it asks whether the key is the right one, the user compares it with the output of the command that it names, on the screen of the VM. `--key FILE` signs in with a private key instead of a password. See [For a Linux VM](../../../docs/en/user-guide.md#for-a-linux-vm).

### Prepare the registration

Print the registration with the agreed options. It checks the options, adds the quotes, and changes nothing:

```powershell
& 'C:\path\to\tweezers.exe' register --agent claude --allow-vm my-test-vm --allow-input
```

`--agent` takes `claude` (a command for PowerShell), `codex`, `copilot`, `vscode`, `agy` (settings to add to a file) and `json` (the command and its arguments, for any other agent). The [User Guide](../../../docs/en/user-guide.md#registering-with-an-agent) tells where the settings belong.

Show the output, and run the command or change the file if the user agrees. Keep the other servers in the file. If tweezers is registered already, show the present registration and what changes.

If the agent cannot register MCP servers but can run shell commands, use the skill `tweezers-cli` instead.

### Check the options

Run the diagnosis with the agreed options. It changes nothing and does not sign in to the guest. Explain each `error` and `warning` to the user:

```powershell
& 'C:\path\to\tweezers.exe' doctor --allow-vm my-test-vm --allow-input
```

### Check the connection

The agent loads a new server when it starts, so the user may have to start it again. Then:

1. Call `vm_list`. The agreed VMs must be in `vms`, and `permitted` must hold the agreed permissions and no others: `input` and `exec` are true or false, `power` and `checkpoint` list the actions, `copy_to`, `copy_from`, `iso` and `switches` the folders and switches, and `create` and `templates` whether VMs can be created and from which templates.
2. If the VM is running, call `vm_screenshot` once.
3. Read `tweezers_help` before operating the VM.

Report the registered command, the VMs, the permissions, and what was not checked.

## If something fails

Table: Failures

| Message | Remedy |
| --- | --- |
| `the user must be in Hyper-V Administrators or Administrators` | Check the membership, and that the user signed in again after the change. |
| `the worker was not found` | Put both executables in the same folder. |
| `the protocol versions differ` | Take both executables from the same release. |
| `does not exist or is not allowed` | Compare the name in the registration with `Get-VM`. |
| `is not permitted` | The option in the message is missing. Ask the user before adding it. |

For more, see [Troubleshooting](../../../docs/en/user-guide.md#troubleshooting) and the [Operations Guide](../../../docs/en/operations.md).
