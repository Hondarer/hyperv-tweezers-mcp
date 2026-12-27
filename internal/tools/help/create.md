# Creating and deleting VMs

`vm_create` makes a new VM on the host, and `vm_delete` removes it. Both need `--allow-create`. With this option you can also use every VM that tweezers created, without `--allow-vm`; `created` in the result of `vm_list` marks them. Input, power, scripts and the rest still need their own options.

Create a VM when a task should not touch an existing one, and delete it when the task is finished. It uses disk space and memory of the host, and the user limits how many there may be.

## Create

Give exactly one of these sources:

- `template`: a disk with an installed system that the user prepared. `templates` in `permitted` of `vm_list` holds the names. The VM is ready after one start.
- `iso`: an installation medium in a folder of `--allow-iso`. The VM gets an empty disk, and you install the system with the screen, keyboard and mouse.

| Argument | Default | Meaning |
| --- | --- | --- |
| `name` | required | Name of the new VM. No other VM of the host may have it. |
| `disk_mode` | `differencing` | With `template`: `differencing` stores only the changes and is fast; `full` copies the whole disk. |
| `disk_gb` | 64 | With `iso`: size of the disk, up to `max_disk_gb` |
| `generation` | 2 | 1 or 2. It must fit the installed system of a template. |
| `secure_boot` | `windows` | `windows`, `linux` or `off`. Use `linux` for most Linux systems. Generation 1 has only `off`. |
| `tpm` | `false` | Adds a virtual TPM. The setup of Windows 11 requires it. |
| `cpu` | 2 | Up to `create_max_cpu` |
| `memory_mb` | 4096 | Fixed memory, up to `create_max_memory_mb` |
| `switch` | none | Permitted virtual switch. Without it, the VM has no network. |

A default that is above its limit is lowered to the limit. The result holds the values that were used, and the `id`. Use the ID or the name for the other tools.

The VM is off. Start it with `vm_power`, which needs `--allow-power`.

### From a template

1. Call `vm_create` with `template`.
2. Call `vm_power` with `start`, and then `vm_wait` with `until` set to `exec` if scripts are permitted. A new Windows VM may still show its first setup then, or restart once more: look at the screen before you use the desktop.
3. Do the work. The account that the user stored for the template works for all its VMs. If none is stored, ask the user to run `tweezers credential set --template NAME` on the host.

In a Linux guest, the account of a template is used only over a Hyper-V socket (topic `linux`), because the network could lead to another computer. Without the socket, the user has to store an account for each VM.

### From an ISO file

1. Call `vm_create` with `iso`, and start the VM. It starts from the disk first, and from the ISO file while the disk is empty.
2. Windows media ask to press a key within a few seconds after the start. Send `space` with `vm_key` some times right after `vm_power`.
3. Install the system with the input tools. Ask the user about licenses, product keys and accounts.
4. For scripts and copies, the user stores the account with `tweezers credential set VM`.

## Delete

`vm_delete` deletes a VM that tweezers created, with its disks and checkpoints. This cannot be undone.

- It does not ask whether the VM runs: it turns it off. Copy the results that you need first (topic `files`).
- It also deletes the account that is stored for this VM. That of the template stays, and so do the template and the ISO file.
- `left` in the result names a folder with files that Hyper-V did not make. tweezers does not delete them. Tell the user.
- It refuses when the folder of the VM holds a read-only file or a template, or when the VM was moved. Tell the user.
- VMs that tweezers did not create can never be deleted, also not with `--allow-vm`.

Delete only VMs that you created for your task. `created` is also true for VMs of other agents and sessions. Ask the user about those.

## Errors

| Error | What to do |
| --- | --- |
| `the host has ... VMs that tweezers created ...` | Delete a VM of yours, or ask the user which one can go. |
| `this name cannot be used ...` | Choose another name. |
| `the file of this template is not read-only ...` | Use `disk_mode` `full`, or ask the user to set the attribute. |
| `this host is not prepared for virtual TPMs ...` | Tell the user. Without `tpm`, other systems than Windows 11 can be installed. |
| `creating and deleting VMs is disabled when elevated ...` | Ask the user to run tweezers without elevation, as a member of Hyper-V Administrators. |
| `Files remain in ...` | The creation failed, and tweezers could not remove everything. Tell the user the folder. |

Creating and deleting run as operations that may go on after 50 seconds (topic `overview`) and cannot be stopped. A full copy of a large template can take minutes.
