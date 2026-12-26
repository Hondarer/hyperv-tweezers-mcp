# Power and checkpoints

## Power

`vm_power` takes one of these actions.

| Action | Effect |
| --- | --- |
| `start` | Starts the VM. Returns when it runs; the guest may still be starting. A saved VM continues where it was. |
| `shutdown` | Asks the guest to shut down, and waits until the VM is off. The guest may refuse, for example because of unsaved work. |
| `restart` | Asks the guest to restart. Returns when the guest accepted it, with `started` for `vm_wait`. |
| `turn_off` | Cuts the power. Unsaved data is lost, and the file system of the guest may need a repair. |
| `save` | Writes the memory to the disk of the host and stops the VM. `start` continues. |
| `pause` | Stops the VM and keeps its memory in the host. |
| `resume` | Lets a paused VM continue. |

- Prefer `shutdown` to `turn_off`. If the guest does not shut down, look at the screen: a program may wait for an answer.
- `shutdown` and `restart` need the shutdown integration service in the guest. It is not available while the guest starts.
- The user can permit only some of the actions. `permitted` in the result of `vm_list` tells which.
- While a VM is paused, the screen, input, `start`, `shutdown` and `restart` are refused: use `resume` first.
- To wait for the guest after `start` or `restart`, use `vm_wait` (topic `wait`).
- A power operation does not block the screen tools: watch a slow one with `vm_screenshot`.

## Checkpoints

A checkpoint holds the state of a VM to return to. Applying one loses everything in the VM since then, unless another checkpoint holds it.

- `vm_checkpoint_list` returns the checkpoints, oldest first. `current` marks the one from which the VM runs on, and `own` those that tweezers created. tweezers knows them by a line with the ID of the checkpoint in its notes.
- `vm_checkpoint_create` creates one. The settings of the VM in Hyper-V decide whether it is a standard checkpoint (with the memory) or a production checkpoint (disks only). If the error says that the checkpoint was created, do not create it again: look at `vm_checkpoint_list`, and tell the user if one is left over.
- `vm_checkpoint_apply` returns to one. The VM must be off or saved.
- `vm_checkpoint_delete` deletes one that has `own` set. The current state of the VM is kept. Ask the user about others.

Names of checkpoints are not unique. Use the ID from the list when a name fits several.

### Try something and return

1. Create a checkpoint with `vm_checkpoint_create`, and note its ID.
2. Do the work.
3. To return, turn the VM off with `vm_power` and `turn_off`. Its current state is lost anyway.
4. Apply the checkpoint with `vm_checkpoint_apply`.
5. Start the VM with `vm_power` and `start`, and wait for the guest with `vm_wait`.
6. When the checkpoint is no longer needed, delete it with `vm_checkpoint_delete`.

Apply a checkpoint only when the user agreed to lose the current state, or when you created it for this task and nobody else has worked in the VM since then.

## When an operation takes too long

After 50 seconds, the tools answer with the number of the operation, which goes on. Call `vm_operation_status` with it and `wait` set to `true` for the result (topic `overview`). `percent` is what Hyper-V reports. It can jump, and does not tell the time that is left. Power and checkpoint operations cannot be stopped.

After the time limit of the operation, you get an error but Hyper-V continues. Check the result with `vm_list` or `vm_checkpoint_list` before you try again.
