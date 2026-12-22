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
| `vm_power` | Start, shut down, restart or turn off |
| `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` | Work with checkpoints |
| `vm_exec` | Run a PowerShell script in a Windows guest and return its output, without a network (PowerShell Direct) |

Table: Tools

Input tools wait until the screen stops changing and return it.

### Install

Archives with both executables are attached to the [releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases), with `SHA256SUMS` and a build provenance attestation. The executables are not signed.

To build them yourself, you need Go 1.26 or later, the .NET 10 SDK, and GNU Make. `make build` writes `tweezers.exe` and `tweezers-worker.exe` to `dist/`. Keep the two files in the same directory. Running them needs neither Go nor .NET.

```shell
claude mcp add tweezers -- C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

The user must be in Hyper-V Administrators or Administrators. With Hyper-V Administrators, elevation is not needed.

`vm_exec` signs in to the guest with an account that you store once per VM. It is kept in Windows Credential Manager, and no tool returns it.

```shell
tweezers credential set my-test-vm
```

### Safety

An agent that can accept UAC prompts has administrator rights in the VM.

- Only VMs named with `--allow-vm` (name or ID, repeatable) can be used. Without it, no VM can be used.
- By default the VMs can only be viewed. `--allow-input`, `--allow-power`, `--allow-checkpoint` and `--allow-exec` each permit one group of tools.
- Only checkpoints that tweezers created can be deleted. Applying any checkpoint loses the current state of the VM.
- `--audit-log FILE` records each tool call as JSON Lines. Typed text and scripts are not recorded, only their length.
- Programs that run as you on the host can read the stored accounts. Use accounts that are valid only in the test VM.

### Verified scope

| Target | Status | Method and environment |
| --- | --- | --- |
| Screen, keys, text, click, right-click and scroll | Verified | Real machine (Windows 11 host, not elevated; Windows 11 guest, generation 2, 1024x768) |
| Reading and accepting a UAC prompt | Verified | Same as above |
| Sign-in screen | Verified | Same as above, with the same WMI methods called from PowerShell |
| Double-click, `ctrl+alt+delete` | Verified | Same as above |
| Resolutions of 1366x768 and 1920x1080 | Verified | Same as above |
| `vm_exec` with a local administrator, including Japanese output, exit codes, errors and the time limit | Verified | Same as above |
| Power, and creating, applying and deleting standard checkpoints | Verified | Same as above |
| Creating and applying production checkpoints of a running VM | Verified | Same as above |
| English and German keyboard layouts in the guest | Verified | Same as above. All printable ASCII characters with `vm_type` |
| While an enhanced session is connected | Verified | Same as above. See the limitations |
| Linux guest: screen, keys, text, mouse, power and standard checkpoints | Verified | Same host. Debian 13 live with Xfce, generation 2, also in GRUB and on a text console. Text with the US and Japanese layouts |
| Other Linux distributions and Wayland, Windows Server hosts | Unverified | None |

Table: Verified scope

### Limitations

- Windows x64 hosts only, and only VMs on the same host.
- Text that is not ASCII cannot be typed.
- Linux guests cannot receive characters from Hyper-V, so `vm_type` presses keys there. It assumes the US layout; for the Japanese one, set `layout` to `jp`. With other layouts, some characters come out wrong.
- `vm_key` presses the key at the place that a letter or digit has on a US keyboard. With a German layout in the guest, `ctrl+y` arrives as Ctrl+Z.
- While someone uses an enhanced session, the tools see and operate the console, which shows the lock screen, not the desktop of that session. Signing in there ends the enhanced session.
- `vm_exec` works only with Windows guests. Programs that write UTF-8 to a console with another code page can return garbled text.
- Copying files to and from the guest is not provided.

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
| `vm_power` | 起動、シャットダウン、再起動、電源断をする |
| `vm_checkpoint_list`、`vm_checkpoint_create`、`vm_checkpoint_apply`、`vm_checkpoint_delete` | チェックポイントを扱う |
| `vm_exec` | Windows ゲストの中で PowerShell のスクリプトを実行し、出力を返す。ネットワークは使わない (PowerShell Direct) |

Table: ツール

入力のツールは、画面の変化が止まるまで待ってから、その画面を返します。

### 導入

2 つの実行ファイルをまとめた zip を [Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases) に添付しています。`SHA256SUMS` と、ビルド元を証明する記録 (attestation) も付きます。実行ファイルに署名はありません。

自分でビルドするには、Go 1.26 以降、.NET 10 SDK、GNU Make が必要です。`make build` を実行すると、`dist/` に `tweezers.exe` と `tweezers-worker.exe` ができます。2 つのファイルは同じディレクトリに置きます。実行には Go も .NET も要りません。

```shell
claude mcp add tweezers -- C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

実行するユーザーは、Hyper-V Administrators か Administrators に入っている必要があります。Hyper-V Administrators に入っていれば、昇格は不要です。

`vm_exec` は、VM ごとに一度だけ登録したアカウントでゲストにサインインします。アカウントは Windows の資格情報マネージャーに保存し、どのツールからも返しません。

```shell
tweezers credential set my-test-vm
```

### 安全性

UAC のプロンプトを承認できるエージェントは、VM の管理者権限を持つのと同じです。

- `--allow-vm` (名前か ID、複数指定可) で指定した VM だけを使えます。指定しなければ、どの VM も使えません。
- 既定では、画面を見ることしかできません。`--allow-input`、`--allow-power`、`--allow-checkpoint`、`--allow-exec` が、それぞれ 1 群のツールを許可します。
- 削除できるのは、tweezers が作ったチェックポイントだけです。どのチェックポイントでも、適用すると VM の現在の状態は失われます。
- `--audit-log FILE` を付けると、ツールの呼び出しを JSON Lines で記録します。入力した文字列とスクリプトは記録せず、長さだけを残します。
- ホスト上で同じユーザーとして動くプログラムは、保存したアカウントを読めます。テスト用の VM でだけ有効なアカウントを使ってください。

### 検証済みの範囲

| 対象 | 状態 | 方法と環境 |
| --- | --- | --- |
| 画面、キー、文字列、クリック、右クリック、スクロール | 検証済 | 実機 (Windows 11 ホスト、昇格なし。Windows 11 ゲスト、第 2 世代、1024x768) |
| UAC のプロンプトの取得と承認 | 検証済 | 同上 |
| サインイン画面 | 検証済 | 同上。同じ WMI のメソッドを PowerShell から呼び出して確認 |
| ダブルクリック、`ctrl+alt+delete` | 検証済 | 同上 |
| 1366x768 と 1920x1080 の解像度 | 検証済 | 同上 |
| ローカルの管理者での `vm_exec` (日本語の出力、終了コード、エラー、時間切れを含む) | 検証済 | 同上 |
| 電源の操作と、標準チェックポイントの作成、適用、削除 | 検証済 | 同上 |
| 稼働中の VM での運用チェックポイントの作成と適用 | 検証済 | 同上 |
| ゲストの英語配列とドイツ語配列 | 検証済 | 同上。`vm_type` で印字可能な ASCII 文字をすべて確認 |
| 拡張セッションの接続中 | 検証済 | 同上。制限を参照 |
| Linux ゲストの画面、キー、文字列、マウス、電源、標準チェックポイント | 検証済 | 同じホスト。Debian 13 ライブ版 (Xfce)、第 2 世代。GRUB と文字コンソールも確認。文字列は英語配列と日本語配列で確認 |
| ほかの Linux ディストリビューションと Wayland、Windows Server ホスト | 未検証 | なし |

Table: 検証済みの範囲

### 制限

- Windows x64 のホスト専用で、同じホストの VM だけを扱います。
- ASCII 以外の文字は入力できません。
- Linux ゲストは Hyper-V から文字を受け取れないため、`vm_type` はキー操作で入力します。英語配列を前提にするので、日本語配列なら `layout` に `jp` を指定します。ほかの配列では、一部の文字が正しく入りません。
- `vm_key` は、英語配列でその英字や数字がある位置のキーを押します。ゲストがドイツ語配列の場合、`ctrl+y` は Ctrl+Z として届きます。
- だれかが拡張セッションを使っている間、ツールが表示、操作するのはコンソールです。コンソールにはロック画面が出ていて、拡張セッションのデスクトップは見えません。コンソール側でサインインすると、拡張セッションは切断されます。
- `vm_exec` が使えるのは Windows ゲストだけです。コンソールの文字コードと異なる UTF-8 を出力するプログラムでは、文字化けすることがあります。
- ゲストとのファイルのコピーは提供していません。

## License

[MIT](LICENSE)

