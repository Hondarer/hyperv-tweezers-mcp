# Commands and files in Linux guests

`vm_exec`, `vm_copy_to` and `vm_copy_from` reach a Linux guest through its SSH server. This topic holds what differs from Windows; the topics `exec` and `files` hold the rest. For typing in Linux guests, see topic `input`.

## Requirements

- An SSH server runs in the guest on port 22, and lets the account sign in with a password or a key.
- The user stored the account while the VM was running. This also stores the key of the SSH server, with which tweezers recognizes the guest. Ask the user to run one of these commands on the host. Do not ask for the password, and do not run the command yourself.

```shell
tweezers credential set VM
tweezers credential set --key FILE VM
```

## How tweezers connects

It tries a Hyper-V socket first, which needs no network. If the guest does not offer one, it uses the network: the address that the user stored, the addresses that the guest reported, and those that the host knows for the network adapters of the VM. An address may change; the key of the server tells whether the right guest answers.

If the network does not reach the guest, the user can store an address with `--address HOST`, or the guest can offer SSH on a Hyper-V socket. In a guest with systemd, write this to `/etc/systemd/system/sshd.socket` as root and run `systemctl enable --now sshd.socket`. Do this only if the user agrees and the guest has no `sshd.socket` yet.

```ini
[Socket]
ListenStream=vsock::22
Accept=yes

[Install]
WantedBy=sockets.target
```

A VM that was created from a template (topic `create`) can use the account of the template. Then tweezers uses only the Hyper-V socket: the key of the server is not stored for a new VM, so nothing would tell whether the right guest answers. For the network, the user stores an account for that VM.

## Scripts

- The script runs in bash, or in sh if there is no bash, whatever the login shell of the account is. `shell` in the result tells which one.
- bash starts without `.bashrc`. If the login shell reads such files, the environment variables that they export are there.
- Standard input is empty, and there is no terminal. Pass options that avoid questions, such as `-y`, or set `DEBIAN_FRONTEND=noninteractive`.
- Put `set -e` first to end the script at the first error. `exit_code` is that of the script. `failed` is `true` only if a signal ended the shell.
- A program in the background that keeps the output open delays the result until it ends. Start it like this: `program >/dev/null 2>&1 &`.

## Administrator rights

Set `sudo` to `true` to run the whole script as root. It works if the account may use `sudo`, with the stored password or without a question. Do not write a password into a script. Without `sudo`, the script has the rights of the account. As root, `sudo` makes no difference.

## Stopping

At the time limit, and when the script is stopped, tweezers signs in once more and ends the script with the programs that it started. Programs that were separated with `setsid` or started as a service go on. For work longer than the time limit, use `systemd-run` or `setsid`, let it write to a file, and read that file later.

If the error says that the script may still run, look for it with another call.

## Copying files

- `guest_path` starts with `/`. `~` and variables are not replaced.
- The file is read and written with the rights of the account, never as root. For a place that only root can write, copy to the home folder first and move the file with `vm_exec` and `sudo`.
- A copied file gets the default permissions and belongs to the account, also when it replaces another file. Run `chmod +x` for a program.
- For a folder, use `tar`.

## Errors

| Error | What to do |
| --- | --- |
| `it is not known yet whether this guest runs Windows or Linux ...` | Wait with `vm_wait` until `exec`. If it stays, the user has to enable the integration service Key-Value Pair Exchange of the VM. |
| `no SSH server of this guest answered ...` | Check in the guest that the server runs, for example on the screen. See "How tweezers connects". |
| `this Linux guest does not offer SSH over a Hyper-V socket, or not yet ...` | The VM uses the account of its template. While the guest starts, wait with `vm_wait` until `exec`. If it stays, tell the user what the error says. |
| `... its key is not stored ...` | Ask the user to store the account again while the VM runs. |
| `the SSH server has another key than the stored one ...` | Tell the user. Only if the user knows why, such as a new installation, the account can be stored again. |
| `the SSH server refused the stored account ...` | Do not repeat it: the server may lock out the host. Ask the user to check the account. |
| `sudo refused ...`, `sudo needs a password ...` | Ask the user to check the rights of the account, or to store it again with its password. |
