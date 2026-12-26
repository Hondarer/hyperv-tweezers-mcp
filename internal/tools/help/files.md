# Copying files

`vm_copy_to` sends one file from the host to a Windows or Linux guest, and `vm_copy_from` brings one back. In Windows guests both use PowerShell Direct, which needs no network. In Linux guests they use SSH: read topic `linux` too.

## Requirements

- The user started tweezers with `--allow-copy-to DIR` or `--allow-copy-from DIR`. `copy_to` and `copy_from` in the result of `vm_list` hold these folders of the host.
- The VM is running and has finished starting. `vm_wait` with `until` set to `exec` waits for that.
- The user stored an account for the VM (topic `exec`). It must be able to read or write the file in the guest.
- tweezers does not run elevated. An elevated process refuses to copy. The user can join Hyper-V Administrators and run it without elevation.

## How to copy

| Argument | Meaning |
| --- | --- |
| `host_path` | Absolute path of the file on the host, in one of the permitted folders |
| `guest_path` | Absolute path of the file in the guest: `C:\Temp\setup.msi` in Windows, `/home/user/setup.sh` in Linux |
| `overwrite` | `true` replaces a file that exists. Without it, the call fails and the file stays. |

- Both paths name the file, not only its folder. The folder must exist: create one in the guest with `vm_exec`, if that is permitted.
- For a folder or many files, make a zip file with `Compress-Archive`, copy it, and unpack it with `Expand-Archive`. For Linux guests, use `tar`, which Windows has too.
- A file that another program is still writing, such as a log, is copied from the guest as long as it was at the start.
- The result holds `bytes` and `sha256`. The receiver has compared the SHA-256 already, so you need not check it again.
- `--copy-limit` sets the largest file. `copy_limit_mb` in the result of `vm_list` tells it.

A copy that takes longer than 50 seconds goes on, and the result holds its number in `operation` (topic `overview`). `percent` counts the bytes. `vm_operation_cancel` stops a copy. Copies and scripts of `vm_exec` for the same VM run one at a time.

## When a copy fails

The file does not appear under its name until all of it has arrived, so a failed copy leaves no partial file there. If the connection to the guest was lost, a temporary file may remain in the guest. The error tells its name: delete it with `vm_exec`.

A copy that makes no progress for 60 seconds is ended.

Do not place files where the guest runs them by itself, such as a startup folder, unless the user asked for that.
