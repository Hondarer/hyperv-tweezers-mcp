# Commands in a guest

`vm_exec` runs a script in the guest and returns its output. In Windows guests it uses Windows PowerShell through PowerShell Direct, which needs no network. In Linux guests it uses bash or sh through SSH: read topic `linux` too. Nothing shows on the screen of the VM.

## Requirements

- The user started tweezers with `--allow-exec`.
- The VM is running and has finished starting. After a start, call `vm_wait` with `until` set to `exec`.
- The user stored an account for the VM.

If no account is stored, ask the user to run this on the host. Do not ask for the password, and do not run the command yourself.

```shell
tweezers credential set VM
```

A VM that `vm_create` made from a template uses the account of the template, if none is stored for the VM itself: `tweezers credential set --template NAME`.

If you do not know what the guest runs, look at `kernel` in `reported_by_guest` of `vm_info`: `windows`, `linux` or `other`. Other systems can be used only with the screen, keyboard and mouse.

## How a script runs

- Calls for the same VM run one at a time. The time that a call waits for others is not part of `timeout_seconds`.
- Each call uses a new session. Variables, the current directory and environment variables do not remain for the next call.
- It runs with the stored account. In Windows, the script is elevated if that is an administrator, without a UAC prompt. In Linux, it runs as root only with `sudo` set to `true`.
- It cannot show windows on the desktop of the signed-in user, and nothing can be entered while it runs. Pass options that avoid questions.
- To bring a program or a large script to the guest, or a large result back, copy a file (topic `files`).
- In PowerShell, return the result as output, for example with `Write-Output`. What `Write-Host` shows is not returned. Objects are easier to read after `ConvertTo-Json` or `Format-List`.

## Result

| Field | Meaning |
| --- | --- |
| `state` | `done` if the script ended; `running` or `waiting` if it goes on (see below). The other fields are there only with `done`. |
| `stdout` | Output of the script |
| `stderr` | Standard error of programs, and error records of PowerShell |
| `failed` | PowerShell: `true` if the script stopped early, for example with a terminating error; `false` if it ended with `exit`. Linux: `true` if a signal ended the shell |
| `exit_code` | PowerShell: exit code of `exit`, or else of the last program that the script ran; absent if there is neither. Linux: exit code of the script |
| `shell` | `powershell`, `bash` or `sh` |
| `truncated` | `true` if the output was cut |

`failed` is `false` when only a program failed or an error did not end the script. Check `exit_code` and `stderr` too. To end the script at the first error, start it with `$ErrorActionPreference = 'Stop'` in PowerShell, or with `set -e` in bash.

The script runs to its end even if its output is over the limit. If the output is cut, narrow it in the script (`Select-Object -First` or `-Tail`, `head` or `tail`) or write it to a file in the guest and read it in parts.

## Scripts that take longer than 50 seconds

The call answers after 50 seconds at the latest. If the script is not finished by then, it goes on, and the result holds its number in `operation`. Call `vm_operation_status` with it and `wait` set to `true` until `state` is `done`: that result holds the output. Do not run the script again meanwhile.

`vm_operation_cancel` stops the script. Its output is lost, and programs that it started may still run. A script that still waits for its turn does not start.

## Time limit

Set `timeout_seconds` for scripts that take longer than the default, also when you get the result with `vm_operation_status`. Leave it out to use the default; 0 is an error. When the limit is reached, the session is closed and the output is lost, but programs that the script started may still run. For longer work, start it in the background in the guest, for example with a scheduled task or `systemd-run`, let it write to a file, and read that file with later calls.

## Encoding

In Windows, programs that write UTF-8 to a console with another code page can return garbled text.
