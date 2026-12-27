# Limits

The settings above hold the numbers. This is what tweezers cannot do, and what to do instead.

| Not possible | Instead |
| --- | --- |
| Operating VMs of another host | Run tweezers on that host. |
| Typing characters that are not ASCII in a Linux guest | Write them with `vm_exec`, or type a command such as `printf` with escape codes. |
| Reading the screen as text | `vm_exec` returns text. |
| `vm_exec` and copying files with a guest that runs neither Windows nor Linux, or a Linux guest without an SSH server on port 22 | Type the command in a terminal and read the screen. For files, use the network of the guest, or an ISO file with `vm_dvd`. |
| Copying files to a place that only root can write in Linux | Copy to the home folder, and move the file with `vm_exec` and `sudo`. |
| Copying a folder | Copy a zip or tar file (topic `files`). |
| Seeing the desktop of an enhanced session | tweezers sees the console only (topic `input`). |
| Creating VMs without a template or an ISO file, copying a VM, making a template | Ask the user. |
| Deleting VMs that tweezers did not create | Ask the user. |
| Adding or resizing disks, changing the boot order | Ask the user, or create another VM (topic `create`). |
| Changing processors or memory while the VM runs | Shut it down first. |
| Deleting checkpoints that tweezers did not create | Ask the user. |
| Stopping an operation on power, checkpoints or settings, or the creation or deletion of a VM | Wait for it with `vm_operation_status`. |
| Reading results after tweezers was started again | Look at the VM. Let long scripts write their result to a file in the guest. |

Input operations and screenshots run one at a time. An input to a VM also waits until the input before it has returned its screen. Operations on power, checkpoints and settings run one at a time too, but separately from them. `vm_exec` and the copy tools run one call at a time for each VM.
