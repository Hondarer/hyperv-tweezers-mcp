# Screen, keyboard and mouse

## Screen

- `vm_screenshot` returns the screen as an image, with its size in pixels as text. The VM must be running.
- A second text holds the same as JSON: `width`, `height`, `image` (the number of the image), and `settled`, which is `false` if the screen was still changing.
- Set `wait` to `true` to wait until the screen stops changing. If it keeps changing, the image is returned anyway and the text says so.
- The input tools wait in the same way and return the screen, so a separate `vm_screenshot` after an input is rarely needed. If something takes longer, such as a program that starts slowly, call `vm_screenshot` with `changed_since` set to the `image` of the last result. It waits until the screen changes (topic `wait`).
- To read small text, get only a part of the screen with `x`, `y`, `width` and `height`. `region` in the result tells its place.
- Calls of the input tools for the same VM run one at a time, each with the screen after it. The returned screen does not show the input of another call, but people and programs in the VM can still change it.

## Coordinates

`x` and `y` count pixels from the top left corner of the screen, starting at 0. If you see a scaled image, convert the position to the size stated in the text. A position outside the screen is an error. In an image of a region, add the `x` and `y` of the region.

## Text

- `vm_type` types text. It has no Enter or Tab: use `vm_key`. Control characters and invisible format characters, such as the joiner in combined emoji, are refused.
- Click the field first and check that it has the focus.
- For Windows guests, leave `layout` out. The characters, also Japanese ones and emoji, arrive whatever the keyboard layout of the guest is.
- The text of the result tells how the text was sent: as characters, or as key presses of a layout.
- Right after the start, tweezers does not know yet whether a guest runs Windows. Text that is not ASCII is refused until it does. Wait and try again.

### Characters are lost or doubled

Some programs lose part of the fast input, with and without `layout`. Notepad of Windows 11 is one of them. Set `slow` to `true` for Notepad, and when the screen shows that characters are missing: delete what was typed and type it again. `slow` waits 50 ms after each character, so 500 characters take about half a minute.

### PowerShell prompts in Windows guests

In a classic console window, PSReadLine 2.0.0 to 2.1.0 ignores input that is sent as characters, and there is no error. Windows PowerShell 5.1 comes with 2.0.0. Use the first of these that is possible:

1. Open PowerShell without PSReadLine: press `win+r`, type `conhost powershell -NoExit -Command Remove-Module PSReadLine` and press `enter`. That window has no completion and no history.
2. If the guest has Windows Terminal, open `wt powershell` in the same way. Set `slow` to `true` for text that is not ASCII: without it, a character that comes twice in a row can arrive three times.
3. In a window that is already open, set `layout` to `us` or `jp`, whichever the guest uses. This types ASCII only. With other layouts, some characters come out wrong. If an input method is on, it converts the text.

### Linux guests

Linux guests receive key presses, not characters, and only ASCII text can be typed. `vm_type` presses the keys of the US layout, unless `layout` is `jp` for the Japanese one. Set it to the layout that the guest uses at that moment: the boot menu and the desktop may differ. With other layouts, some characters come out wrong. For commands, `vm_exec` is more reliable (topic `linux`).

## Keys

- `vm_key` takes a key with optional modifiers, joined by `+`: `enter`, `alt+f4`, `win+r`, `ctrl+/`, `ctrl+alt+delete`.
- Modifiers: `ctrl`, `alt`, `shift`, `win`.
- Keys: letters, digits, `f1` to `f12`, `enter`, `tab`, `escape` (`esc`), `space`, `backspace`, `insert`, `delete` (`del`), `home`, `end`, `pageup`, `pagedown`, `left`, `right`, `up`, `down`, `win`, `menu`.
- Letters and digits mean the key at that place on a US keyboard. With a German layout in the guest, `ctrl+y` arrives as Ctrl+Z.
- Symbols: the ones that the keyboard layout of the guest gives without shift. Set `layout` to `us` or `jp`, whichever the guest uses:
  - without `layout`: `-` `;` `,` `.` `/`, which have the same place in both layouts
  - `us`: `-` `=` `[` `]` `\` `;` `'` `` ` `` `,` `.` `/`
  - `jp`: `-` `^` `@` `[` `]` `;` `:` `,` `.` `/` `\`, and `yen` for the key next to Backspace
- Write a symbol that needs shift as `shift` and its key: Ctrl+? of the US layout is `ctrl+shift+/`.
- With a wrong `layout`, another key is pressed without an error. `layout` has no effect on keys other than symbols.

## Mouse

`vm_mouse` moves the pointer to a pixel and then does `action`: `move`, `click`, `double_click`, `right_click`, `scroll` or `drag`. For `scroll`, set `scroll` to the number of wheel steps: positive is up, negative is down. `drag` presses the left button at `x` and `y`, moves to `to_x` and `to_y`, and releases it there.

## Sign-in screen

Press a key or click to leave the lock screen, then select the user and type into the password field. Use only a password that the user gave you for this. Typed text is not recorded in the audit log.

## UAC prompts

Accepting a UAC prompt gives administrator rights in the VM.

- Accept a prompt only if your own action caused it and it names the program that you started.
- Otherwise do not accept it. Ask the user.
- Read the prompt on the screen before you answer it. Do not press keys in advance.

## When someone uses the VM

An enhanced session (a window of Virtual Machine Connection with its own desktop) is separate from the console that tweezers sees. While one is connected, the console shows the lock screen. Signing in there ends the enhanced session of that person, so ask the user first.
