# What is permitted

The user decides with the options of tweezers what an agent can do. The settings are fixed while the server runs, and no tool changes them. `vm_list` returns what is permitted in `permitted`.

| Option | Permits |
| --- | --- |
| `--allow-vm NAME` | Using this VM (name or ID). A value in the form of an ID is never taken as a name. Without the option, no VM can be used. |
| `--allow-input` | `vm_type`, `vm_key`, `vm_mouse` |
| `--allow-power` | `vm_power` |
| `--allow-checkpoint` | `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` |
| `--allow-exec` | `vm_exec`, with the account that the user stored for the VM |

The screen of an allowed VM can always be read.

## When a call is refused

| Error | What to do |
| --- | --- |
| `this is disabled; ...` | The option is not set. Tell the user which one is needed and why. The server must be started again with it. |
| `VM "..." does not exist or is not allowed; ...` | Check the name with `vm_list`. `hidden` counts the VMs that are not allowed; their names are not told. |
| `... VMs are named "..."` | Use the ID from `vm_list`. |
| `this checkpoint does not have the mark of tweezers ...` | Ask the user to delete it in Hyper-V Manager. |
| `no account is stored for this VM; ...` | Ask the user to store one (topic `exec`). |
| `... must be ...`, `... is required`, `unknown argument; ...` | Nothing was done. Correct the argument. The error does not repeat the value. |
| `the audit log could not be written` | Nothing was done. Tell the user to check the file of `--audit-log`. |

Do not work around a refusal, for example by operating Hyper-V on the host with other tools. Ask the user.

## What is recorded

With `--audit-log`, each tool call is recorded with its time, a number of the call, tool, VM and details, also when it is refused. A failure adds another line with the same number. Typed text and scripts are not recorded, only their length.
