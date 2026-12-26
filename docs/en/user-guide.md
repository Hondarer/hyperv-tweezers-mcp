# tweezers User Guide

> [!NOTE]
> This is a translation. The [Japanese version](../ja/user-guide.md) is authoritative if the two differ.

This guide covers the steps from getting `tweezers` and registering it with an agent to operating Hyper-V virtual machines (VMs).  
For choosing permissions and handling accounts, see the [Operations Guide](operations.md); for the list of options, see the [Reference](reference.md).

## Contents

- [How it works](#how-it-works)
- [Requirements](#requirements)
- [Getting the executables](#getting-the-executables)
- [Storing a guest account](#storing-a-guest-account)
- [Registering with an agent](#registering-with-an-agent)
- [Checking the setup](#checking-the-setup)
- [Usage](#usage)
- [Troubleshooting](#troubleshooting)
- [Verified scope](#verified-scope)
- [Limitations](#limitations)

## How it works

`tweezers` is an MCP server that runs on the Hyper-V host. MCP (Model Context Protocol) is a convention for giving agents external tools.

It reads the screen and sends keyboard and mouse input through the management interface of Hyper-V (WMI). It therefore also reaches the sign-in screen and UAC prompts (the screens that ask for the use of administrator rights), and nothing needs to be installed in the VM.

```mermaid
flowchart LR
    Agent["Coding agent"]
    subgraph Host["Hyper-V host (Windows x64)"]
        T["tweezers.exe<br/>permission checks, audit log"]
        W["tweezers-worker.exe"]
        P["Windows PowerShell 5.1"]
        H["Hyper-V"]
        T --> W
        T -->|"vm_exec, copies (Windows)"| P
        W -->|"WMI"| H
        P -->|"PowerShell Direct"| H
    end
    VM["VM"]
    Agent <-->|"standard input and output (MCP)"| T
    H --> VM
    T -->|"vm_exec, copies (Linux, SSH)"| VM
```

Figure: Structure of tweezers

`tweezers` runs only while an agent uses it. It installs no service and listens on no network port.

## Requirements

Table: Requirements

| Item | Condition |
| --- | --- |
| Host | Windows (x64) with Hyper-V enabled |
| User | Member of Hyper-V Administrators or Administrators |
| Agent | One that can register MCP servers on standard input and output, running on the same host as `tweezers` |
| Guest | No condition for the screen and input. For `vm_exec` and copying files, Windows, or Linux with an SSH server |

Members of Hyper-V Administrators need no elevation. The following command tells whether you are one. `S-1-5-32-578` is the identifier of Hyper-V Administrators.

```powershell
whoami /groups | Select-String 'S-1-5-32-578'
```

CodeBlock: Checking the membership in Hyper-V Administrators

If it prints nothing, run the following in PowerShell opened as administrator, and sign in again.

```powershell
Add-LocalGroupMember -SID 'S-1-5-32-578' -Member "$env:USERDOMAIN\$env:USERNAME"
```

CodeBlock: Adding a user to Hyper-V Administrators

> [!NOTE]
> If you elevated with another administrator account, `$env:USERNAME` is the name of that account. Replace it with the name of the user to add.

## Getting the executables

A zip with both executables is attached to the [GitHub Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases). Running them needs neither Go nor .NET.

1. Download `hyperv-tweezers-mcp-<version>-windows-amd64.zip` and `SHA256SUMS`.
2. Check that the hash of the zip matches `SHA256SUMS`.
3. Extract the zip and put `tweezers.exe` and `tweezers-worker.exe` in the same folder.

```powershell
Get-FileHash .\hyperv-tweezers-mcp-*-windows-amd64.zip -Algorithm SHA256
Get-Content .\SHA256SUMS
```

CodeBlock: Checking the hash

With the GitHub CLI, you can also check that the release workflow of this repository built the zip.

```shell
gh attestation verify hyperv-tweezers-mcp-<version>-windows-amd64.zip --repo Hondarer/hyperv-tweezers-mcp
```

CodeBlock: Checking the build provenance

The executables are not signed. To build them from source, see the [Development Guide](development.md#building).

## Storing a guest account

This is needed only for `vm_exec` and copying files. Run the following on the host once per VM. It asks for the user name and the password.

```shell
tweezers credential set my-test-vm
```

CodeBlock: Storing an account

The account is kept in Windows Credential Manager, and no tool returns it. Use an account that is valid only in the test VM ([Operations Guide](operations.md#guest-accounts)).

### For a Linux VM

`tweezers` signs in to Linux guests with SSH. Run an SSH server (such as OpenSSH) on port 22 of the guest, and store the account while the VM runs. The command then also gets the key of the server and stores it. From then on, this key shows that the right VM answers.

```shell
tweezers credential set my-linux-vm
tweezers credential set --key C:\Users\USER\.ssh\id_ed25519 my-linux-vm
```

CodeBlock: Storing the account of a Linux VM (with a password and with a private key)

- If the connection goes over the network, the command shows the fingerprint of the key and asks whether it is the same. Run `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the screen of the VM, and compare the value that starts with `SHA256:`.
- With a private key, the password is used only for `sudo`. Leave it empty and press Enter if you do not use `sudo`, or if `sudo` asks for no password.
- The address is found automatically. If it is not, give an IP address or a host name with `--address`, or [set up a Hyper-V socket](operations.md#setting-up-a-hyper-v-socket).

> [!IMPORTANT]
> Run this command yourself. Do not write the password in the conversation with the agent.

## Registering with an agent

The following examples permit reading the screen of the VM `my-test-vm` and keyboard and mouse input. Replace `C:\path\to` with the folder of the executables. For the options that permit other operations, see [Choosing permissions](operations.md#choosing-permissions).

### Creating the registration

`tweezers register` prints the command or the settings for the registration. It adds the quotes that names and paths with spaces need. It changes no settings.

```shell
C:\path\to\tweezers.exe register --agent claude --allow-vm my-test-vm --allow-input
```

CodeBlock: Printing the registration command for Claude Code

`--agent` takes `claude`, `codex`, `copilot`, `vscode`, `agy` and `json` ([register](reference.md#register)). The following sections show what is printed and where it belongs.

### Claude Code

```shell
claude mcp add tweezers "--" C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

CodeBlock: Registering with Claude Code

> [!NOTE]
> The quotes of `"--"` are needed. When `claude` was installed with npm and is run from PowerShell, PowerShell removes `--` without quotes.

To let it use the read-only tools without approval, write the following in the settings file.

```json
{
  "permissions": {
    "allow": [
      "mcp__tweezers__tweezers_help",
      "mcp__tweezers__tweezers_doctor",
      "mcp__tweezers__vm_list",
      "mcp__tweezers__vm_info",
      "mcp__tweezers__vm_wait",
      "mcp__tweezers__vm_screenshot",
      "mcp__tweezers__vm_checkpoint_list",
      "mcp__tweezers__vm_operation_status"
    ]
  }
}
```

CodeBlock: Example of `.claude/settings.json`

### VS Code

```json
{
  "servers": {
    "tweezers": {
      "type": "stdio",
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
    }
  }
}
```

CodeBlock: Example of `.vscode/mcp.json`

### Codex CLI

```toml
[mcp_servers.tweezers]
command = "C:\\path\\to\\tweezers.exe"
args = ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
```

CodeBlock: Example of `~/.codex/config.toml`

### GitHub Copilot CLI

```json
{
  "mcpServers": {
    "tweezers": {
      "type": "local",
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"],
      "tools": ["*"]
    }
  }
}
```

CodeBlock: Example of `~/.copilot/mcp-config.json`

### Antigravity

```json
{
  "mcpServers": {
    "tweezers": {
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
    }
  }
}
```

CodeBlock: Example of `~/.gemini/config/mcp_config.json`

### Other agents

Any agent that can register MCP servers on standard input and output works in the same way. `tweezers register --agent json` prints the command and the arguments.

To let an agent do the checks for the registration, use the skill [`tweezers-connect`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-connect/SKILL.md).

## Checking the setup

First check that the executable runs.

```shell
C:\path\to\tweezers.exe version
```

CodeBlock: Checking the version

After the registration, tell the agent: "Use vm_list of tweezers and tell me which VMs you can use." If it returns the name and state of the allowed VM and what is permitted, the setup is complete.

## Usage

Tell the agent what you want in plain words.

Table: Examples of instructions

| Example | Tools mainly used |
| --- | --- |
| Look at the screen of the VM and tell me what it shows | `vm_screenshot` |
| Start the VM and wait until the sign-in screen appears | `vm_power`, `vm_wait`, `vm_screenshot` |
| Start the installer and go through it with the default settings | `vm_key`, `vm_type`, `vm_mouse` |
| Find out the version of the operating system and the free space of the VM | `vm_exec` |
| Copy this installer to the VM, run it, and bring back the log | `vm_copy_to`, `vm_exec`, `vm_copy_from` |
| Set the memory to 2 GB and check that the VM starts | `vm_configure`, `vm_power`, `vm_wait` |
| Create a checkpoint, try it, and go back when you are done | `vm_checkpoint_create`, `vm_power`, `vm_checkpoint_apply` |

- **Leave to `vm_exec` what a command can do**: the output comes back as text, which is more reliable than reading a screen.
- **Keep a way back**: tell the agent to create a checkpoint before operations with unknown effects.
- **Let it read the guide**: if the agent does not use the tools well, tell it to read `tweezers_help` first.

The agent is told to accept only UAC prompts of programs that it started itself. It asks you about any other prompt.

## Troubleshooting

First run `tweezers doctor` with the options of the registration. It checks the executables, the rights, the VMs, the folders and the accounts, and prints the problems and their remedies. It changes nothing.

```shell
C:\path\to\tweezers.exe doctor --allow-vm my-test-vm --allow-input
```

CodeBlock: Checking the settings and the environment

If the agent can use the tools, you can also tell it: "Check with tweezers_doctor."

Table: Symptoms and remedies

| Symptom | Remedy |
| --- | --- |
| `the user must be in Hyper-V Administrators or Administrators` | Add the user to the group and sign in again ([Requirements](#requirements)) |
| `the worker was not found` | Put `tweezers-worker.exe` in the same folder as `tweezers.exe` |
| `the protocol versions differ` | Use both executables from the same release |
| A VM `does not exist or is not allowed` | Check the name in `--allow-vm`, correct the registration and start the server again |
| A tool returns `is not permitted` | Add the option in the message to the registration and start the server again |
| Typed symbols change in a Linux guest | Have the agent set `layout` to the keyboard layout of the guest ([vm_type](tools.md#vm_type)) |
| Typed text does not appear in PowerShell in a Windows guest | Have the agent open PowerShell without PSReadLine and type there ([Typing at a PowerShell prompt](tools.md#typing-at-a-powershell-prompt)) |
| Part of the typed text is missing, for example in Notepad | Have the agent set `slow` ([When characters are lost](tools.md#when-characters-are-lost)) |
| The screen in an enhanced session differs from that of the tools | The tools operate the console. Close the enhanced session first ([Limitations](tools.md#limitations)) |
| `the guest does not offer the shutdown integration service` | Wait until the guest has started |
| `no account is stored for this VM` | [Store an account](#storing-a-guest-account) |
| `it is not known yet whether this guest runs Windows or Linux` | Wait until the guest has started. If the error stays, enable the integration service Key-Value Pair Exchange in the settings of the VM |
| `no SSH server of this guest answered` | Check the SSH server and the firewall in the Linux guest. If the server runs, store its address with `--address`, or [set up a Hyper-V socket](operations.md#setting-up-a-hyper-v-socket) |
| `its key is not stored` | [Store the account again](#for-a-linux-vm) while the VM runs |
| `the SSH server has another key than the stored one` | Store the account again only if you know the reason, such as a new installation of Linux. Otherwise find out which computer answered |
| `the SSH server refused the stored account` | Check the user name and the password or key, and store the account again. After repeated tries, the server may lock you out |
| `the VM is paused` | Have the agent resume it with `resume` of `vm_power`. This needs `--allow-power` |
| `file transfer is disabled when elevated` | Join Hyper-V Administrators and use it without elevation ([Requirements](#requirements)) |
| `the user must also allow the current switch` | Permit the virtual switch of the present connection with `--allow-switch` too |

## Verified scope

Table: Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Registration with Claude Code | Verified | Claude Code 2.1.355 on Windows 11. Registered with the output of `register`, and called `tweezers_help` and `vm_list` |
| Registration with VS Code | Verified | Chat (Copilot) of VS Code 1.151.1. As above |
| Registration with Codex CLI | Verified | Codex CLI 0.179.0. As above |
| Registration with GitHub Copilot CLI | Verified | GitHub Copilot CLI 1.0.123. As above |
| Registration with Antigravity | Verified | Antigravity CLI (`agy`) 1.5.28. As above |
| Registration with other agents | Unverified | None |
| Operating VMs with the tools | Verified | See the [Tools Reference](tools.md#verified-scope) |

## Limitations

- Windows x64 hosts only.
- VMs of other hosts cannot be operated.
- For the limitations of the operations, see the [Tools Reference](tools.md#limitations).
