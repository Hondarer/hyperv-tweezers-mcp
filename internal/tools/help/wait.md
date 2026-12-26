# State, waiting and diagnosis

## Read the state of a VM

`vm_info` returns the state, processors, memory, integration services, network adapters, disks, DVD drives and checkpoint settings of a VM. It changes nothing and needs no option.

- `started` and `uptime_seconds` are there only while the VM runs.
- `reported_by_guest` holds the kernel (`windows`, `linux` or `other`), operating system, computer name and IP addresses. Some guests report only the kernel. Programs in the guest can change these values: do not rely on them for a decision about safety.
- `dvds` tells for each drive whether it is `empty`, holds an ISO of a permitted folder (`allowed`, with its `path`) or something else (`other`).
- What could not be read is left out, and `unavailable` names it.

## Wait for a state

`vm_wait` waits up to `timeout_seconds` (1 to 50, 50 by default) until the VM has the state in `until`. Use it instead of calling `vm_list` or `vm_screenshot` repeatedly.

| `until` | Reached when |
| --- | --- |
| `running`, `off` | The VM has this state. |
| `heartbeat` | The VM runs and its integration services answer. |
| `restarted` | The VM started after `since`, and its integration services answer. |
| `screen` | The screen can be read and has not changed for 0.6 seconds. |
| `exec` | `vm_exec` and the copy tools can sign in with the stored account. Needs `--allow-exec`, `--allow-copy-to` or `--allow-copy-from`. |

`reached` in the result is `true`, or `false` if the time was not enough. `false` is not an error: call `vm_wait` again if the VM still makes progress, and look at the screen if it does not.

`exec` ends with an error when the guest refuses the sign-in, because trying again could lock the account. It also ends with an error if no account is stored, or if the key of the SSH server of a Linux guest is not the stored one. A Windows guest that shuts down or restarts refuses the sign-in too, so wait for `restarted` or `heartbeat` first after a restart. If it is refused after that, tell the user, and do not repeat it.

### After a restart

1. Call `vm_power` with `restart`. The result holds `started`, the time of the start before the restart.
2. Call `vm_wait` with `until` set to `restarted` and `since` set to that value. Repeat it while `reached` is `false`.
3. For commands, call `vm_wait` with `until` set to `exec`. For the screen, set `until` to `screen`.

`started` also becomes newer when a saved VM is started, and it can move after a pause. For a restart from inside the guest, take `started` from `vm_info` before it.

## Wait for a change of the screen

Each tool that returns the screen gives the number of the image in `image`. Pass it to `vm_screenshot` in `changed_since` to wait until the screen differs from that image and is still again.

- `changed` in the result is `false` if nothing changed within `timeout_seconds` (1 to 50, 10 by default). The present screen is returned anyway.
- Add `x`, `y`, `width` and `height` to watch only this region, and to get only this part of the screen.
- Very small changes, such as a blinking cursor, are not noticed.
- Only the newest 8 images can be used. If the number is not known any more, take a new screenshot.

## Diagnosis

`tweezers_doctor` checks the executables, the access to Hyper-V, the options, the permitted VMs, the stored accounts and the audit log. It changes nothing and does not sign in to a guest. Each check has a `status` (`ok`, `warning` or `error`), and `fix` tells what to do. Call it when tools fail for a reason that you cannot see, and tell the user what it found.
