# Screen, keyboard and mouse

## Screen

- `vm_screenshot` returns the screen as an image, with its size in pixels as text. The VM must be running.
- Set `wait` to `true` to wait until the screen stops changing. If it keeps changing, the image is returned anyway and the text says so.
- The input tools wait in the same way and return the screen, so a separate `vm_screenshot` after an input is rarely needed. If something takes longer, such as a program that starts slowly, call `vm_screenshot` again.

## Coordinates

`x` and `y` count pixels from the top left corner of the screen, starting at 0. If you see a scaled image, convert the position to the size stated in the text. A position outside the screen is an error.

## Text

- `vm_type` types printable ASCII characters. It cannot type other characters, and has no Enter or Tab: use `vm_key`.
- Click the field first and check that it has the focus.
- For Windows guests, leave `layout` out, except at a PowerShell prompt. The characters arrive whatever the keyboard layout of the guest is.
- At a prompt of Windows PowerShell 5.1, text without `layout` does not arrive, and there is no error: PSReadLine 2.0.0 ignores input that is sent as characters. Set `layout` to `us` or `jp`, whichever the guest uses. With other layouts, some characters come out wrong.

### Linux guests

Linux guests receive key presses, not characters. `vm_type` presses the keys of the US layout, unless `layout` is `jp` for the Japanese one. Set it to the layout that the guest uses at that moment: the boot menu and the desktop may differ. With other layouts, some characters come out wrong.

## Keys

- `vm_key` takes a key with optional modifiers, joined by `+`: `enter`, `alt+f4`, `win+r`, `ctrl+alt+delete`.
- Modifiers: `ctrl`, `alt`, `shift`, `win`.
- Keys: letters, digits, `f1` to `f12`, `enter`, `tab`, `escape` (`esc`), `space`, `backspace`, `insert`, `delete` (`del`), `home`, `end`, `pageup`, `pagedown`, `left`, `right`, `up`, `down`, `win`, `menu`.
- Letters and digits mean the key at that place on a US keyboard. With a German layout in the guest, `ctrl+y` arrives as Ctrl+Z.
- Send symbols with `vm_type`.

## Mouse

`vm_mouse` moves the pointer to a pixel and then does `action`: `move`, `click`, `double_click`, `right_click` or `scroll`. For `scroll`, set `scroll` to the number of wheel steps: positive is up, negative is down. Dragging is not provided.

## Sign-in screen

Press a key or click to leave the lock screen, then select the user and type into the password field. Use only a password that the user gave you for this. Typed text is not recorded in the audit log.

## UAC prompts

Accepting a UAC prompt gives administrator rights in the VM.

- Accept a prompt only if your own action caused it and it names the program that you started.
- Otherwise do not accept it. Ask the user.
- Read the prompt on the screen before you answer it. Do not press keys in advance.

## When someone uses the VM

An enhanced session (a window of Virtual Machine Connection with its own desktop) is separate from the console that tweezers sees. While one is connected, the console shows the lock screen. Signing in there ends the enhanced session of that person, so ask the user first.
