# MCP を登録できないエージェントからの利用

> [!NOTE]
> この文書が正本です。英訳は [../en/cli-without-mcp.md](../en/cli-without-mcp.md) にあります。内容が一致しない場合は日本語版が優先されます。

MCP サーバーを登録できないエージェントから、シェルのコマンドだけで `tweezers` のツールを使う方法を説明します。  
利用者が端末でセッションを開始すると、エージェントは `tweezers call` で、MCP で登録した場合と同じツールを使えます。

> [!IMPORTANT]
> 使う前に、組織の規則がこの使い方を許していることを確かめてください。MCP サーバーの登録を禁じる規則は、エージェントに VM を操作させないためのものかもしれません。

## 目次

- [使いどころ](#使いどころ)
- [仕組み](#仕組み)
- [手順](#手順)
- [引数の渡し方](#引数の渡し方)
- [結果](#結果)
- [秘密の扱い](#秘密の扱い)
- [昇格した端末](#昇格した端末)
- [トラブルシューティング](#トラブルシューティング)
- [検証済みの範囲](#検証済みの範囲)
- [制限](#制限)

## 使いどころ

- エージェントの設定や組織の規則で MCP サーバーを登録できないが、シェルのコマンドは実行できる場合
- MCP に対応していないエージェントやスクリプトから使う場合

MCP サーバーを登録できる場合は、[登録して使う](user-guide.md#エージェントへの登録) ほうが簡単です。画面の画像を直接受け取れて、端末を開いておく必要もありません。

## 仕組み

```mermaid
flowchart LR
    U["利用者の端末"] -->|"session start<br/>(許可を指定)"| S["セッション"]
    A["エージェントのシェル"] -->|"tools / call"| C["呼び出しごとのプロセス"]
    C -->|"Unix ドメイン ソケット"| S
    S --> H["Hyper-V"]
    H --> V["VM"]
```

Figure: シェルから使うときの構成

使える VM と操作は、利用者がセッションを開始するときに決めます。`tools` と `call` には、許可を変えるオプションがありません。許可の確認と [操作ログ](reference.md#操作ログ) は、MCP で使う場合と同じです。

> [!WARNING]
> 許可は誤操作を防ぐためのもので、エージェントを閉じ込める仕組みではありません。ホストでコマンドを実行できるエージェントは、`tweezers` を自分で起動することも、Hyper-V を直接操作することもできます。ホストでのコマンドの実行は、エージェント側の承認で制限してください。

## 手順

### セッションの開始

利用者が、自分の端末 (Windows Terminal など) で実行します。オプションは [起動オプション](reference.md#オプション) と同じです。

```shell
tweezers session start --allow-vm my-test-vm --allow-input
```

CodeBlock: セッションの開始

許可した VM と操作が表示され、セッションが動き続けます。標準入力が端末でない場合は開始できません。エージェントが誤って自分で開始することを防ぐためです。

VM ごとに許可を変える場合は、`--session` で名前を付けて複数のセッションを開始します。

### ツールの確認

エージェントは、次のコマンドで使い方を読みます。

```shell
tweezers tools
tweezers tools --schema vm_mouse
tweezers tools --instructions
tweezers call tweezers_help topic=shell
```

CodeBlock: ツールの一覧、入力の定義、案内の表示

### ツールの呼び出し

```shell
tweezers call vm_list
tweezers call vm_screenshot vm=my-test-vm
tweezers call vm_key vm=my-test-vm key=win+r
tweezers call vm_type vm=my-test-vm text=@command.txt
tweezers call vm_exec vm=my-test-vm script=@check.ps1 --field stdout
```

CodeBlock: ツールの呼び出しの例

エージェントに手順を任せる場合は、スキル [`tweezers-cli`](https://github.com/Hondarer/hyperv-tweezers-mcp/blob/main/.agents/skills/tweezers-cli/SKILL.md) を使えます。

### セッションの終了

セッションの端末で Ctrl+C を押すか、端末を閉じます。`tweezers session stop` でも終了できます。終了すると、[セッションのフォルダー](reference.md#セッションのファイル) に保存した画面の画像も削除します。

## 引数の渡し方

Table: 引数の形

| 形 | 内容 |
| --- | --- |
| `KEY=VALUE` | 文字列、整数、`true` か `false`。ツールの入力の定義に合わせて変換する |
| `KEY=@FILE` | UTF-8 のファイルの内容。`@` で始まる値そのものは `@@` と書く |
| `KEY=@-` | 標準入力の内容。1 回の呼び出しで 1 つだけ使える |
| `--json FILE` | すべての引数を書いた JSON オブジェクト。`-` は標準入力。同じキーは `KEY=VALUE` を優先する |

- `vm_type` の `text` と `vm_exec` の `script` は、`KEY=VALUE` では受け取りません。パスワードを含む場合があり、コマンド ラインはほかのプログラムから見えるためです。
- ファイルと標準入力の先頭の BOM は取り除きます。`text` では、末尾の改行も 1 つだけ取り除きます。
- 引数が誤っている場合は、ツールを呼び出さずに理由を表示します。理由には、渡された値を書きません。

> [!NOTE]
> Windows PowerShell 5.1 は、パイプで渡す文字のうち ASCII 以外を既定で `?` に変えます。日本語を含む `text` やスクリプトは、UTF-8 のファイルにして `text=@FILE` や `script=@FILE` で渡してください。

## 結果

Table: 結果の形

| ツールの結果 | 表示 |
| --- | --- |
| JSON | 1 行で表示する |
| 文字 | そのまま表示する |
| 画面の画像 | PNG ファイルに保存し、`image: パス` の行を表示する |

```text
my-test-vm: 1024x768 pixels
image: C:\Users\USER\AppData\Local\tweezers\sessions\default.images\0001.png
```

CodeBlock: vm_screenshot の結果の例

`--field KEY` を付けると、結果のうち、その値だけを表示します。文字列は引用符を付けずに表示し、値がなければ何も表示しません。文字や画像を返すツールでも使えます ([結果の形式](tools.md#結果の形式))。画像を返すツールでは、画像も保存し、`image: パス` の行は標準エラーに表示します。

画像は、本人だけが使えるセッションのフォルダーに連番で保存し、セッションの終了時に削除します。`--image FILE` を付けると、指定した場所に保存します。既存のファイルは置き換え、終了時にも削除しません。作業フォルダーの外のファイルを読めないエージェントは、`--image` で作業フォルダーの中に保存してください。

成功か失敗かは [終了コード](reference.md#終了コード) で分かります。ツールのエラーは標準エラーに表示します。`vm_exec` のスクリプトの成否は、結果の `failed` と `exit_code` で確かめます。

### 待機の結果

`vm_wait` は、時間内にその状態にならなければ、終了コード 3 で終わります。0 か 1 になるまで繰り返します。番号は返らないので、同じコマンドをもう一度実行します。

```shell
tweezers call vm_power vm=my-test-vm action=start
tweezers call vm_wait vm=my-test-vm until=exec --field reached
tweezers call vm_copy_to vm=my-test-vm host_path=C:\work\to-vm\setup.msi guest_path=C:\Temp\setup.msi
```

CodeBlock: 起動を待ってからファイルを送る例

Linux ゲストでは、ゲストのパスを `/` から書き、管理者として実行する場合に `sudo=true` を付けます。

```shell
tweezers call vm_copy_to vm=my-linux-vm host_path=C:\work\to-vm\app.tar.gz guest_path=/home/user/app.tar.gz
tweezers call vm_exec vm=my-linux-vm script=@install.sh sudo=true --field stdout
```

CodeBlock: Linux ゲストにファイルを送り、管理者としてスクリプトを実行する例

### VM を作って使う例

[作成を許可した](reference.md#作成の許可) セッションでは、VM を作り、使い終わったら削除できます。

```shell
tweezers call vm_create name=build-1 template=win11-clean
tweezers call vm_power vm=build-1 action=start
tweezers call vm_wait vm=build-1 until=exec --field reached
tweezers call vm_exec vm=build-1 script=@build.ps1 --field stdout
tweezers call vm_delete vm=build-1
```

CodeBlock: テンプレートから VM を作り、スクリプトを実行して削除する例

### 長い処理の結果

50[秒] を超える処理は、[番号を返して続きます](tools.md#長い処理)。この場合は、番号を含む JSON を表示し、終了コード 3 で終わります。結果は、番号を使って受け取ります。

```shell
tweezers call vm_exec vm=my-test-vm script=@long.ps1 timeout_seconds=600 --field operation
tweezers call vm_operation_status operation=7f3a91c2-12 wait=true --field stdout
```

CodeBlock: 長い処理の番号と結果を受け取る例

- 処理が続いている間は、`vm_operation_status` も終了コード 3 で終わります。0 か 1 になるまで繰り返します。
- `--field` で選んだ値がまだない場合は、標準出力に何も表示せず、結果の JSON を標準エラーに表示して、終了コード 3 で終わります。空の出力と区別するためです。
- 番号と結果は、セッションが終わると失われます。動いている `vm_exec` と転送は中止されます。

## 秘密の扱い

- パスワードを、エージェントとの会話やコマンドに書かないでください。エージェントのシェルは、ヒアドキュメントを含むコマンド全体を、自分のコマンド ラインや履歴に残すことがあります。
- エージェントにサインインさせる必要がある場合は、利用者が VM の画面で直接入力するか、利用者が作ったファイルを `text=@FILE` で渡させ、終わったら削除します。
- `--image` で保存した画像は残ります。画面に秘密が写る場合は使わないでください。

## 昇格した端末

Hyper-V Administrators に入っていない場合は、管理者として開いた端末でセッションを開始します。エージェントは昇格する必要がありません。昇格したセッションでは、ファイルの転送は使えません。

> [!WARNING]
> 昇格したセッションが動いている間は、同じユーザーとして動くすべてのプログラムが、許可した VM を昇格なしで操作できます。できれば [Hyper-V Administrators に入り](user-guide.md#必要なもの)、昇格せずに使ってください。

別の管理者アカウントで昇格した場合、セッションはそのアカウントのものになり、元のユーザーからは使えません。

## トラブルシューティング

Table: 症状と対処

| 症状 | 対処 |
| --- | --- |
| `no such session is running` と表示される | 利用者がセッションを開始する。`--session` か `TWEEZERS_SESSION` の名前も確かめる |
| `standard input is not a terminal here` と表示される | エージェントのシェルではなく、利用者の端末で実行する。Git Bash の端末で表示される場合は、Windows Terminal を使う |
| `is running already` と表示される | 動いているセッションを使うか、`tweezers session stop` で終了させる |
| `is not taken from the command line` と表示される | `text` と `script` を、`@FILE`、`@-`、`--json` のいずれかで渡す |
| `other users can use` と表示される | `TWEEZERS_SESSION_DIR` に、本人だけが使えるフォルダーを指定する |
| 終了コード 3 で終わる | 処理は続いている。[番号を使って結果を受け取る](#長い処理の結果)。`vm_wait` では [もう一度待つ](#待機の結果) |
| `vm_exec` の日本語の結果が文字化けする | PowerShell で `[Console]::OutputEncoding = [Text.Encoding]::UTF8` を実行してから呼び出す |

ツールのエラーの対処は [利用ガイド](user-guide.md#トラブルシューティング) を参照してください。

## 検証済みの範囲

Table: 検証済みの範囲

| 対象 | 状態 | 方法と環境 |
| --- | --- | --- |
| 引数の変換と検査、結果の表示、画像の保存と削除、終了コード | 検証済 | 自動テスト |
| 許可の確認と操作ログが、MCP で使う場合と同じであること | 検証済 | 自動テスト |
| セッションの開始と、Ctrl+C、端末を閉じる操作、`session stop` での終了 | 検証済 | Windows 11 で実行して確認 |
| VM の操作 (`vm_list`、`vm_screenshot`、`vm_type`、`vm_key`、`vm_mouse`、`vm_power`、`vm_checkpoint_list`、`vm_checkpoint_create`、`vm_checkpoint_apply`、`vm_checkpoint_delete`、`vm_exec`。`@FILE`、`@-`、`--json`、`--image` を含む) | 検証済 | 実機 (Windows 11 ホスト、昇格なし。Windows 11 ゲスト、第 2 世代)。入力はサインイン画面で確認 |
| 50 秒を超える `vm_exec` の番号、終了コード 3、`vm_operation_status` での結果、画像を返すツールの `--field` | 検証済 | 自動テストと実機 (Windows 11 ホスト、昇格なし。Windows ゲスト、第 2 世代) |
| `vm_wait` が時間内に届かない場合の終了コード 3 | 検証済 | 自動テスト |
| `tweezers call` からの `vm_info`、`vm_dvd`、`vm_configure`、`vm_network`、`vm_copy_to`、`vm_copy_from` | 未検証 | 実機では MCP から確認 ([ツール リファレンス](tools.md#検証済みの範囲)) |
| Linux ゲストでの `tweezers call` からの `vm_exec` | 未検証 | 同上 |
| `tweezers call` からの `vm_create` と `vm_delete` | 未検証 | 同上 |
| `vm_operation_cancel` | 検証済 | 自動テスト。実機では MCP から確認 ([ツール リファレンス](tools.md#検証済みの範囲)) |
| 昇格したセッションの、昇格していないシェルからの利用 | 検証済 | 同上。VM の一覧、画面の取得、画像の保存、許可していない操作の拒否、終了時の画像の削除を確認 |

## 制限

- セッションを背後で動かす機能はありません。使っている間は端末を開いておきます。
- 画像は、セッションが終わるまで増え続けます。長く使う場合は、ときどきセッションを開始し直してください。
- 強制終了で残った画像は、次にどれかのセッションを開始するときに削除します。
- 端末を装うプログラムからの開始は防げません。
- ツールの制限は [ツール リファレンス](tools.md#制限) を参照してください。
