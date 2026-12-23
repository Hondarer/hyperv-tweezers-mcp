# PowerShell in a Windows guest

`vm_exec` runs a script in Windows PowerShell in the guest through PowerShell Direct. It needs no network, and shows nothing on the screen of the VM.

## Requirements

- The user started tweezers with `--allow-exec`.
- The guest is Windows, and the VM is running and has finished starting.
- The user stored an account for the VM.

If no account is stored, ask the user to run this on the host. Do not ask for the password, and do not run the command yourself.

```shell
tweezers credential set VM
```

## How a script runs

- Make one call at a time for a VM. Calls at the same time can fail, for example with an error about the credential, and so can the calls right after them. Wait and try again.
- Each call uses a new session. Variables, the current directory and environment variables do not remain for the next call.
- It runs with the stored account. If that is an administrator, the script is elevated, without a UAC prompt.
- It cannot show windows on the desktop of the signed-in user, and nothing can be entered while it runs. Pass options that avoid questions.
- Return the result as output, for example with `Write-Output`. What `Write-Host` shows is not returned. Do not use `exit`: the output and the exit code are lost, and `failed` is `false`. Objects are easier to read after `ConvertTo-Json` or `Format-List`.

## Result

| Field | Meaning |
| --- | --- |
| `stdout` | Output of the script |
| `stderr` | Error records, and standard error of programs |
| `failed` | `true` if the script ended with a terminating error |
| `exit_code` | Exit code of the last program that the script ran; absent if it ran none |
| `truncated` | `true` if the output was cut |

`failed` is `false` when only a program failed or an error did not end the script. Check `exit_code` and `stderr` too. Put `$ErrorActionPreference = 'Stop'` first to end the script at the first error.

If the output is cut, narrow it in the script (`Select-Object -First`, `-Tail`) or write it to a file in the guest and read it in parts.

## Time limit

Set `timeout_seconds` for scripts that take longer than the default. When the limit is reached, the session is closed and the output is lost, but programs that the script started may still run. For longer work, start it in the background in the guest, for example with a scheduled task, let it write to a file, and read that file with later calls.

## Encoding

Programs that write UTF-8 to a console with another code page can return garbled text.
