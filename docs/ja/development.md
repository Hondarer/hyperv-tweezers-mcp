# tweezers 開発ガイド

> [!NOTE]
> この文書が正本です。英訳は [../en/development.md](../en/development.md) にあります。内容が一致しない場合は日本語版が優先されます。

`tweezers` のビルド、ソースの構成、設計上の約束、テスト、リリースの手順を説明します。

## 目次

- [開発環境](#開発環境)
- [ビルド](#ビルド)
- [ソースの構成](#ソースの構成)
- [設計上の約束](#設計上の約束)
- [ツールの追加](#ツールの追加)
- [help の変更](#help-の変更)
- [テスト](#テスト)
- [CI](#ci)
- [リリース](#リリース)
- [依存](#依存)
- [検証済みの範囲](#検証済みの範囲)
- [制限](#制限)

## 開発環境

Table: 開発に必要なもの

| ツール | 用途 |
| --- | --- |
| Go 1.26 以降 | `tweezers.exe` のビルドとテスト |
| .NET 10 SDK | `tweezers-worker.exe` のビルド |
| GNU Make | ビルドの手順の実行 |
| PowerShell 7 | リリース用の zip の作成 |

`Makefile` は、`sh` を使えるシェル (Git Bash など) から実行します。ビルドとテストに Hyper-V は要りません。

## ビルド

Table: make のターゲット

| ターゲット | 内容 |
| --- | --- |
| `make` | 静的検査、テスト、ビルド、`tweezers-worker.exe` の自己診断をまとめて行う |
| `make build` | `tweezers.exe` と `tweezers-worker.exe` を作り、`dist/` に置く |
| `make tweezers`、`make worker` | 片方だけを作り、`dist/` に置く |
| `make test` | Go のテストを実行する |
| `make vet` | Go の静的検査を実行する |
| `make worker-test` | `tweezers-worker.exe` を `dist/staging/` に作り、自己診断を実行する。`dist/` には置かない |
| `make release VERSION=v20261223.0.0` | `dist/release/` にリリース用の zip と `SHA256SUMS` を作る |
| `make clean` | ビルドの生成物を削除する。`dist/` の実行ファイルが使用中なら、何も削除せずに失敗する |

実行ファイルは `dist/staging/` に作り、両方が使われていないことを確かめてから `dist/` に置きます。`dist/` の実行ファイルをエージェントやセッションが使っている間は、どちらも置き換えずに失敗します。片方だけが新しくなると、違う版の組み合わせで動いてしまうためです。使っているエージェントとセッションを終了してから、もう一度実行してください。使っているプロセスの PID と開始時刻は、エラーに表示します。

`VERSION` は、両方の実行ファイルに埋め込む版です。`tweezers version` が表示し、[tweezers doctor](reference.md#doctor) が両方を比べます。省略すると `git describe` の結果になります。

## ソースの構成

```text
cmd/tweezers/          コマンド ライン、サーバーの起動、register、session、credential、doctor
internal/audit/        操作ログ
internal/cli/          シェルからの利用 (tools と call)
internal/cred/         Windows 資格情報マネージャー
internal/doclinks/     文書の検査 (テストだけ)
internal/doctor/       診断 (コマンドとツールで共用する)
internal/guest/        ゲストでの実行と転送 (PowerShell Direct と SSH)
internal/job/          子プロセスをまとめて終了させるジョブ オブジェクト
internal/keys/         キーの名前の解釈
internal/policy/       許可の判定
internal/session/      セッションの待ち受けとファイル
internal/tools/        MCP のツールと help
internal/tools/help/   help の本文 (英語。1 話題 1 ファイル)
internal/version/      版
internal/vmfolder/     作った VM のフォルダーの作成、確認、削除
internal/vmlock/       VM ごとの順番待ち (同じユーザーのプロセスで共有する)
internal/worker/       tweezers-worker との通信
worker/                tweezers-worker (C#)
scripts/place/         作った実行ファイルを dist/ に置く
scripts/release.ps1    リリース用の zip の作成
```

CodeBlock: ソースの構成

Hyper-V の操作は、.NET の `tweezers-worker.exe` に分けています。Hyper-V の管理機能 (WMI) を、`System.Management` で扱うためです。

2 つの実行ファイルは、標準入出力で 1 行に 1 つの JSON を送り合います。1 つの要求に 1 つの応答を返しますが、時間のかかる処理では、応答の前に `{"id":7,"progress":50}` の形の途中の行を何度か返します。型は `internal/worker/protocol.go` と `worker/Protocol.cs` で一致させます。互換性のない変更をした場合は、`protocol.go` と `worker/Program.cs` の版を両方とも上げます。

`internal/guest/guests.go` が、ゲストのカーネルの種類を `tweezers-worker` に尋ね、Windows なら PowerShell Direct、Linux なら SSH に振り分けます。種類による違いは、ここより上の層には出しません。

Windows ゲストとのファイルの転送は、`internal/guest/copy.go` が、ホストの Windows PowerShell 5.1 で `copy.ps1` を動かして行います。ファイルは約 1 MB ずつ Base64 にし、標準入出力の 1 行で送ります。1 行ごとに応答を待つため、どちらの側にも大きな待ち行列ができません。

Linux ゲストには、`internal/guest/ssh.go` が Hyper-V ソケットか TCP でつなぎます。スクリプト、パス、パスワードは、すべて標準入力で渡します。ゲストで動かす決まったコマンドは、`shell.go` (実行) と `shellcopy.go` (転送) にあり、どのログイン シェルでも同じ意味になる形で送ります。

## 設計上の約束

- **許可は Go の側で確かめる**: `internal/policy` の判定を済ませてから、`tweezers-worker` に要求を送ります。`tweezers-worker` は許可を確かめません。
- **記録してから操作する**: 操作ログに書けない場合は、操作を行いません。
- **秘密を外に出さない**: 入力した文字列、スクリプト、転送した内容、パスワードを、操作ログ、エラー、標準エラー、コマンド ラインに書きません。誤った引数の値も、エラーに引用しません。パスワードを含む場合がある引数は `internal/tools/secret.go` に定め、`call` はコマンド ラインから受け取りません。
- **引数は SDK より先に確かめる**: Go SDK のエラーは、渡された値や知らない引数の名前を引用します。`internal/tools/args.go` が、ツールの処理の前に入力の定義と照合し、値を含まないエラーを返して記録します。`call` も同じ処理を使います。
- **昇格したセッションにファイルを書かせない**: セッションのフォルダーは、昇格していないプログラムも書き換えられます。画像は `call` の側が書き、セッションは、リンクをたどらない `os.Root` で画像だけを削除します。
- **昇格したプロセスで転送しない**: ホストのファイルの読み書きに、昇格した権限を使わせないためです。昇格しているかを調べられない場合も断ります。
- **許可したフォルダーの外に出ない**: 転送では `os.Root` で読み書きし、ISO では、開いたファイルの実際のパスを Windows に尋ねて確かめます。リンクで外へ出ることを防ぐためです。
- **確かめてから目的の名前にする**: 転送では、受け取る側で一時的な名前に書き、SHA-256 を比べてから名前を変えます。
- **相手を確かめてからパスワードを送る**: SSH では、Hyper-V ソケットでつながった場合か、登録した鍵をサーバーが示した場合だけ、サインインします。サインインは 1 回の呼び出しで 1 回だけです。締め出しを避けるため、拒否された後に別の経路を試しません。
- **Linux のスクリプトは別の接続で止める**: SSH のシグナルは、`sudo` で動くスクリプトに届きません。接続を閉じても、スクリプトは止まりません。
- **許可の値の誤りは診断だけが伝える**: `--allow-vm` の値が見つからないことは、`tweezers_doctor` と `tweezers doctor` だけが返します。ほかのツールと help は、許可していない VM と、存在しない VM を区別しません。
- **許可されていないツールも一覧に載せる**: 呼び出したときのエラーで、必要なオプションを伝えるためです。利用者が `--hide-disabled-tools` を付けた場合だけ除きます。
- **50 秒以内に応答する**: 60 秒で応答を諦めるエージェントがあるためです。それより長くかかる場合があるツールは、`internal/tools/operations.go` の `run` で処理を実行し、番号を返して続けます。
- **画面を返すツールで `structuredContent` を使わない**: あると画像を捨てるエージェントがあるためです。JSON は `content` のテキストに書きます。
- **既存のものを消さない**: 削除できるチェックポイントと VM は、`tweezers` が作った印のあるものだけです。
- **印に ID を入れる**: VM を複製すると、メモも複製されます。ID が一致しない印は無視し、複製した VM を消さないようにします。ID は作るまで決まらないため、仮の印で作り、すべての設定が終わってから正式な印に変えます。仮の印の VM は使わせません。
- **消すファイルは種類で決める**: VM のファイルは、`internal/vmfolder` だけが消します。専用フォルダーの中の、仮想ディスクと Hyper-V のファイルに限り、リンクをたどりません。読み取り専用のファイルかテンプレートがあれば、VM の登録を消す前に断ります。作った VM のディスクを、利用者がそのままテンプレートにしていることがあるためです。
- **親のディスクが変わらないようにする**: 差分ディスクの親が変わると、VM が壊れます。Hyper-V はそれを必ずしも検出しないため、読み取り専用でないテンプレートと、それ自体が差分ディスクのテンプレートを断ります。
- **VM は 1 つずつ作る**: 数を確かめてから作るまでの間に、別のプロセスが作ると、上限を超えるためです。`internal/vmlock` で、同じユーザーのプロセスの間で順番を待ちます。
- **テンプレートのアカウントをネットワークに送らない**: 新しい VM のサーバーの鍵は登録されていません。Linux ゲストでは、相手が確実な Hyper-V ソケットだけで使います。
- **英語で書く**: コメント、ツールの説明、エラー、help は英語です。文書の書き方は、repo の `AGENTS.md` に定めています。

## ツールの追加

1. 必要なら、`worker/` に操作を加え、`internal/worker/protocol.go` と `worker/Protocol.cs` を直します。
2. `internal/tools/` で、入力の型、説明、注釈を書き、`addTool` で登録します。引数の説明は `jsonschema` のタグに、選択肢と範囲は `addTool` の引数 (`oneOf`、`between` など) に、コードの定数を使って書きます。秘密を含む場合がある引数には、選択肢や範囲を書きません。接続する側のプログラムが、値を引用したエラーを表示する場合があるためです。
3. `admit` で許可の確認と記録を行います。新しい許可が要る場合は、`internal/policy` と `cmd/tweezers/main.go` にオプションを加えます。どの許可で使えるかを `internal/tools/tools.go` の `offers` にも書きます。
4. 許可されていない場合、引数が誤っている場合、記録できない場合のテストを加えます。
5. `internal/tools/help/overview.md` の表と、関係する話題に書き加えます。
6. `docs/ja/tools.md`、`docs/ja/reference.md`、`README.md` を直し、同じコミットで英訳に反映します。

ツール名とオプション名が文書や help から漏れていると、`go test` が失敗します。

## help の変更

`tweezers_help` と MCP のリソースは、`internal/tools/help/` の同じファイルを返します。

- 上限値は、`internal/tools/help.go` がコードの定数から表を作ります。本文に書き写すと、定数を変えたときに食い違うためです。
- `--allow-vm` の値は載せません。存在しない VM の名前など、`vm_list` が返さない名前を伝えてしまうためです。値を確かめるのは `tweezers_doctor` の役割です。
- 話題を加える場合は、ファイルを置き、`helpTopics` と引数 `topic` の説明、`overview.md` の話題の表に加えます。
- 1 話題は 19300 バイト以内にします。

## テスト

```shell
go vet ./...
go test ./...
make worker-test
```

CodeBlock: 変更後に実行する検査

Table: テストの内容

| 対象 | 内容 |
| --- | --- |
| `cmd/tweezers` | コマンド ラインの出力先と終了コード、`register` の出力、文書のツール名とオプション名 |
| `internal/tools` | ツールの許可、記録、引数の確認、入力の定義、並行した入力の順番、長い処理の番号と結果と中止、進捗の通知、待機、画像の領域、構成の変更、ISO のパス、help |
| `internal/doctor` | 診断の項目と、許可していない VM の名前が現れないこと |
| `internal/session` | セッションの開始と終了、フォルダーのアクセス権、画像の削除 |
| `internal/cli` | セッションを通した許可、操作ログ、引数の変換、画像の保存、終了コード、秘密がエラーに出ないこと |
| `internal/doclinks` | 文書のリンク |
| `internal/cred` | Windows 資格情報マネージャーでの登録、読み出し、削除 |
| `internal/guest` | スクリプトの出力、エラー、終了コードの受け渡しと、出力の上限。転送の内容の一致、上書き、上限、中止、一時的なファイルの削除。ゲストの代わりに、ホストの別のプロセスで実行する。SSH では、テスト用のサーバーを使い、接続先の順番、サーバーの鍵の確認、サインインの回数、`sudo` での受け渡し、中止を調べる |
| `internal/policy` | VM の名前と ID の照合、操作を選ぶ許可、フォルダー、スイッチ、上限、作った VM とテンプレートの許可 |
| `internal/vmfolder` | 作った VM のフォルダーの作成と確認、消すファイルの選び方、リンクをたどらないこと |
| `internal/vmlock` | 同じプロセスと別のプロセスとの順番待ち |
| `internal/worker` | `tweezers-worker` との通信、途中の行、要求の順番、時間切れ、取り消し、画面の変換 |
| `scripts/place` | 両方の置き換え、使用中かどうかの判定、エラーに書くプロセス、使用中の場合と途中で失敗した場合に元のまま残ること |
| `make worker-test` | 公開用にビルドした `tweezers-worker.exe` での WMI の呼び出し、ゲストの種類の判定、作成したチェックポイントを特定する処理、画面の比較、構成と DVD ドライブの処理 |

`tweezers-worker.exe` は、使わないコードを取り除いて (トリミング) ビルドします。取り除きすぎた場合もビルドは成功し、実行したときに初めて失敗します。`worker/` を変えたら、必ず `make worker-test` を実行してください。

Hyper-V を使うテストは自動化していません。実機で確かめる場合は、テスト用に決めた VM だけを操作し、既存のチェックポイントを変えないでください。最初に新しいチェックポイントを作り、最後にそれを適用してから削除すると、VM を元の状態に戻せます。

### 文書の検査

`internal/doclinks` は、すべての Markdown の相対リンクと、見出しへのリンクを調べます。次の場合に失敗します。

- リンク先のファイルや見出しがない。
- 文書から `docs/prompts/` へリンクしている。
- `README.md` か `docs/` の相対リンクが、リリース用の zip に入らないファイルを指している。

`docs/prompts/` には、作業の検討と決定の記録を置いています。現在の仕様は、この文書を含む `docs/ja/` に書きます。

## CI

`.github/workflows/ci.yml` が、`main` へのプッシュとプル リクエストで、静的検査、テスト、2 つの実行ファイルのビルド、自己診断を Windows で実行します。並列のジョブ `race` は、同じテストを `go test -race` で実行し、並行した処理の間のデータの競合を調べます。

手元で `go test -race ./...` を実行するには、mingw-w64 の gcc などの C コンパイラと、環境変数 `CGO_ENABLED=1` が要ります。

## リリース

版番号は `vYYYYMMDD.N.N` の形式です。日付は日本時間の公開日です。同じ日に 2 回以上公開する場合や、内容の違いを示す場合に、後ろの数字を上げます。

1. `main` の CI が成功していることを確かめます。
2. GitHub で、`main` のコミットに新しいタグを付けて Release を公開します。ノートは英語、日本語の順に書き、互換性のない変更を先頭に置きます。
3. `.github/workflows/release.yml` が、テストとビルドを行い、zip と `SHA256SUMS` を Release に添付します。
4. 添付されたファイルを確かめます。

```shell
sha256sum -c SHA256SUMS
gh attestation verify hyperv-tweezers-mcp-<version>-windows-amd64.zip --repo Hondarer/hyperv-tweezers-mcp
```

CodeBlock: 配布物の確認

ワークフローは 2 つのジョブに分かれています。ビルドのジョブには書き込みの権限がありません。添付のジョブは、ビルドの結果を受け取り、来歴の証明 (attestation) を作って Release に添付します。

Table: zip に入るもの

| パス | 内容 |
| --- | --- |
| `tweezers.exe`、`tweezers-worker.exe` | 実行ファイル |
| `README.md`、`LICENSE`、`SECURITY.md` | 概要、ライセンス、脆弱性の報告方法 |
| `docs/README.md`、`docs/ja/`、`docs/en/` | 文書 |
| `licenses/` | 実行ファイルに含まれる依存のライセンス |

zip を手元で作る場合は、`make release VERSION=v20261223.0.0` を実行します。

## 依存

Table: 直接の依存

| 依存 | 用途 |
| --- | --- |
| `github.com/modelcontextprotocol/go-sdk` | MCP の公式 Go SDK |
| `github.com/google/jsonschema-go` | 入力の定義と、引数の検査。Go SDK も使っている |
| `github.com/Microsoft/go-winio` | Hyper-V ソケットの接続 |
| `golang.org/x/crypto` | SSH の接続と秘密鍵の読み込み |
| `golang.org/x/sys` | Windows API の呼び出し (資格情報、昇格の確認、ファイルのパス、IP アドレスの対応表) |
| `golang.org/x/term` | パスワードの入力、端末かどうかの判定 |
| `System.Management` (NuGet) | WMI の呼び出し |

`.github/dependabot.yml` が、Go のモジュール、GitHub Actions、NuGet のパッケージを毎週調べ、更新のプル リクエストを作ります。差分を確認し、CI の成功を確かめてからマージします。

## 検証済みの範囲

Table: 検証済みの範囲

| 対象 | 状態 | 方法と環境 |
| --- | --- | --- |
| ビルド、テスト、自己診断 | 検証済 | CI (`windows-latest`) と Windows 11 |
| `dist/` の実行ファイルが使用中の場合の `make build`、`make worker-test`、`make clean` | 検証済 | 自動テストと Windows 11 |
| データの競合の検出 | 検証済 | CI (`windows-latest`)。手元での実行は未確認 |
| リリースの作成と来歴の証明 | 検証済 | GitHub Actions |
| Windows 以外でのビルド | 未検証 | なし |

## 制限

- テストは Windows でだけ実行できます。Windows の API を使うパッケージがあるためです。
- Hyper-V を実際に操作する自動テストはありません。
