# Limits

The settings above hold the numbers. This is what tweezers cannot do, and what to do instead.

| Not possible | Instead |
| --- | --- |
| Operating VMs of another host | Run tweezers on that host. |
| Typing characters that are not ASCII in a Linux guest | Type a command that writes them, such as `printf` with escape codes. |
| Reading the screen as text | `vm_exec` returns text in Windows guests. |
| `vm_exec` in a Linux guest | Type the command in a terminal and read the screen. |
| Copying files to or from the guest | Small text files can be written and read with `vm_exec`. |
| Dragging with the mouse | Use the keyboard or commands. |
| Seeing the desktop of an enhanced session | tweezers sees the console only (topic `input`). |
| Creating, configuring or deleting VMs | Ask the user. |
| Deleting checkpoints that tweezers did not create | Ask the user. |
| Stopping a power or checkpoint operation | Wait for it with `vm_operation_status`. |
| Reading results after tweezers was started again | Look at the VM. Let long scripts write their result to a file in the guest. |

Input operations and screenshots run one at a time. An input to a VM also waits until the input before it has returned its screen. Power and checkpoint operations run one at a time too, but separately from them. `vm_exec` runs one call at a time for each VM.
