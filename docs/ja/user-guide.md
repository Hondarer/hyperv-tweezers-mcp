# tweezers 利用ガイド

> [!NOTE]
> この文書が正本です。英訳は [../en/user-guide.md](../en/user-guide.md) にあります。内容が一致しない場合は日本語版が優先されます。

`tweezers` を入手してエージェントに登録し、Hyper-V の仮想マシン (VM) を操作するまでの手順を説明します。  
許可の選び方とアカウントの扱いは [運用ガイド](operations.md)、オプションの一覧は [リファレンス](reference.md) を参照してください。

## 目次

- [仕組み](#仕組み)
- [必要なもの](#必要なもの)
- [実行ファイルの入手](#実行ファイルの入手)
- [ゲストのアカウントの登録](#ゲストのアカウントの登録)
- [VM を作る準備](#vm-を作る準備)
- [エージェントへの登録](#エージェントへの登録)
- [動作の確認](#動作の確認)
- [使い方](#使い方)
- [トラブルシューティング](#トラブルシューティング)
- [検証済みの範囲](#検証済みの範囲)
- [制限](#制限)

## 仕組み

`tweezers` は、Hyper-V のホストで動く MCP サーバーです。MCP (Model Context Protocol) は、エージェントに外部のツールを使わせるための規約です。

画面の取得とキー、マウスの入力は、Hyper-V の管理機能 (WMI) で行います。そのため、サインイン画面や UAC のプロンプト (管理者権限の使用を確認する画面) も操作でき、VM の中に何も入れる必要がありません。

```mermaid
flowchart LR
    Agent["コーディング エージェント"]
    subgraph Host["Hyper-V のホスト (Windows x64)"]
        T["tweezers.exe<br/>許可の確認、操作ログ"]
        W["tweezers-worker.exe"]
        P["Windows PowerShell 5.1"]
        H["Hyper-V"]
        T --> W
        T -->|"vm_exec、転送 (Windows)"| P
        W -->|"WMI"| H
        P -->|"PowerShell Direct"| H
    end
    VM["VM"]
    Agent <-->|"標準入出力 (MCP)"| T
    H --> VM
    T -->|"vm_exec、転送 (Linux、SSH)"| VM
```

Figure: tweezers の構成

`tweezers` は、エージェントが使っている間だけ動きます。常駐するサービスはなく、ネットワークの待ち受けもしません。

MCP サーバーを登録できないエージェントからは、シェルのコマンドで同じツールを使えます。手順は [MCP を登録できないエージェントからの利用](cli-without-mcp.md) を参照してください。

## 必要なもの

Table: 必要なもの

| 項目 | 条件 |
| --- | --- |
| ホスト | Hyper-V を有効にした Windows (x64) |
| ユーザー | Hyper-V Administrators か Administrators のメンバー |
| エージェント | 標準入出力の MCP サーバーを登録できるもの。`tweezers` と同じホストで動かす |
| ゲスト | 画面と入力の操作には条件なし。`vm_exec` とファイルの転送は、Windows か、SSH のサーバーが動く Linux |

Hyper-V Administrators のメンバーなら、昇格せずに使えます。入っているかどうかは、次のコマンドで確かめます。`S-1-5-32-578` は Hyper-V Administrators を表す番号です。

```powershell
whoami /groups | Select-String 'S-1-5-32-578'
```

CodeBlock: Hyper-V Administrators に入っているかの確認

何も表示されなければ、管理者として開いた PowerShell で次を実行し、サインインし直します。

```powershell
Add-LocalGroupMember -SID 'S-1-5-32-578' -Member "$env:USERDOMAIN\$env:USERNAME"
```

CodeBlock: Hyper-V Administrators への追加

> [!NOTE]
> 別の管理者アカウントで昇格した場合、`$env:USERNAME` はそのアカウントの名前になります。追加するユーザーの名前に書き換えてください。

## 実行ファイルの入手

2 つの実行ファイルをまとめた zip を [GitHub Releases](https://github.com/Hondarer/hyperv-tweezers-mcp/releases) に添付しています。実行には Go も .NET も要りません。

1. `hyperv-tweezers-mcp-<version>-windows-amd64.zip` と `SHA256SUMS` をダウンロードします。
2. zip のハッシュ値が `SHA256SUMS` と一致することを確かめます。
3. zip を展開し、`tweezers.exe` と `tweezers-worker.exe` を同じフォルダーに置きます。

```powershell
Get-FileHash .\hyperv-tweezers-mcp-*-windows-amd64.zip -Algorithm SHA256
Get-Content .\SHA256SUMS
```

CodeBlock: ハッシュ値の確認

GitHub CLI があれば、zip がこの repo のリリースのワークフローで作られたことも確かめられます。

```shell
gh attestation verify hyperv-tweezers-mcp-<version>-windows-amd64.zip --repo Hondarer/hyperv-tweezers-mcp
```

CodeBlock: 来歴の証明の確認

実行ファイルに署名はありません。ソースからビルドする手順は [開発ガイド](development.md#ビルド) を参照してください。

## ゲストのアカウントの登録

`vm_exec` かファイルの転送を使う場合だけ必要です。VM ごとに一度、ホストで次を実行します。ユーザー名とパスワードを尋ねられます。

```shell
tweezers credential set my-test-vm
```

CodeBlock: アカウントの登録

アカウントは Windows の資格情報マネージャーに保存し、どのツールからも返しません。テスト用の VM でだけ有効なアカウントを使ってください ([運用ガイド](operations.md#ゲストのアカウント))。

### Linux の VM の場合

Linux ゲストには SSH でサインインします。ゲストのポート 22 で SSH のサーバー (OpenSSH など) を動かし、VM が稼働している間に登録してください。登録のときに、サーバーの鍵も受け取って保存します。次からは、この鍵で、相手がその VM であることを確かめます。

```shell
tweezers credential set my-linux-vm
tweezers credential set --key C:\Users\USER\.ssh\id_ed25519 my-linux-vm
```

CodeBlock: Linux の VM のアカウントの登録 (パスワードと秘密鍵)

- ネットワークを通してつないだ場合は、鍵の要約を表示して、同じかどうかを尋ねます。VM の画面で `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` を実行し、表示された `SHA256:` の値と比べてください。
- 秘密鍵で登録した場合、パスワードは `sudo` だけに使います。`sudo` を使わないか、`sudo` がパスワードを尋ねない設定なら、空のまま Enter を押します。
- 接続先は自動で探します。見つからない場合は、`--address` で IP アドレスかホスト名を指定するか、[Hyper-V ソケットを設定](operations.md#hyper-v-ソケットの設定) します。

> [!IMPORTANT]
> このコマンドは自分で実行してください。エージェントとの会話にパスワードを書かないでください。

## VM を作る準備

エージェントに新しい VM を作らせる場合だけ必要です。元になるものは 2 種類あります。

Table: VM の元になるもの

| 元 | 特長 | 準備 |
| --- | --- | --- |
| テンプレート | OS が入ったディスク。数十秒で使える VM ができる | OS を入れて一般化したディスクと、アカウントの登録 |
| ISO | OS のインストール メディア。エージェントが画面を操作してインストールする | ISO を置いたフォルダー |

どちらの場合も、登録に `--allow-create` を加えます。

```shell
tweezers register --agent claude --allow-create --allow-template win11-clean=C:\templates\win11-clean.vhdx --allow-power --allow-exec
```

CodeBlock: テンプレートからの作成を許可する登録の例

ISO から作る場合は、`--allow-template` の代わりに `--allow-iso DIR` を付けます。画面を操作させるために、`--allow-input` と `--allow-power` も要ります。上限の決め方と注意は [運用ガイド](operations.md#vm-の作成を許可する場合)、オプションの詳細は [リファレンス](reference.md#作成の許可) を参照してください。

### テンプレートの用意

1. VM を作り、OS と必要なプログラムを入れます。ISO から `vm_create` で作った VM も使えます。
2. 後で説明する方法で一般化し、シャットダウンします。一般化は、コンピューターごとに異なるべき情報を消して、複製できる状態にする作業です。
3. チェックポイントがあれば削除し、`.vhdx` のファイルを専用のフォルダーに複製します。
4. 複製したファイルを読み取り専用にします。
5. テンプレートにサインインできるアカウントを登録します。

```powershell
Copy-Item 'C:\path\to\vm\disk.vhdx' C:\templates\win11-clean.vhdx
Set-ItemProperty C:\templates\win11-clean.vhdx IsReadOnly $true
C:\path\to\tweezers.exe credential set --template win11-clean
```

CodeBlock: テンプレートの複製とアカウントの登録

Windows では、管理者として開いた PowerShell で `sysprep` を実行します。応答ファイルには、作った VM でサインインできるローカル アカウントと、初期設定の画面を省く設定を書きます。書かないと、作った VM は初期設定の画面で止まり、`vm_exec` を使えません。

```powershell
& "$env:SystemRoot\System32\Sysprep\sysprep.exe" /generalize /oobe /shutdown /mode:vm /unattend:C:\Windows\Temp\unattend.xml
```

CodeBlock: Windows の一般化

- ドライブの暗号化 (BitLocker、デバイスの暗号化) は、先に解除します。仮想 TPM を付けた VM では、インストールの間に自動で始まることがあります。`Disable-BitLocker C:` で解除し、`Get-BitLockerVolume C:` の `VolumeStatus` が `FullyDecrypted` になるまで待ちます。
- 応答ファイルのパスワードは、`sysprep` に渡した元のファイルに残ります。テンプレートから作るすべての VM に複製されるため、VM を作った後の最初のスクリプトで消します。
- 作った VM の最初の起動では、Windows が再起動することがあります。初期設定の画面が続いていても、`vm_wait` の `exec` に届き、`vm_exec` を使えます。デスクトップが要る作業では、`vm_screenshot` で画面も確かめさせます。

Linux では、次の準備をします。

- [Hyper-V ソケットを設定](operations.md#hyper-v-ソケットの設定) します。テンプレートのアカウントは、ここだけで使うためです。
- `/etc/machine-id` を空にします。次の起動で、VM ごとの値が作られます。
- SSH のサーバーの鍵 (`/etc/ssh/ssh_host_*`) は、残すと、すべての VM で同じになります。VM ごとに変える場合は、鍵を消し、起動のたびに `ssh-keygen -A` を実行する設定を加えます。Debian は、消した鍵を自動では作り直しません。鍵がないと SSH のサーバーが起動せず、`vm_exec` を使えません。

## エージェントへの登録

次の例は、VM `my-test-vm` の画面の取得と、キー、マウスの入力を許可します。`C:\path\to` は、実行ファイルを置いたフォルダーに置き換えます。ほかの操作を許可するオプションは [許可の選び方](operations.md#許可の選び方) を参照してください。

### 登録内容の作成

`tweezers register` が、登録に使うコマンドか設定を表示します。空白を含む名前やパスにも、必要な引用符を付けます。設定は書き換えません。

```shell
C:\path\to\tweezers.exe register --agent claude --allow-vm my-test-vm --allow-input
```

CodeBlock: Claude Code 向けの登録コマンドの表示

`--agent` には、`claude`、`codex`、`copilot`、`vscode`、`agy`、`json` を指定できます ([register](reference.md#register))。次からは、表示される内容と登録先です。

### Claude Code

```shell
claude mcp add tweezers "--" C:\path\to\tweezers.exe --mcp --allow-vm my-test-vm --allow-input
```

CodeBlock: Claude Code への登録

> [!NOTE]
> `"--"` の引用符は必要です。npm で入れた `claude` を PowerShell から実行すると、引用符のない `--` は PowerShell が取り除きます。

読み取りだけのツールを承認なしで使わせる場合は、設定ファイルに次を書きます。

```json
{
  "permissions": {
    "allow": [
      "mcp__tweezers__tweezers_help",
      "mcp__tweezers__tweezers_doctor",
      "mcp__tweezers__vm_list",
      "mcp__tweezers__vm_info",
      "mcp__tweezers__vm_wait",
      "mcp__tweezers__vm_screenshot",
      "mcp__tweezers__vm_checkpoint_list",
      "mcp__tweezers__vm_operation_status"
    ]
  }
}
```

CodeBlock: `.claude/settings.json` の例

### VS Code

```json
{
  "servers": {
    "tweezers": {
      "type": "stdio",
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
    }
  }
}
```

CodeBlock: `.vscode/mcp.json` の例

### Codex CLI

```toml
[mcp_servers.tweezers]
command = "C:\\path\\to\\tweezers.exe"
args = ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
```

CodeBlock: `~/.codex/config.toml` の例

### GitHub Copilot CLI

```json
{
  "mcpServers": {
    "tweezers": {
      "type": "local",
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"],
      "tools": ["*"]
    }
  }
}
```

CodeBlock: `~/.copilot/mcp-config.json` の例

### Antigravity

```json
{
  "mcpServers": {
    "tweezers": {
      "command": "C:\\path\\to\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "my-test-vm", "--allow-input"]
    }
  }
}
```

CodeBlock: `~/.gemini/config/mcp_config.json` の例

### そのほかのエージェント

標準入出力の MCP サーバーを登録できるエージェントなら、同じように使えます。`tweezers register --agent json` が、起動するコマンドと引数を表示します。

登録に必要な確認をエージェントに任せる場合は、スキル [`tweezers-connect`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-connect/SKILL.md) を使えます。

## 動作の確認

最初に、実行ファイルが動くことを確かめます。

```shell
C:\path\to\tweezers.exe version
```

CodeBlock: 版の確認

登録したあと、エージェントに「tweezers の vm_list で、使える VM を教えて」と指示します。許可した VM の名前と状態、許可された操作が返れば、準備は完了です。

## 使い方

エージェントには、目的を普段の言葉で伝えます。

Table: 指示の例

| 指示の例 | 主に使われるツール |
| --- | --- |
| VM の画面を見て、何が表示されているか教えて | `vm_screenshot` |
| VM を起動して、サインイン画面が出るまで待って | `vm_power`、`vm_wait`、`vm_screenshot` |
| インストーラーを起動して、既定の設定で最後まで進めて | `vm_key`、`vm_type`、`vm_mouse` |
| VM の OS の版と、空き容量を調べて | `vm_exec` |
| このインストーラーを VM に送って実行し、ログを持ち帰って | `vm_copy_to`、`vm_exec`、`vm_copy_from` |
| メモリを 2 GB にして、起動するか確かめて | `vm_configure`、`vm_power`、`vm_wait` |
| テンプレートから新しい VM を作って試し、終わったら削除して | `vm_create`、`vm_power`、`vm_wait`、`vm_exec`、`vm_delete` |
| チェックポイントを作ってから試して、終わったら元に戻して | `vm_checkpoint_create`、`vm_power`、`vm_checkpoint_apply` |

- **コマンドで済むことは `vm_exec` に任せる**: 出力が文字で返るため、画面を読み取るより確実です。
- **元に戻せるようにしておく**: 影響の分からない操作の前に、チェックポイントを作るように指示します。
- **使い方を読ませる**: エージェントが適切に使えないときは、「tweezers_help を読んでから作業して」と指示します。

UAC のプロンプトは、エージェントが自分で起動したプログラムのものだけを承認するように案内しています。そのほかのプロンプトが出た場合は、エージェントが確認を求めます。

## トラブルシューティング

最初に、登録と同じオプションを付けて `tweezers doctor` を実行します。実行ファイル、権限、VM、フォルダー、アカウントを調べ、問題と直し方を表示します。何も変えません。

```shell
C:\path\to\tweezers.exe doctor --allow-vm my-test-vm --allow-input
```

CodeBlock: 設定と環境の診断

エージェントから使えている場合は、「tweezers_doctor で調べて」と指示することもできます。

Table: 症状と対処

| 症状 | 対処 |
| --- | --- |
| `the user must be in Hyper-V Administrators or Administrators` と表示される | ユーザーをグループに追加し、サインインし直す ([必要なもの](#必要なもの)) |
| `the worker was not found` と表示される | `tweezers-worker.exe` を `tweezers.exe` と同じフォルダーに置く |
| `the protocol versions differ` と表示される | 2 つの実行ファイルを、同じリリースのものにそろえる |
| VM が `does not exist or is not allowed` になる | `--allow-vm` の名前を確かめ、登録を直してサーバーを起動し直す |
| ツールが `is not permitted` を返す | 表示されたオプションを登録に加えて、サーバーを起動し直す |
| Linux ゲストで、入力した記号が変わる | ゲストのキーボード配列に合わせて `layout` を指定させる ([vm_type](tools.md#vm_type)) |
| Windows ゲストの PowerShell に、入力した文字が出ない | PSReadLine を外した PowerShell を開いて入力させる ([PowerShell のプロンプトへの入力](tools.md#powershell-のプロンプトへの入力)) |
| メモ帳などで、入力した文字の一部が欠ける | `slow` を指定させる ([文字が欠ける場合](tools.md#文字が欠ける場合)) |
| 拡張セッションで見ている画面と、ツールの画面が違う | ツールはコンソールを操作する。拡張セッションを閉じてから使う ([制限](tools.md#制限)) |
| `the guest does not offer the shutdown integration service` と表示される | ゲストの起動が終わるまで待つ |
| `no account is stored for this VM` と表示される | [アカウントを登録する](#ゲストのアカウントの登録) |
| `it is not known yet whether this guest runs Windows or Linux` と表示される | ゲストの起動が終わるまで待つ。続く場合は、VM の設定で、統合サービスの「キー値ペア交換」を有効にする |
| `no SSH server of this guest answered` と表示される | Linux ゲストで、SSH のサーバーとファイアウォールを確かめる。動いている場合は、`--address` で接続先を登録するか、[Hyper-V ソケットを設定する](operations.md#hyper-v-ソケットの設定) |
| `its key is not stored` と表示される | VM が稼働している間に、[アカウントを登録し直す](#linux-の-vm-の場合) |
| `the SSH server has another key than the stored one` と表示される | Linux を入れ直したなど、理由が分かる場合だけ登録し直す。分からない場合は、どの機器が応答したかを調べる |
| `the SSH server refused the stored account` と表示される | ユーザー名と、パスワードか鍵を確かめて登録し直す。繰り返すと、サーバーに締め出される場合がある |
| `the VM is paused` と表示される | `vm_power` の `resume` で再開させる。`--allow-power` が必要 |
| `file transfer is disabled when elevated` と表示される | Hyper-V Administrators に入り、昇格せずに使う ([必要なもの](#必要なもの)) |
| `the user must also allow the current switch` と表示される | 今の接続先の仮想スイッチも `--allow-switch` で許可する |
| `the file of this template is not read-only` と表示される | テンプレートのファイルを [読み取り専用にする](#テンプレートの用意) か、`disk_mode` に `full` を指定させる |
| `the file of this template cannot be opened` と表示される | ファイルの有無と、そのディスクを直接使っている VM が動いていないかを確かめる |
| `this host is not prepared for virtual TPMs` と表示される | Hyper-V マネージャーで、どれかの第 2 世代の VM の設定を開き、「トラステッド プラットフォーム モジュールを有効にする」を 1 回有効にする |
| `creating and deleting VMs is disabled when elevated` と表示される | Hyper-V Administrators に入り、昇格せずに使う ([必要なもの](#必要なもの)) |
| `this Linux guest does not offer SSH over a Hyper-V socket, or not yet` と表示される | ゲストの起動が終わるまで待つ。続く場合は、テンプレートに [Hyper-V ソケットを設定する](operations.md#hyper-v-ソケットの設定) か、VM ごとにアカウントを登録する |
| Windows の ISO から作った VM が、ISO から起動しない | 起動の直後に、キーを数回押させる。Windows の ISO は、数秒の間にキーを押したときだけ起動する |

## 検証済みの範囲

Table: 検証済みの範囲

| 対象 | 状態 | 方法と環境 |
| --- | --- | --- |
| Claude Code への登録 | 検証済 | Windows 11 の Claude Code 2.1.355。`register` の出力で登録し、`tweezers_help` と `vm_list` を呼び出して確認 |
| VS Code への登録 | 検証済 | VS Code 1.151.1 のチャット (Copilot)。同上 |
| Codex CLI への登録 | 検証済 | Codex CLI 0.179.0。同上 |
| GitHub Copilot CLI への登録 | 検証済 | GitHub Copilot CLI 1.0.123。同上 |
| Antigravity への登録 | 検証済 | Antigravity CLI (`agy`) 1.5.28。同上 |
| そのほかのエージェントへの登録 | 未検証 | なし |
| ツールによる VM の操作 | 検証済 | [ツール リファレンス](tools.md#検証済みの範囲) を参照 |

## 制限

- Windows x64 のホスト専用です。
- ほかのホストの VM は操作できません。
- 操作できる内容の制限は [ツール リファレンス](tools.md#制限) を参照してください。
