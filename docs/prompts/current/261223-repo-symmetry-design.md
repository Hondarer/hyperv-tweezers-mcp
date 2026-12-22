<!--
生成元: agree-before-implement スキル
文書種別: 最終仕様 (design)
最終更新日時: 2026-12-23 07:54:08 JST
最終更新エージェント: claude code / セッション ID: 1a6568a8-be37-4006-878f-9d102d8336ac
稼働 OS: Windows
上流文書: `261223-repo-symmetry-overview.md`、`261223-repo-symmetry-discussion.md`、`261223-repo-symmetry-lightadr.md` (削除あり)
下流文書: `261223-repo-symmetry-backlog.md` (削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。上流の `overview.md` がある場合はそこから進行位置を確認し、なければ単体の最終仕様として扱います。
-->

# 261223 repo 構成の対称化 最終仕様

## 目的と範囲

`hyperv-tweezers-mcp` (以下 tweezers) の文書、help、repo の構成を、`backscratcher-mcp` と `agents-watercooler-mcp` にそろえます。2 つの repo の書き方が異なる点は、`backscratcher-mcp` に合わせます。日本語の文章、表記、Markdown の記法は、docsfw (公開 repo は `Hondarer/pub_markdown`) の規範に合わせます。

次の作業は範囲に含めません。

- VM を操作する処理 (`worker/`、`internal/guest`、`internal/keys` など) の動作の変更
- シェルからツールを使う機能と、`register` サブコマンドの追加 (残課題として扱います)
- 今回の変更を含む新しいリリースの公開
- GitHub の repo の設定の変更
- 2 つの参考 repo の改善の実施 (改善点を書いたアドバイザリだけを残します)

## 文書

### ファイルの構成

`docs/ja/` を正本とし、`docs/en/` に同じ構成の英訳を置きます。

Table: 文書と内容

| ファイル | 内容 |
| --- | --- |
| `docs/README.md` | 日英の文書の索引。英語、日本語の順に書く |
| `docs/{ja,en}/user-guide.md` | 仕組み、必要なもの、入手とビルド、エージェントへの登録、動作の確認、使い方、トラブルシューティング |
| `docs/{ja,en}/operations.md` | 安全性の考え方、許可の選び方、ゲストのアカウント、エージェント側の承認、操作ログの管理、更新、運用前の確認項目 |
| `docs/{ja,en}/reference.md` | 書式、ヘルプと終了コード、起動オプション、サブコマンド、MCP サーバーとしての振る舞い、操作ログの形式 |
| `docs/{ja,en}/tools.md` | 全ツール共通の仕様、ツール一覧、各ツールの入出力 |
| `docs/{ja,en}/development.md` | 開発環境、ビルド、ソースの構成、設計上の約束、ツールの追加、テスト、CI、リリース |

- 言語別の 5 文書には、`## 検証済みの範囲` と `## 制限` (英語は `## Verified scope` と `## Limitations`) を置きます。状態は「検証済」「未検証」 (`Verified`、`Unverified`) と書きます。
- README にある検証済みの範囲と制限は、内容を変えずに移します。ツールの動作に関するものは `tools.md` に置き、ほかの文書からはリンクします。
- 文書には現在の仕様だけを書きます。作業の日付や経緯は書かず、`docs/prompts/` へのリンクも張りません。

### 記法

- 表のキャプションは、表の前に `Table:` 行で書きます。
- Mermaid の図のキャプションは、図の後に `Figure:` 行で書きます。
- コード ブロックのキャプションは、ブロックの後に `CodeBlock:` 行で書きます。フェンスの属性には書きません。

> [!NOTE]
> 図には Mermaid を使います。`backscratcher-mcp` と同じ形式で、GitHub の画面にもそのまま図として表示されるためです。

### 登録手順を載せるエージェント

Claude Code、VS Code、そのほかのエージェント (標準入出力の MCP サーバーを登録できるもの) の順に載せます。設定の書式は `backscratcher-mcp` の利用ガイドに合わせます。

検証の状態は、この作業で確認した結果だけを書きます。Claude Code は、一時的な設定ファイルでビルドした `tweezers.exe` を登録し、`tweezers_help` を呼び出せた場合に「検証済」とします。VS Code とそのほかのエージェントは「未検証」とします。

### README

英語、日本語の順に、次の節を同じ構成で置きます。

1. 概要 (Windows x64 のホスト専用であること、初期段階であることを含む)
2. 特長
3. ツール (一覧の表)
4. 同梱スキル
5. クイック スタート (入手、登録、確認)
6. ドキュメント (一覧の表)
7. 安全性 (要点と `operations.md`、`SECURITY.md` への案内)
8. 変更履歴 (GitHub Releases への案内)
9. ライセンス

### AGENTS.md

今ある構成、ビルドとテスト、規則の内容は残し、次を加えます。

- `Documentation policy` の節。言語 (日本語が正本で、英訳を同じコミットで直す)、書くこと、書かないこと、更新の手順、`docs/prompts/` の扱いを、参考 repo と同じ内容で書きます。
- 日本語の文書に関する規則。キャプションの記法などの要点を書き、詳しい規範は `Hondarer/pub_markdown` の文書へ URL でリンクします。`text_style_jp.py` は、手元にある場合に実行する手順とし、CI の条件にはしません。
- help の正本が `internal/tools/help/*.md` であること。

`make release` の例の版番号は、日付の形式に直します。

## MCP の help

### ツールと Resource

ツール `tweezers_help` を追加します。引数は `topic` だけで、省略時は `overview` です。読み取り専用のツールとして登録し、許可のオプションがなくても使えます。知らない `topic` には、使える話題を並べたエラーを返します。

同じ内容を、MCP の Resource `tweezers://help/<topic>` (`text/markdown`) でも公開します。本文は英語で、`internal/tools/help/<topic>.md` に置き、実行ファイルに埋め込みます。

Table: help の話題

| `topic` | 内容 |
| --- | --- |
| `overview` | 全体の説明、目的別のツールの表、勧める手順、話題の一覧 |
| `input` | 画面と座標、文字列とキーとマウス、Linux ゲストの `layout`、サインイン画面、UAC の承認の判断 |
| `power` | 電源の操作、チェックポイントの作成、適用、削除と、適用の前後の手順 |
| `exec` | `vm_exec` の使い方、結果の読み方、時間切れ、アカウントがない場合の案内 |
| `policy` | 許可のオプションと、拒否されたときの対応 |
| `limits` | 上限値と、できないこと |

> [!NOTE]
> チェックポイントの適用には VM の停止と起動が必要なため、電源とチェックポイントを 1 つの話題 `power` にまとめます。

### 実行時の設定

`overview` と `limits` の先頭に、現在の設定の表を付けます。表には、版、4 つの許可 (`input`、`power`、`checkpoint`、`exec`) の状態、入力できる文字数、スクリプトの大きさ、時間の上限を載せます。値はコードの定数と起動オプションから作ります。

`--allow-vm` に指定された名前と、ゲストのアカウントは載せません。使える VM は `vm_list` に案内します。

### 案内と記録

- 接続時に渡す instructions は、今の 6 項目を残し、`tweezers_help` と話題の一覧を案内する 1 行を加えます。
- `tweezers_help` の呼び出しも、ほかのツールと同じく操作ログに記録します。`detail` には話題の名前を書き、知らない話題は入力をそのまま残さず `invalid topic` と書きます。Resource の読み取りはツールの呼び出しではないため、記録しません。

## コマンド ラインのヘルプ

Table: コマンド ラインの動作

| 操作 | 動作 | 終了コード |
| --- | --- | --- |
| `tweezers help`、`-h`、`--help` | 書式、サブコマンドの一覧、終了コード、起動オプションを標準出力に出す | 0 |
| `tweezers help COMMAND`、`tweezers COMMAND help`、`tweezers COMMAND --help` | サブコマンド (`credential`、`version`) のヘルプを標準出力に出す。`credential set --help` なども同じ | 0 |
| 使い方の誤り (知らないオプションやサブコマンド、引数の不足、`--mcp` の付け忘れ) | 誤りの 1 行と短い書式を標準エラーに出す | 2 |
| 実行時の失敗 | 今と同じく、理由を標準エラーに出す | 1 |

正しい使い方をしている登録コマンド、`tweezers version` の出力、`credential` の各操作の動作は変えません。誤りの表示には、パスワードを含めません。

## スキルと補助ファイル

- `.agents/skills/tweezers-connect/SKILL.md` を英語で作ります。2 つの実行ファイルの配置、Hyper-V Administrators に入っているかの確認、許可する VM と操作の確認、登録コマンドの提示、`vm_list` での動作確認を、この順で扱います。許可は必要な分だけを提案し、利用者の確認なしに `--allow-*` を足さないこと、ゲストのパスワードを会話やコマンド ラインに書かせず、利用者が自分で `tweezers credential set` を実行することを書きます。
- `SECURITY.md` を英語で作ります。最新のリリースだけをサポートすることと、GitHub の非公開の報告機能で報告することを書きます。
- `.github/dependabot.yml` を作り、Go modules (`/`)、GitHub Actions (`/`)、NuGet (`/worker`) を週に 1 回調べます。

> [!IMPORTANT]
> 脆弱性の報告を受け取るには、GitHub の repo の設定で非公開の報告機能 (Private vulnerability reporting) を有効にする必要があります。この設定は利用者が行います。

## 文書の自動検査

`go test ./...` で次を検査します。CI のワークフローは変えません。

- `internal/doclinks/`: Markdown の相対リンクと見出しへのリンクの行き先があること、正本の文書から `docs/prompts/` へリンクしていないこと。`backscratcher-mcp` の検査を移します。
- `internal/doclinks/`: README と `docs/` の相対リンクが、配布する zip に入るファイルだけを指すこと。
- `cmd/tweezers/docsync_test.go`: `tools.md` のツール名と `reference.md` のオプション名が、日英ともコードと過不足なく一致すること。ほかの文書に、存在しないツール名やオプション名がないこと。
- `internal/tools/`: `overview` の表に全ツールが載っていること、help の話題と Resource がそろっていること、各話題が 19,300 バイト以下であること、`--allow-vm` の名前が help に出ないこと。

## 配布する zip

`scripts/release.ps1` で、今の内容に `docs/README.md`、`docs/ja/`、`docs/en/`、`SECURITY.md` を加えます。`docs/prompts/` は入れません。

> [!NOTE]
> `SECURITY.md` は README からリンクするため、zip の中でリンクが切れないように入れます。zip に入らないソース コード、`AGENTS.md`、スキルは、README と `docs/` から相対リンクにせず、パスの表記か GitHub の URL で示します。

## 公開済みリリースの改名

版番号は `vYYYYMMDD.N.N` の形式とし、日付には日本時間の公開日を使います。この形式と公開の手順を `development.md` に書きます。

Table: 改名するリリース

| 今の版 | 新しい版 | コミット |
| --- | --- | --- |
| `v0.1.0` | `v20261223.0.0` | `0d79f39` |
| `v0.1.1` | `v20261223.0.1` | `ce1a942` |

次の順に進めます。

1. 今の 2 つの Release のノートと配布物を、作業用の一時フォルダーに保存します。
2. `v20261223.0.0`、`v20261223.0.1` の順に、同じコミットを指定して Release を公開します。ノートは今の本文を使い、版の名前と README への URL だけを新しい版に直します。`v20261223.0.1` を最新のリリースにします。
3. 既存のリリースのワークフローが作った配布物を確認します。確認するのは、`SHA256SUMS` との一致、来歴の証明、`tweezers version` の表示、zip に入るファイルの一覧が元と同じであることです。
4. 2 つとも確認できたあとで、`v0.1.0` と `v0.1.1` の Release とタグを、GitHub と手元の両方から削除します。
5. Release とタグの一覧に、新しい 2 つだけがあることを確認します。

手順 3 で 1 つでも確認できない場合は、古い Release とタグを削除せずに作業を止め、利用者に報告します。

> [!IMPORTANT]
> 削除した Release とタグの URL は開けなくなります。公開日時は作り直した日時になり、ダウンロード数は 0 に戻ります。作り直した zip のハッシュ値は、元の zip と異なります。

## 参考 repo へのアドバイザリ

2 つの参考 repo に、それぞれ `docs/prompts/current/261223-repo-symmetry-advisory.md` を日本語で作ります。追加するのはこの 1 ファイルずつだけです。既存のファイルは変えず、コミットもしません。

### 書く内容

- 冒頭に、これが提案であり、採否はその repo の作業で決めること、調べた日とコミット、調べた方法を書きます。
- 改善点ごとに、現状と根拠 (ファイル、見出し、コマンドの結果)、影響、提案、優先度を書きます。参考になる実装が別の repo にあれば、そのパスとコミットを示します。
- 調べたうえで改善点としなかったものは、理由を付けて短く書きます。
- その repo だけを開いた人が読めるように、必要な説明はアドバイザリの中に書きます。

### 改善点の候補

Table: アドバイザリに書く改善点の候補

| repo | 改善点 | 確認した現状 |
| --- | --- | --- |
| `backscratcher-mcp` | コード ブロックのキャプションを `CodeBlock:` 行にする | フェンスの属性に書いたものが、日英に 14 か所ずつある |
| `backscratcher-mcp` | docsfw の規範への案内と `CodeBlock:` の規則を `AGENTS.md` に書く | どちらも記載がない |
| `agents-watercooler-mcp` | 日本語の文書を docsfw の規範にそろえ、案内を `AGENTS.md` に書く | `text_style_jp.py` の指摘が 266 件ある。多いのは、表の後ろにあるキャプション (88 件)、全角と半角の間の空白 (49 件)、罫線文字 (41 件) |
| `agents-watercooler-mcp` | 検証済みの範囲と制限の見出しの名前をそろえる | 「検証済みの範囲」と「検証範囲」、「制限事項」が混在している |
| `agents-watercooler-mcp` | サブコマンドのヘルプの出力先と終了コードをそろえる | `user add --help` などは標準エラーに出る。`help user` は全体のヘルプを出す。`serve` に知らないオプションを付けると終了コードが 1 になる (`tools`、`call`、`user list` は 2) |
| `agents-watercooler-mcp` | 文書のリンク、ツール名、オプション名を自動テストで検査する | 検査がない。文書の相対リンクに切れはないが、過去の記録に 19 か所ある |
| `agents-watercooler-mcp` | `SECURITY.md` と `dependabot.yml` を加え、非公開の報告機能を有効にする | 2 つのファイルがなく、報告機能は無効になっている |
| `agents-watercooler-mcp` | GitHub Actions のアクションをコミット ID で固定する | `@v7` のようなタグで指定している |
| `agents-watercooler-mcp` | リリースの作成を自動化し、来歴の証明を付ける | 手元でビルドして添付する手順で、リリースのワークフローがない |

候補は、アドバイザリを書くときにもう一度確かめ、直っているものは除きます。tweezers の作業で新しく見つかった改善点は、根拠を確認できたものだけを加えます。

> [!NOTE]
> 2 つの repo の `AGENTS.md` が定める記録の種類に、`advisory` はありません。進行中の案件の記録と区別するため、ファイル名にはこの種類を使います。`AGENTS.md` への追加は、アドバイザリの中で提案します。

## 作業の順序

`AGENTS.md`、help とコマンド ラインの実装、日本語の文書、英訳、README と索引、スキルと補助ファイル、自動検査、zip の順に進めます。リリースの改名は repo の変更に依存しないため、これらの検証が終わったあとに行います。アドバイザリは、tweezers の作業で分かったことも書けるように、最後に作ります。

3 つの repo の変更は、それぞれの作業ツリーに残します。コミットとプッシュは、利用者の依頼を受けてから行います。

## 受入条件

1. この仕様に挙げたファイルがそろい、`docs/ja/` と `docs/en/` の見出し、表、コード ブロックの数と順序が一致する。
2. 今の README にある検証済みの範囲と制限の項目が、すべて docs に残っている。
3. `go vet ./...`、`go test ./...`、`make build`、`make worker-test` が成功する。
4. ビルドした `tweezers.exe` に標準入出力で接続し、`initialize`、`tools/list`、`tweezers_help` の全話題、Resource の一覧と読み取りが仕様どおりに動く。VM は操作しない。
5. コマンド ラインの動作の表のとおりに、出力先と終了コードが変わる。
6. `make release` で作った zip に仕様どおりの文書が入り、README と `docs/` の相対リンクが zip の中で切れない。
7. 日本語の文書に `text_style_jp.py` を適用しても、変更の指摘が残らない。
8. 新しい 2 つの Release が改名の手順 3 の確認を満たし、古い Release とタグが残っていない。
9. 2 つの参考 repo にアドバイザリが 1 件ずつあり、すべての改善点に根拠がある。`git status` で、ほかに変更がない。`backscratcher-mcp` では、文書のリンクの検査 (`go test ./internal/doclinks/`) が成功する。

## 永続的な知見の反映先

Table: 知見と反映先

| 知見 | 反映先 |
| --- | --- |
| 文書の方針、言語の扱い、docsfw の規範への案内 | `AGENTS.md` |
| 版番号の形式、公開の手順、zip に入るファイル | `docs/ja/development.md` と英訳 |
| help の本文の置き場所、話題を足す手順、上限値を定数から作る理由 | `docs/ja/development.md` と英訳、`internal/tools/help.go` のコメント |
| help に VM の名前を載せない理由 | `internal/tools/help.go` のコメント |
| 許可の選び方、アカウントと操作ログの扱い | `docs/ja/operations.md` と英訳 |
