# What is permitted

The user decides with the options of tweezers what an agent can do. The settings are fixed while the server runs, and no tool changes them. `vm_list` returns what is permitted in `permitted`: `input` and `exec` are true or false, `power` and `checkpoint` list the permitted actions, and `copy_to`, `copy_from`, `iso` and `switches` list the folders and switches. `max_cpu` and `max_memory_mb` are 0 if they are not permitted. `create` tells whether VMs can be created and deleted, and `templates`, `max_vms`, `max_disk_gb`, `create_max_cpu` and `create_max_memory_mb` with which sources and limits.

| Option | Permits |
| --- | --- |
| `--allow-vm NAME` | Using this VM (name or ID). A value in the form of an ID is never taken as a name. Without the option, no VM can be used. |
| `--allow-input` | `vm_type`, `vm_key`, `vm_mouse` |
| `--allow-power` | All actions of `vm_power` |
| `--allow-power=start,shutdown` | Only these actions of `start`, `shutdown`, `restart`, `turn_off`, `save`, `pause` and `resume` |
| `--allow-checkpoint` | `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` |
| `--allow-checkpoint=list,create` | Only these tools of `list`, `create`, `apply` and `delete` |
| `--allow-exec` | `vm_exec`, with the account that the user stored for the VM; in Linux also as root, if that account may use `sudo` |
| `--allow-copy-to DIR` | `vm_copy_to`, for files in this folder of the host |
| `--allow-copy-from DIR` | `vm_copy_from`, into this folder of the host |
| `--copy-limit SIZE` | Nothing by itself: the largest file that can be copied |
| `--allow-iso DIR` | `vm_dvd` and `iso` of `vm_create`, for the ISO files in this folder of the host |
| `--max-cpu N` | `vm_configure`, up to this number of processors; also the limit of `vm_create`, which is 2 without it |
| `--max-memory SIZE` | `vm_configure`, up to this size of memory; also the limit of `vm_create`, which is 4096 MB without it |
| `--allow-switch NAME` | `vm_network`, for this virtual switch (name or ID); also `switch` of `vm_create` |
| `--allow-create` | `vm_create`, `vm_delete`, and the use of all VMs that tweezers created |
| `--allow-template NAME=PATH` | `template` of `vm_create`, for this virtual disk |
| `--max-vms N`, `--max-disk SIZE` | Nothing by itself: how many created VMs the host may have, and their largest empty disk |

`vm_operation_cancel` needs the option of the tool that started the operation. The screen and the settings of an allowed VM can always be read. With `--hide-disabled-tools`, tools that are not permitted are not in the list of tools.

## When a call is refused

| Error | What to do |
| --- | --- |
| `... is not permitted; ...` | Tell the user which option the error names and why it is needed. The server must be started again with it. |
| `VM "..." does not exist or is not allowed; ...` | Check the name with `vm_list`. `hidden` counts the VMs that are not allowed; their names are not told. |
| `... VMs are named "..."` | Use the ID from `vm_list`. |
| `this checkpoint does not have the mark of tweezers ...` | Ask the user to delete it in Hyper-V Manager. |
| `no account is stored for this VM; ...` | Ask the user to store one (topic `exec`). |
| An error about the SSH server, its key or `sudo` | See topic `linux`. |
| `... must be ...`, `... is required`, `unknown argument; ...` | Nothing was done. Correct the argument. The error does not repeat the value. |
| `tweezers did not create this VM ...` | Ask the user to delete it in Hyper-V Manager. See topic `create` for the other errors of `vm_create` and `vm_delete`. |
| `file transfer is disabled when elevated; ...` | Ask the user to run tweezers without elevation, as a member of Hyper-V Administrators. |
| `the VM is paused; ...` | Resume it with `vm_power`, if the task allows it. |
| `this operation is not known; ...` | The number is wrong, its result is no longer kept, or tweezers was started again. Look at the VM before you repeat the operation. |
| `the audit log could not be written` | Nothing was done. Tell the user to check the file of `--audit-log`. |

Do not work around a refusal, for example by operating Hyper-V on the host with other tools. Ask the user.

## What is recorded

With `--audit-log`, each tool call is recorded with its time, a number of the call, tool, VM and details, also when it is refused. A failure adds another line with the same number, also when the operation went on after the call was answered. That number is the `operation` of `vm_operation_status`. Typed text, scripts and the contents of files are not recorded, only their length. The paths of copied files and ISO files are recorded, and so are the settings before and after a change.
