# Use from a shell

An agent that cannot register an MCP server calls the same tools with `tweezers call`. This topic is for such an agent. With MCP, you do not need it.

The user starts a session in a terminal with `tweezers session start` and decides there what is permitted. Do not start one yourself: ask the user when a command ends with exit code 4.

```shell
tweezers tools                                       # list the tools
tweezers tools --schema vm_mouse                     # arguments of a tool
tweezers call vm_list
tweezers call vm_screenshot vm=my-test-vm
tweezers call vm_mouse vm=my-test-vm action=click x=100 y=200
tweezers call vm_type vm=my-test-vm text=@command.txt
tweezers call vm_exec vm=my-test-vm script=@check.ps1 --field stdout
tweezers call vm_operation_status operation=NUMBER wait=true --field stdout
```

## Arguments

| Form | Meaning |
| --- | --- |
| `KEY=VALUE` | a text, an integer, or true or false |
| `KEY=@FILE`, `KEY=@-` | the contents of a UTF-8 file or of standard input |
| `--json FILE` | a JSON object with all arguments; `-` is standard input |

`text` of `vm_type` and `script` of `vm_exec` are refused as `KEY=VALUE`, because other programs can read a command line. Never put a password in a command: ask the user to type it in the VM, or to give you the path of a file that holds it.

## Results

A JSON result is printed on one line. `--field KEY` prints only one value of it. It works for the other tools too: `--field settled` of `vm_screenshot` prints `true` or `false`, and the `image:` line goes to standard error.

An operation that takes longer than 50 seconds goes on, and the command ends with exit code 3. Its result holds the number in `operation`. If you asked for a field that is not there yet, such as `stdout`, standard output is empty and the result is on standard error. Get the final result with `vm_operation_status`, as the last example shows, and repeat that while it ends with 3.

## Images

Tools that return the screen save it as a PNG file and print `image: PATH`. Open that file to see the screen. It is deleted when the session ends. If you cannot read files outside your working folder, add `--image FILE`, and delete the file when you no longer need it.

Coordinates are pixels of the size that is printed with the image.

## Exit codes

| Code | Meaning | What to do |
| --- | --- | --- |
| 0 | success | For `vm_exec`, check `failed` and `exit_code` in the result. |
| 1 | the tool reported an error | Read standard error. Topic `policy` explains refusals. |
| 2 | wrong usage; no tool was called | Correct the command. |
| 3 | the operation goes on | Call `vm_operation_status` with the number in `operation`. Do not repeat the first command. |
| 4 | no session, or the connection was lost | Ask the user to start the session. After a lost connection, look at the VM before you repeat an input. |
| 5 | interrupted | Look at the VM before you repeat the call. |
