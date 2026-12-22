# hyperv-tweezers-mcp

[English](#english) | [日本語](#日本語)

## English

Tiny, precise hands for your Hyper-V VMs. Even UAC prompts.

`tweezers` is an MCP server that lets coding agents such as Claude Code operate Hyper-V virtual machines from the host. It reads the screen and sends keyboard and mouse input through Hyper-V itself, so it also reaches the sign-in screen and UAC prompts, and nothing needs to be installed in the VM.

This project is at an early stage.

### Tools

| Tool | What it does |
| --- | --- |
| `vm_list` | List the allowed VMs and their state |
| `vm_screenshot` | Return the screen as an image |
| `vm_type` | Type printable ASCII text |
| `vm_key` | Press a key or combination, such as `win+r` or `ctrl+alt+delete` |
| `vm_mouse` | Move, click, double-click, right-click or scroll at a pixel |

Table: Tools

Input tools wait until the screen stops changing and return it.

### Build and register

Building needs Go 1.26 or later, the .NET 10 SDK, and GNU Make. `make build` writes `tweezers.exe` and `tweezers-worker.exe` to `dist/`. Keep the two files in the same directory. Running them needs neither Go nor .NET.

```shell
claude mcp add tweezers -- C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

The user must be in Hyper-V Administrators or Administrators. With Hyper-V Administrators, elevation is not needed.

### Safety

An agent that can accept UAC prompts has administrator rights in the VM.

- Only VMs named with `--allow-vm` (name or ID, repeatable) can be used. Without it, no VM can be used.
- Without `--allow-input`, the VMs can only be viewed.
- `--audit-log FILE` records each tool call as JSON Lines. Typed text is not recorded, only its length.

### Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Screen, keys, text, click, right-click and scroll | Verified | Real machine (Windows 11 host, not elevated; Windows 11 guest, generation 2, 1024x768) |
| Reading and accepting a UAC prompt | Verified | Same as above |
| Sign-in screen | Verified | Same as above, with the same WMI methods called from PowerShell |
| Double-click, `ctrl+alt+delete` | Unverified | None |
| Resolutions above 1024x768 | Unverified | None |
| While an enhanced session is connected | Unverified | None |
| Guests with a keyboard layout other than the one tested, Linux guests, Windows Server hosts | Unverified | None |

Table: Verified scope

### Limitations

- Windows x64 hosts only, and only VMs on the same host.
- Text that is not ASCII cannot be typed.
- Starting and stopping VMs, checkpoints, and running commands inside the guest are not provided.

## 日本語

Hyper-V の VM を、ホストから小さく正確につまんで操作するための MCP サーバーです。UAC のプロンプトにも届きます。

`tweezers` を使うと、Claude Code などのコーディングエージェントがホストから Hyper-V の仮想マシンを操作できます。画面の取得とキー、マウスの入力を Hyper-V の機能で行うため、サインイン画面や UAC のプロンプトも操作でき、VM の中に何も入れる必要がありません。

このプロジェクトは初期段階です。

### ツール

| ツール | 内容 |
| --- | --- |
| `vm_list` | 許可された VM と状態の一覧を返す |
| `vm_screenshot` | 画面を画像で返す |
| `vm_type` | 印字可能な ASCII 文字列を入力する |
| `vm_key` | `win+r` や `ctrl+alt+delete` などのキーを押す |
| `vm_mouse` | 指定したピクセルで移動、クリック、ダブルクリック、右クリック、スクロールをする |

Table: ツール

入力のツールは、画面の変化が止まるまで待ってから、その画面を返します。

### ビルドと登録

ビルドには Go 1.26 以降、.NET 10 SDK、GNU Make が必要です。`make build` を実行すると、`dist/` に `tweezers.exe` と `tweezers-worker.exe` ができます。2 つのファイルは同じディレクトリに置きます。実行には Go も .NET も要りません。

```shell
claude mcp add tweezers -- C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

実行するユーザーは、Hyper-V Administrators か Administrators に入っている必要があります。Hyper-V Administrators に入っていれば、昇格は不要です。

### 安全性

UAC のプロンプトを承認できるエージェントは、VM の管理者権限を持つのと同じです。

- `--allow-vm` (名前か ID、複数指定可) で指定した VM だけを使えます。指定しなければ、どの VM も使えません。
- `--allow-input` を付けなければ、画面を見ることしかできません。
- `--audit-log FILE` を付けると、ツールの呼び出しを JSON Lines で記録します。入力した文字列は記録せず、文字数だけを残します。

### 検証済みの範囲

| 対象 | 状態 | 方法と環境 |
| --- | --- | --- |
| 画面、キー、文字列、クリック、右クリック、スクロール | 検証済 | 実機 (Windows 11 ホスト、昇格なし。Windows 11 ゲスト、第 2 世代、1024x768) |
| UAC のプロンプトの取得と承認 | 検証済 | 同上 |
| サインイン画面 | 検証済 | 同上。同じ WMI のメソッドを PowerShell から呼び出して確認 |
| ダブルクリック、`ctrl+alt+delete` | 未検証 | なし |
| 1024x768 を超える解像度 | 未検証 | なし |
| 拡張セッションの接続中 | 未検証 | なし |
| 確認した環境と異なるキーボード配列のゲスト、Linux ゲスト、Windows Server ホスト | 未検証 | なし |

Table: 検証済みの範囲

### 制限

- Windows x64 のホスト専用で、同じホストの VM だけを扱います。
- ASCII 以外の文字は入力できません。
- VM の起動と停止、チェックポイント、ゲスト内のコマンド実行は提供していません。

## License

[MIT](LICENSE)

