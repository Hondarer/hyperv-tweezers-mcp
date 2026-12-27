# tweezers Operations Guide

> [!NOTE]
> This is a translation. The [Japanese version](../ja/operations.md) is authoritative if the two differ.

This guide covers choosing permissions, handling accounts and the audit log, and updating, for the safe use of `tweezers`.  
For the setup, see the [User Guide](user-guide.md); for the list of options, see the [Reference](reference.md).

## Contents

- [Security model](#security-model)
- [Choosing permissions](#choosing-permissions)
- [Choosing folders, switches and limits](#choosing-folders-switches-and-limits)
- [When creating VMs is permitted](#when-creating-vms-is-permitted)
- [When used from a shell](#when-used-from-a-shell)
- [Guest accounts](#guest-accounts)
- [Approval in the agent](#approval-in-the-agent)
- [Managing the audit log](#managing-the-audit-log)
- [Updating](#updating)
- [Removing tweezers](#removing-tweezers)
- [Checklist](#checklist)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## Security model

With `--allow-input`, the agent can also accept UAC prompts. This is the same as giving it administrator rights in the VM. `tweezers` does not determine whether the agent's own action caused a prompt. The guidance tells the agent so, but nothing enforces it.

Use it with VMs that may break or that you can restore.

Table: Safeguards

| Safeguard | Content |
| --- | --- |
| Limited VMs | Only VMs named with `--allow-vm` can be used. Even the names of other VMs are not told |
| Limited operations | By default the screen can only be viewed. Input, power, checkpoints, running commands, copying files, changing the configuration and creating VMs are permitted one by one |
| Limited ranges | Folders limit copies and ISO files, virtual switches the network, and upper limits the virtual processors and the memory. For creating VMs, the templates or ISO files, the number and the size are limited |
| Protected checkpoints and VMs | Only those that `tweezers` created can be deleted |
| Handling of secrets | No tool returns the stored accounts. Typed text, scripts and the contents of copied files are not kept in the audit log |
| Records | With `--audit-log`, operations that change a VM are recorded before they are done |

The following cannot be prevented.

- **Other operations on the host**: an agent that can run commands on the host can operate Hyper-V without `tweezers`. Limit commands on the host with the approval in the agent.
- **Text in the VM that misleads**: the screen or output of a VM can hold text that looks like instructions to the agent. The agent is told not to follow it, but permit less for VMs that handle untrusted content.
- **Effects over the network**: if the VM can reach other machines, operations in the VM reach them too. Disconnect the VM from the network if it is not needed.

## Choosing permissions

Add only the options that the purpose needs.

Table: Purposes and permissions

| Purpose | Options to add | What comes with it |
| --- | --- | --- |
| Have the screen described | `--allow-vm` only | What the screen shows is passed to the agent |
| Have the screen operated | `--allow-input` | The agent can accept UAC prompts |
| Leave only starting and shutting down to the agent | `--allow-power=start,shutdown` | You stop a guest that does not respond |
| Leave turning off and restarting to it too | `--allow-power` | Turning off loses unsaved data. Saving, pausing and resuming are permitted too |
| Have states kept to return to | `--allow-checkpoint=list,create` | Checkpoints accumulate and use disk space. You apply and delete them |
| Have something tried and undone | `--allow-checkpoint` and `--allow-power` | Applying loses the current state of the VM |
| Have commands run | `--allow-exec` | Scripts can run with the rights of the stored account. In Linux also as administrator, if the account may use `sudo` |
| Have files copied to the VM | `--allow-copy-to DIR` | Every place that the stored account can write can be written |
| Have result files brought back | `--allow-copy-from DIR` | Files that were created in the VM are placed on the host |
| Have something installed from an ISO | `--allow-iso DIR` | Programs in the ISO can run in the VM |
| Have different sizes tried | `--max-cpu N`, `--max-memory SIZE` | Resources of the host can be used up to the limits |
| Have the network switched | `--allow-switch NAME` | The VM reaches the network behind that switch |
| Have things tried in a new VM | `--allow-create` with `--allow-template NAME=PATH` or `--allow-iso DIR` | Disk space and memory of the host are used. The VMs that `tweezers` created can be used and deleted without a question |

- `--allow-power` and `--allow-checkpoint` can [permit some of the actions](reference.md#permitting-some-of-the-actions), written after `=`. Without a value, they permit all.
- An ID is safer than a name for a VM. Allowing a name also allows another VM that is given the same name. Allowing an ID does not allow another VM that has this ID as its name. `Get-VM | Select-Object Name, Id` shows the IDs.
- To give VMs different permissions, register `tweezers` under different names, such as `tweezers-lab` and `tweezers-build`, each with its own options.

## Choosing folders, switches and limits

> [!WARNING]
> `--allow-copy-to` is close to `--allow-exec`. A file that is placed in a startup folder of the guest, for example, can run as a program.

- **Use folders made for this**: create empty folders for copies and ISO files. With the root of a drive or your user folder, unrelated files could be copied to the VM. The permission includes the folders below.
- **Separate the two directions**: if the same folder is used for both, a file that was created in one VM can be copied to another without being checked.
- **Do not trust files from the VM**: programs in the VM decide what they contain. Check them before you open them on the host.
- **Permit only the switches that are needed**: permit both the switch before and the one after the change. Several virtual switches can have the same name, so an ID is safer. `Get-VMSwitch | Select-Object Name, Id` shows the IDs.
- **Set limits not below the present values**: if `--max-cpu` or `--max-memory` is below the present value, the tools cannot return to it after a change.

An elevated `tweezers` cannot copy files. Join Hyper-V Administrators and use it without elevation.

## When creating VMs is permitted

With `--allow-create`, the agent can work in a new VM without touching the existing ones. It can delete a VM that is no longer needed, with its disks.

> [!WARNING]
> A server with `--allow-create` can also use and delete VMs that another server or session created. To keep a VM, remove the line `Created by tweezers` from its notes in Hyper-V Manager after it was created. To go on using it, allow it with `--allow-vm`.

- **Decide on the number and the size**: give `--max-vms`, `--max-disk`, `--max-cpu` and `--max-memory` that fit the free resources of the host. Differencing disks grow with use too.
- **Connect to a network only if it is needed**: without `--allow-switch`, the created VMs are not connected. `vm_exec` and copies need no network in Windows guests, and in Linux guests with a Hyper-V socket.
- **Use disposable accounts for templates**: all VMs that are created from a template have the same password. Use one that you use nowhere else.

### Managing templates

To create a template, see the [User Guide](user-guide.md#preparing-a-template).

- **Make them read-only**: if a template changes, all VMs with a differencing disk of it break.
- **Update them in another file**: store an updated template as a file with a new name, and change `--allow-template`. Delete the old file after all VMs that use it are deleted.
- **Use a folder of their own**: keep templates apart from the folder of the VMs (`--create-dir`). To make a template from the disk of a created VM, copy the disk first.

### Cleaning up what remains

If `tweezers` or the host stops during a creation, an incomplete VM or folder can remain. [tweezers doctor](reference.md#doctor) tells where, as `unfinished VM` and `folder without a VM`.

1. Check that no other server or session is creating a VM.
2. Delete an `unfinished VM` in Hyper-V Manager.
3. Check in Hyper-V Manager that no VM uses the folder, and delete the folder. The folder of a VM whose mark was removed from the notes is shown as `folder without a VM` too.

If the result of `vm_delete` has `left`, unexpected files remain in that folder. Look at them before you delete it.

## When used from a shell

For an agent that cannot register an MCP server, the user [starts a session](cli-without-mcp.md). Choose the permissions in the same way as for an MCP registration.

- Keep a session running only while it is needed. While it runs, every program that runs as the same user can operate the VMs within its permissions.
- If it is started in an elevated terminal, programs that are not elevated can operate the VMs within its permissions too. Joining Hyper-V Administrators and starting it without elevation is recommended.
- Images of the screen are deleted when the session ends. Images saved with `--image` stay; delete them when they are no longer needed.
- Limit the commands that the shell of the agent may run to `tweezers tools` and `tweezers call`.

## Guest accounts

`vm_exec`, copies of files and `exec` of `vm_wait` sign in to the guest with the account stored with `tweezers credential set`. The account is kept in the Windows Credential Manager of the user who runs the command.

> [!WARNING]
> Programs that run as the same user on the host can read the stored accounts. Use accounts that are valid only in the test VM. Do not store domain accounts or passwords that you use elsewhere.

- If the work needs no administrator rights, store the account of a standard user.
- An account belongs to the ID of the VM. Store it again after recreating the VM. For VMs that are created from a template, [store it for the template](reference.md#credential) once instead of for each VM.
- Look for accounts that are no longer used with `tweezers credential list`, and delete them with `tweezers credential delete`.
- After changing the password in the guest, run `tweezers credential set` again.

### Accounts of Linux guests

- **Limit administrator rights**: with an account that may use `sudo`, the agent can run scripts as administrator. If that is not needed, store an account that may not use `sudo`.
- **Use a private key of its own**: a private key with a passphrase is stored decrypted. Create and store a key for this VM only, not one that you also use for other servers.
- **Check the key of the server**: over the network, the key of the server is the only thing that identifies the guest. Compare the fingerprint with the one on the screen of the VM before you store it. No password is sent to a server with another key.
- **Look into errors about another key**: if you did not install Linux again, another computer may use the same IP address.

### Setting up a Hyper-V socket

With Hyper-V sockets, the host and a VM communicate without a network. If the SSH server of a Linux guest listens there, neither an IP address nor a firewall rule is needed. The other end is always that VM, so its key need not be checked either. `tweezers` tries the Hyper-V socket first, and the network if that does not connect.

In a Linux guest with systemd, create this file.

```ini
[Socket]
ListenStream=vsock::22
Accept=yes

[Install]
WantedBy=sockets.target
```

CodeBlock: `/etc/systemd/system/sshd.socket` in the guest

Then run the following in the guest. The settings for SSH over the network do not change.

```shell
sudo systemctl daemon-reload
sudo systemctl enable --now sshd.socket
```

CodeBlock: Starting to listen on the Hyper-V socket

> [!NOTE]
> If there is an `sshd.socket` in `systemd/system` of `/etc` or `/usr/lib` already, use another name, such as `sshd-vsock.socket`. That also needs an `sshd-vsock@.service`, a copy of `sshd@.service`.

## Approval in the agent

Tools that change a VM have the annotation `destructiveHint`, and read-only tools `readOnlyHint` ([Tool annotations](tools.md#tool-annotations)).

For VMs that matter, set the agent to ask for your approval at least before these tools run.

- `vm_exec`, `vm_copy_to`
- `vm_power`
- `vm_checkpoint_apply`, `vm_checkpoint_delete`
- `vm_configure`, `vm_network`, `vm_dvd`
- `vm_create`, `vm_delete`

`vm_operation_cancel` only stops scripts and copies that were started through the same server or session, so permitting it automatically has little effect.

`vm_type`, `vm_key` and `vm_mouse` are called many times in a row. If approving each call is not practical, permit them automatically only for VMs with a checkpoint to return to.

For an example of the settings of Claude Code, see the [User Guide](user-guide.md#claude-code).

## Managing the audit log

By default no audit log is kept. Turn it on with `--audit-log FILE`. For the format, see the [Reference](reference.md#audit-log).

- Create the folder first. If you register several servers, use a separate file for each.
- The log holds the names of VMs, the keys that were pressed, the positions that were used, and the paths of copied files, ISO files and the created VMs. If characters were entered one by one with `vm_key`, they are in it too.
- To switch files, end the agent so that `tweezers` stops, and then move the file.
- If the file can no longer be written, operations that cannot be recorded are not done and return an error. Watch the free space of the disk.

The following command extracts the calls that were refused or failed.

```powershell
Get-Content .\tweezers.jsonl -Encoding utf8 | ConvertFrom-Json |
    Where-Object { $_.PSObject.Properties['error'] } | Select-Object time, call, tool, vm, error
```

CodeBlock: Extracting the calls that were refused or failed

## Updating

1. End the agent, and check that `tweezers.exe` and `tweezers-worker.exe` are not running.
2. Check the [release notes](https://github.com/Hondarer/hyperv-tweezers-mcp/releases) for incompatible changes.
3. Check the new zip as described in the [User Guide](user-guide.md#getting-the-executables), and replace both executables.
4. Check the version with `tweezers version`, and start the agent again.
5. If something does not work, run [tweezers doctor](reference.md#doctor) with the options of the registration.

The stored accounts remain after an update.

`vm_checkpoint_delete` cannot delete checkpoints whose notes hold only `Created by tweezers` without an ID. If you do not need them, delete them in Hyper-V Manager.

## Removing tweezers

1. Delete the registration in the agent (`claude mcp remove tweezers` for Claude Code).
2. Delete the VMs that are not needed. The first line in the notes of a VM that `tweezers` created starts with `Created by tweezers`.
3. Delete the accounts that `tweezers credential list` shows with `tweezers credential delete`.
4. Delete the executables and the audit log.

Checkpoints that `tweezers` created remain. If you do not need them, delete them in Hyper-V Manager.

## Checklist

- `--allow-vm` names only the VMs that are needed.
- Only the `--allow-*` options that the purpose needs are set.
- The folders for copies and ISO files hold only files that may go to the VM.
- With `--allow-create`, the limits for the number and the size fit the free resources of the host.
- There is a checkpoint or a backup to return to.
- The stored account is valid only in that VM.
- `--audit-log` and the approval in the agent are set as needed.

## Verified scope

Table: Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Refusing VMs and operations that are not allowed, and not returning the names of other VMs | Verified | Automated tests |
| Not deleting checkpoints and VMs that `tweezers` did not create | Verified | Automated tests and a real machine (see the [Tool Reference](tools.md#verified-scope)) |
| Not keeping text, scripts and copied contents in the audit log, and not doing what cannot be recorded | Verified | Automated tests |
| Refusing files outside the permitted folders and links that lead outside, for copies and ISO files | Verified | Automated tests |
| Refusing virtual switches that are not permitted, and processors and memory above the limits | Verified | Automated tests |
| Storing, reading and deleting accounts, private keys and server keys | Verified | Automated tests that use Windows Credential Manager |
| Sending no password over the network to a server with another key or without a stored one | Verified | Automated tests (SSH server for tests) |
| Setup of the Hyper-V socket in Linux guests, also after a restart | Verified | Real machine (Windows 11 host, not elevated; Debian 13 and Ubuntu 26.04, generation 2) |
| Setup with a name other than `sshd.socket` | Unverified | None |
| Cleaning up what remains when the process or the host stops during a creation | Unverified | What the diagnosis shows is checked by automated tests. A folder without a VM was checked on a real machine too |

## Limitations

- Permissions belong to a server or a session, not to a VM.
- Nothing enforces a decision on a UAC prompt based on its content.
- `tweezers` itself does not ask the user for confirmation. Use the approval in the agent.
- Nothing protects the audit log against changes. Programs that run as the same user on the host can change the file.
