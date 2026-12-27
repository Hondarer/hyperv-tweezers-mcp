# hyperv-tweezers-mcp

[English](#english) | [日本語](#日本語)

## English

Tiny, precise hands for your Hyper-V VMs. Even UAC prompts.

`tweezers` is an MCP server that lets coding agents such as Claude Code operate Hyper-V virtual machines from the host. It reads the screen and sends keyboard and mouse input through Hyper-V itself, so it also reaches the sign-in screen and UAC prompts, and nothing needs to be installed in the VM.

It runs on Windows x64 hosts only and operates only VMs on the same host. This project is at an early stage.

### Features

- **Reaches every screen**: it works on the sign-in screen, UAC prompts, the boot menu and text consoles, in Windows and Linux guests.
- **Nothing to install in the VM**: the screen and input need no agent, no service and no network connection to the guest.
- **Commands and files**: `vm_exec` runs a script, in PowerShell in a Windows guest and in bash or sh in a Linux guest, and returns the output as text. `vm_copy_to` and `vm_copy_from` copy files. In Windows this uses PowerShell Direct, which needs no network. In Linux it uses the SSH server of the guest, over a Hyper-V socket or the network.
- **Waits for you**: `vm_wait` waits until a VM has started, restarted or can run commands, and `vm_screenshot` until the screen changes.
- **A way back**: with checkpoints, an agent can try something and return the VM to its earlier state.
- **New VMs when you permit it**: an agent can create a VM from your template or an ISO file, work in it, and delete it with its disks.
- **Permits only what you choose**: only the VMs that you name can be used, and by default they can only be viewed.
- **Explains itself**: `tweezers_help` gives the agent procedures and limits by topic.
- **Works without MCP too**: an agent that can only run shell commands uses the same tools through a session that you start.

### Tools

Table: Tools

| Tool | What it does |
| --- | --- |
| `tweezers_help` | Return the usage guide |
| `tweezers_doctor` | Look for problems in the settings and the environment |
| `vm_list` | List the allowed VMs and their state |
| `vm_info` | Return the state and configuration of a VM |
| `vm_wait` | Wait until a VM has started, restarted or stopped |
| `vm_screenshot` | Return the screen as an image, or wait until it changes |
| `vm_type` | Type text |
| `vm_key` | Press a key or combination, such as `win+r` or `ctrl+alt+delete` |
| `vm_mouse` | Move, click, double-click, right-click, scroll or drag at a pixel |
| `vm_power` | Start, shut down, restart, turn off, save, pause or resume |
| `vm_checkpoint_list`, `vm_checkpoint_create`, `vm_checkpoint_apply`, `vm_checkpoint_delete` | Work with checkpoints |
| `vm_dvd` | Insert or eject an ISO file |
| `vm_configure` | Change the number of virtual processors and the memory |
| `vm_network` | Connect a network adapter to a virtual switch or disconnect it |
| `vm_create`, `vm_delete` | Create a VM from a template or an ISO file, or delete a VM that `tweezers` created |
| `vm_exec` | Run a script, PowerShell in a Windows guest and a shell script in a Linux guest, and return its output |
| `vm_copy_to`, `vm_copy_from` | Copy a file to or from a guest |
| `vm_operation_status`, `vm_operation_cancel` | Get the result of an operation that takes longer than 50 seconds, or stop such a script or copy |

Input tools wait until the screen stops changing and return it. For the inputs and outputs, what has been verified and the limitations, see the [Tools Reference](docs/en/tools.md).

### Bundled skills

Table: Bundled skills

| Skill | Content |
| --- | --- |
| [`tweezers-connect`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-connect/SKILL.md) | Lets an agent check the requirements, prepare the registration command with the permissions you choose, and check the connection |
| [`tweezers-cli`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-cli/SKILL.md) | Lets an agent that cannot use MCP operate VMs through shell commands |

### Quick start

1. Download the zip from the [releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases), extract it, and keep `tweezers.exe` and `tweezers-worker.exe` in the same folder. To build them yourself, see the [Development Guide](docs/en/development.md#building).
2. Check that you are a member of Hyper-V Administrators or Administrators ([Requirements](docs/en/user-guide.md#requirements)). With Hyper-V Administrators, elevation is not needed.
3. Register `tweezers` with the agent. The following is for Claude Code; for others, `tweezers register` prints the settings ([Registering with an agent](docs/en/user-guide.md#registering-with-an-agent)).

    ```shell
    claude mcp add tweezers "--" C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
    ```

4. Tell the agent: "Use vm_list of tweezers and tell me which VMs you can use."

`vm_exec` needs `--allow-exec` and an account that you store once per VM ([Storing a guest account](docs/en/user-guide.md#storing-a-guest-account)). Copying files uses the same account. For a Linux VM, [store it while the VM runs](docs/en/user-guide.md#for-a-linux-vm).

If something does not work, run `tweezers doctor` with the options of the registration. It tells the problems and their remedies.

If the agent cannot register MCP servers, see [Using tweezers from Agents That Cannot Register MCP Servers](docs/en/cli-without-mcp.md).

### Documentation

The documents are in [`docs/`](docs/README.md). The Japanese version in `docs/ja/` is authoritative, and `docs/en/` contains the English translation.

Table: Documentation

| Document | Contents |
| --- | --- |
| [User Guide](docs/en/user-guide.md) | How it works, requirements, getting the executables, registering with agents, usage, troubleshooting |
| [Using tweezers from Agents That Cannot Register MCP Servers](docs/en/cli-without-mcp.md) | Sessions, calling the tools from a shell, arguments, images, handling secrets, elevated terminals |
| [Operations Guide](docs/en/operations.md) | Security model, choosing permissions, guest accounts, approval in the agent, audit log management, updating |
| [Reference](docs/en/reference.md) | Startup options, subcommands, diagnosis, exit codes, behavior as an MCP server, audit log format |
| [Tools Reference](docs/en/tools.md) | Common specification of all tools, tool list, tool inputs and outputs |
| [Development Guide](docs/en/development.md) | Building, source layout, design rules, adding tools, testing, releases |

### Safety

An agent that can accept UAC prompts has administrator rights in the VM. Use VMs that may break or that you can restore.

- Only VMs named with `--allow-vm` (name or ID, repeatable) can be used. A value in the form of an ID is never taken as a name. Without the option, no VM can be used.
- By default the VMs can only be viewed. `--allow-input`, `--allow-power`, `--allow-checkpoint` and `--allow-exec` each permit one group of tools. `--allow-power=start,shutdown` and `--allow-checkpoint=list,create` permit only some of the actions.
- Copying files, ISO files and changes of the configuration are permitted by folder (`--allow-copy-to`, `--allow-copy-from`, `--allow-iso`), by virtual switch (`--allow-switch`) and up to a limit (`--max-cpu`, `--max-memory`). `--allow-copy-to` is close to `--allow-exec`: a file placed in a startup folder can run as a program.
- Only checkpoints that `tweezers` created can be deleted. Applying any checkpoint loses the current state of the VM.
- `--allow-create` permits creating VMs, within limits for their number and size, and using and deleting the VMs that `tweezers` created, also those of another server or session. Other VMs cannot be deleted.
- `--audit-log FILE` records each tool call as JSON Lines. Typed text, scripts and the contents of copied files are not recorded, only their length.
- If the stored account of a Linux guest may use `sudo`, an agent with `--allow-exec` can run scripts as root too.
- Programs that run as you on the host can read the stored accounts. Use accounts that are valid only in the test VM.
- While a session for shell commands runs, every program that runs as you can operate the VMs within its permissions, even without elevation if the session is elevated.

For details, see the [Operations Guide](docs/en/operations.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

### Changelog

The notes for each version are on [GitHub Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases), with incompatible changes at the top.

### License

This repository is licensed under the MIT License. See [LICENSE](LICENSE) for the full text.

## 日本語

Hyper-V の VM を、ホストから小さく正確につまんで操作するための MCP サーバーです。UAC のプロンプトにも届きます。

`tweezers` を使うと、Claude Code などのコーディング エージェントがホストから Hyper-V の仮想マシンを操作できます。画面の取得とキー、マウスの入力を Hyper-V の機能で行うため、サインイン画面や UAC のプロンプトも操作でき、VM の中に何も入れる必要がありません。

Windows x64 のホスト専用で、同じホストの VM だけを扱います。このプロジェクトは初期段階です。

### 特長

- **どの画面にも届く**: Windows と Linux のゲストで、サインイン画面、UAC のプロンプト、起動メニュー、文字コンソールも操作できます。
- **VM に何も入れない**: 画面と入力の操作には、エージェントやサービスの導入も、ゲストへのネットワーク接続も要りません。
- **コマンド実行とファイル転送**: `vm_exec` が Windows ゲストで PowerShell、Linux ゲストで bash か sh のスクリプトを実行し、出力を文字で返します。`vm_copy_to` と `vm_copy_from` がファイルをコピーします。Windows では PowerShell Direct を使うため、ネットワークは要りません。Linux では、ゲストの SSH のサーバーに、Hyper-V ソケットかネットワークでつなぎます。
- **待つことを任せられる**: `vm_wait` が、VM の起動や再起動の完了と、コマンドを実行できる状態を待ちます。`vm_screenshot` は、画面の変化を待てます。
- **元に戻せる**: チェックポイントを使い、試したあとで VM を前の状態に戻せます。
- **許可すれば VM も作れる**: 用意したテンプレートか ISO から VM を作り、その中で作業し、終わったらディスクごと削除できます。
- **選んだことだけを許可**: 指定した VM だけを使え、既定では画面を見ることしかできません。
- **使い方を自分で案内**: `tweezers_help` が、手順と制限を話題ごとにエージェントへ伝えます。
- **MCP なしでも使える**: シェルのコマンドしか使えないエージェントも、利用者が開始したセッションを通じて同じツールを使えます。

### ツール

Table: ツール

| ツール | 内容 |
| --- | --- |
| `tweezers_help` | 使い方の案内を返す |
| `tweezers_doctor` | 設定と環境の問題を調べる |
| `vm_list` | 許可された VM と状態の一覧を返す |
| `vm_info` | VM の状態と構成を返す |
| `vm_wait` | VM の起動、再起動、停止の完了を待つ |
| `vm_screenshot` | 画面を画像で返す。画面の変化を待つ |
| `vm_type` | 文字列を入力する |
| `vm_key` | `win+r` や `ctrl+alt+delete` などのキーを押す |
| `vm_mouse` | 指定したピクセルで移動、クリック、ダブルクリック、右クリック、スクロール、ドラッグをする |
| `vm_power` | 起動、シャットダウン、再起動、電源断、保存、一時停止、再開をする |
| `vm_checkpoint_list`、`vm_checkpoint_create`、`vm_checkpoint_apply`、`vm_checkpoint_delete` | チェックポイントを扱う |
| `vm_dvd` | ISO ファイルを接続し、取り外す |
| `vm_configure` | 仮想プロセッサの数とメモリを変える |
| `vm_network` | ネットワーク アダプターを仮想スイッチに接続し、切り離す |
| `vm_create`、`vm_delete` | テンプレートか ISO から VM を作る。`tweezers` が作った VM を削除する |
| `vm_exec` | Windows ゲストでは PowerShell、Linux ゲストではシェルのスクリプトを実行し、出力を返す |
| `vm_copy_to`、`vm_copy_from` | ゲストとの間でファイルをコピーする |
| `vm_operation_status`、`vm_operation_cancel` | 50 秒を超える処理の結果を受け取る。そのスクリプトか転送を中止する |

入力のツールは、画面の変化が止まるまで待ってから、その画面を返します。入出力、検証済みの範囲、制限は [ツール リファレンス](docs/ja/tools.md) を参照してください。

### 同梱スキル

Table: 同梱スキル

| スキル | 内容 |
| --- | --- |
| [`tweezers-connect`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-connect/SKILL.md) | 必要なものの確認、選んだ許可での登録コマンドの用意、接続の確認をエージェントに任せる |
| [`tweezers-cli`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-cli/SKILL.md) | MCP を使えないエージェントに、シェルのコマンドで VM を操作させる |

### クイック スタート

1. [Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases) から zip をダウンロードして展開し、`tweezers.exe` と `tweezers-worker.exe` を同じフォルダーに置きます。自分でビルドする場合は [開発ガイド](docs/ja/development.md#ビルド) を参照してください。
2. 自分のユーザーが Hyper-V Administrators か Administrators に入っていることを確かめます ([必要なもの](docs/ja/user-guide.md#必要なもの))。Hyper-V Administrators に入っていれば、昇格は不要です。
3. エージェントに登録します。次は Claude Code の例です。ほかのエージェント向けの設定は、`tweezers register` で表示できます ([エージェントへの登録](docs/ja/user-guide.md#エージェントへの登録))。

    ```shell
    claude mcp add tweezers "--" C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
    ```

4. エージェントに「tweezers の vm_list で、使える VM を教えて」と指示します。

`vm_exec` を使うには、`--allow-exec` と、VM ごとに一度登録するアカウントが必要です ([ゲストのアカウントの登録](docs/ja/user-guide.md#ゲストのアカウントの登録))。ファイルの転送にも、同じアカウントを使います。Linux の VM では、[稼働中に登録してください](docs/ja/user-guide.md#linux-の-vm-の場合)。

うまく動かない場合は、登録と同じオプションを付けて `tweezers doctor` を実行します。問題と直し方を表示します。

エージェントが MCP サーバーを登録できない場合は、[MCP を登録できないエージェントからの利用](docs/ja/cli-without-mcp.md) を参照してください。

### ドキュメント

文書は [`docs/`](docs/README.md) にあります。`docs/ja/` の日本語版が正本で、`docs/en/` に英訳を置いています。

Table: ドキュメント

| 文書 | 内容 |
| --- | --- |
| [利用ガイド](docs/ja/user-guide.md) | 仕組み、必要なもの、実行ファイルの入手、エージェントへの登録、使い方、トラブルシューティング |
| [MCP を登録できないエージェントからの利用](docs/ja/cli-without-mcp.md) | セッション、シェルからのツールの呼び出し、引数、画像、秘密の扱い、昇格した端末 |
| [運用ガイド](docs/ja/operations.md) | 安全性の考え方、許可の選び方、ゲストのアカウント、エージェント側の承認、操作ログの管理、更新 |
| [リファレンス](docs/ja/reference.md) | 起動オプション、サブコマンド、診断、終了コード、MCP サーバーとしての振る舞い、操作ログの形式 |
| [ツール リファレンス](docs/ja/tools.md) | 全ツール共通の仕様、ツール一覧、各ツールの入出力 |
| [開発ガイド](docs/ja/development.md) | ビルド、ソースの構成、設計上の約束、ツールの追加、テスト、リリース |

### 安全性

UAC のプロンプトを承認できるエージェントは、VM の管理者権限を持つのと同じです。壊れてもよい VM か、元に戻せる VM で使ってください。

- `--allow-vm` (名前か ID、複数指定可) で指定した VM だけを使えます。ID の形の値は、名前としては扱いません。指定しなければ、どの VM も使えません。
- 既定では、画面を見ることしかできません。`--allow-input`、`--allow-power`、`--allow-checkpoint`、`--allow-exec` が、それぞれ 1 群のツールを許可します。`--allow-power=start,shutdown` や `--allow-checkpoint=list,create` のように、一部の操作だけを許可することもできます。
- ファイルの転送、ISO、構成の変更は、フォルダー (`--allow-copy-to`、`--allow-copy-from`、`--allow-iso`)、仮想スイッチ (`--allow-switch`)、上限 (`--max-cpu`、`--max-memory`) で許可します。`--allow-copy-to` は `--allow-exec` に近い許可です。スタートアップのフォルダーに置いたファイルは、プログラムとして実行される場合があります。
- 削除できるのは、`tweezers` が作ったチェックポイントだけです。どのチェックポイントでも、適用すると VM の現在の状態は失われます。
- `--allow-create` は、台数と大きさの上限の中での VM の作成と、`tweezers` が作った VM の使用と削除を許可します。別のサーバーやセッションが作った VM も含みます。ほかの VM は削除できません。
- `--audit-log FILE` を付けると、ツールの呼び出しを JSON Lines で記録します。入力した文字列、スクリプト、転送したファイルの内容は記録せず、長さだけを残します。
- Linux ゲストで `sudo` を使えるアカウントを登録すると、`--allow-exec` を許可したエージェントは、管理者としても実行できます。
- ホスト上で同じユーザーとして動くプログラムは、保存したアカウントを読めます。テスト用の VM でだけ有効なアカウントを使ってください。
- シェルから使うためのセッションが動いている間は、同じユーザーとして動くすべてのプログラムが、許可した範囲で VM を操作できます。昇格したセッションでは、昇格していないプログラムも同じです。

詳しくは [運用ガイド](docs/ja/operations.md) を参照してください。脆弱性の報告方法は [SECURITY.md](SECURITY.md) にあります。

### 変更履歴

版ごとの変更は [GitHub Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases) に記載しています。互換性のない変更は、リリース ノートの先頭に書きます。

### ライセンス

このリポジトリは MIT License で公開しています。全文は [LICENSE](LICENSE) を参照してください。
