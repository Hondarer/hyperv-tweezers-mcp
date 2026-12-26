# ISO files, processors, memory and network

These tools change the settings of a VM. Read them with `vm_info` first. Each tool runs as an operation that may go on after 50 seconds (topic `overview`) and cannot be stopped.

## ISO files

`vm_dvd` needs `--allow-iso DIR`. `iso` in `permitted` of `vm_list` holds the folders.

- `insert` with `iso` set to the absolute path of an `.iso` file on the host inserts it. It takes a drive that holds an ISO of a permitted folder and replaces that ISO, or else an empty drive.
- If the VM has no DVD drive, one is added, and `drive_added` is `true`. The drive stays after `eject`. A VM of generation 1 must be off for this.
- `eject` removes the ISO files of the permitted folders from all drives.
- A drive that holds another ISO is not touched.

Hyper-V adds entries to the access rights of the ISO file so that the VM can read it.

## Processors and memory

`vm_configure` needs `--max-cpu` for `cpu`, and `--max-memory` for the memory. The VM must be off: a saved or paused VM is refused.

| Argument | Meaning |
| --- | --- |
| `cpu` | Number of virtual processors |
| `memory_mode` | `dynamic` or `static` |
| `memory_startup_mb` | Memory at the start; the fixed size for `static` |
| `memory_minimum_mb`, `memory_maximum_mb` | Range for `dynamic` |

- What you leave out stays as it is.
- Sizes are even numbers of MB, with minimum <= startup <= maximum.
- To change to `static`, give `memory_startup_mb`. To change to `dynamic`, give all three sizes.

The result holds all these settings in `before` and `after`. Keep `before`: to return to it, call the tool again with these values. If one of them is above the limit, ask the user to set it in Hyper-V Manager.

## Network

`vm_network` needs `--allow-switch`. `switches` in `permitted` of `vm_list` holds the permitted switches.

- `connect` with `switch` connects the adapter to this switch, and `disconnect` disconnects it. The VM may be running or off.
- The switch that the adapter is connected to now must be permitted too. Otherwise ask the user to add it.
- If the VM has several adapters, name one in `adapter`, with its name or ID from `vm_info`.
- `before` and `after` in the result hold the names of the switches. To return, connect to the one in `before`.

Connecting a VM to another switch can give it access to other networks. Do it only when the user asked for it.
