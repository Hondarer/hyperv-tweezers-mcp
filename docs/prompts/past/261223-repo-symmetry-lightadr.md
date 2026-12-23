<!--
生成元: agree-before-implement スキル
文書種別: 簡易 ADR (lightadr)
最終更新日時: 2026-12-23 07:54:08 JST
最終更新エージェント: claude code / セッション ID: 1a6568a8-be37-4006-878f-9d102d8336ac
稼働 OS: Windows
上流文書: `261223-repo-symmetry-overview.md`、`261223-repo-symmetry-discussion.md` (削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。上流の `overview.md` がある場合はそこから進行位置を確認し、なければ単体の決定事項の記録として扱います。
-->

# 261223 repo 構成の対称化 簡易 ADR

この文書は、検討で得られた事実、ユーザーの選択とコメント、および現時点で有効な決定事項をまとめた簡易 ADR (Architectural Decision Record) です。

## 決定事項一覧

| 決定 ID | 題名 | 最終更新日 | 源泉 |
| --- | --- | --- | --- |
| [LADR-001](#ladr-001-参考-repo-と等価な構成への整備) | 参考 repo と等価な構成への整備 | 2026-12-23 | 初回の依頼 (対話) |
| [LADR-002](#ladr-002-文書の構成と従う規範) | 文書の構成と従う規範 | 2026-12-23 | [Q-001](261223-repo-symmetry-discussion.md#q-001-2-つの参考-repo-が食い違うときの基準)、[Q-002](261223-repo-symmetry-discussion.md#q-002-docs-の文書の分け方)、[Q-003](261223-repo-symmetry-discussion.md#q-003-readme-に残す内容)、[Q-004](261223-repo-symmetry-discussion.md#q-004-登録手順を載せるエージェント)、[Q-014](261223-repo-symmetry-discussion.md#q-014-配布する-zip-に入れる文書)、[Q-018](261223-repo-symmetry-discussion.md#q-018-文章の規範の示し方) |
| [LADR-003](#ladr-003-mcp-とコマンド-ラインの-help) | MCP とコマンド ラインの help | 2026-12-23 | [Q-005](261223-repo-symmetry-discussion.md#q-005-mcp-の-help-の形)、[Q-006](261223-repo-symmetry-discussion.md#q-006-help-のツールの名前)、[Q-007](261223-repo-symmetry-discussion.md#q-007-help-に載せる実行時の設定)、[Q-008](261223-repo-symmetry-discussion.md#q-008-コマンド-ラインのヘルプ) |
| [LADR-004](#ladr-004-スキルと補助ファイル) | スキルと補助ファイル | 2026-12-23 | [Q-009](261223-repo-symmetry-discussion.md#q-009-接続用のスキル)、[Q-012](261223-repo-symmetry-discussion.md#q-012-補助ファイルの追加) |
| [LADR-005](#ladr-005-文書の検査と受入れの確認) | 文書の検査と受入れの確認 | 2026-12-23 | [Q-011](261223-repo-symmetry-discussion.md#q-011-文書の自動検査)、[Q-015](261223-repo-symmetry-discussion.md#q-015-受入れの確認方法) |
| [LADR-006](#ladr-006-製品の機能の追加の見送り) | 製品の機能の追加の見送り | 2026-12-23 | [Q-010](261223-repo-symmetry-discussion.md#q-010-製品の機能の追加) |
| [LADR-007](#ladr-007-版番号と公開済みリリースの改名) | 版番号と公開済みリリースの改名 | 2026-12-23 | [Q-013](261223-repo-symmetry-discussion.md#q-013-版番号の形式)、[Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法)、[Q-017](261223-repo-symmetry-discussion.md#q-017-公開済みリリースの新しい版番号) |
| [LADR-008](#ladr-008-先行-repo-へのアドバイザリ) | 先行 repo へのアドバイザリ | 2026-12-23 | [Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ) |

## LADR-001 参考 repo と等価な構成への整備

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

`hyperv-tweezers-mcp` の文書は README だけで、エージェントに使い方を返す help もありません。同じ所有者の `backscratcher-mcp` と `agents-watercooler-mcp` は、文書と help の構成を備えています。3 つの repo を、対称性のある構成にすることが求められました。

### 得られた事実

- 参考 repo はどちらも、`docs/ja/` を正本、`docs/en/` を英訳とし、`docs/README.md` に日英の索引を置いています (`backscratcher-mcp` の `2f0597a`、`agents-watercooler-mcp` の `d922e7b`)。
- 参考 repo はどちらも、`AGENTS.md` に文書の方針を置き、作業の記録を `docs/prompts/current/` と `docs/prompts/past/` に日本語で残しています (同上)。
- 参考 repo はどちらも、使い方を返す MCP のツールを備えています。`backscratcher-mcp` は `help_get`、`agents-watercooler-mcp` は `watercooler_help` です (同上)。
- `hyperv-tweezers-mcp` には、`docs/prompts/` のフォルダー以外の docs と、help のツールがありません (`ce1a942`)。

### 決定

- `backscratcher-mcp` と `agents-watercooler-mcp` の構造を参考に、docs を同様に整備する。
- MCP の help を整備する。
- repo のスタイルを、参考 repo と等価にする。
- 作業は agree-before-implement スキルに従って計画し、記録を `docs/prompts/current/` に置く。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:34 | 初回の依頼 (対話) | 明示の指示 | 対称性を持った repo となるように作業を計画する | 新規に決定 |

## LADR-002 文書の構成と従う規範

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

2 つの参考 repo には書き方の異なる点があり、tweezers の文書の分け方と README の内容も決める必要がありました。

### 得られた事実

- `backscratcher-mcp` の日本語文書から選んだ 3 件は、docsfw の `text_style_jp.py` で変更の指摘がありませんでした (docsfw の `36aab06`)。
- コード ブロックのキャプションは、`backscratcher-mcp` ではフェンスの属性、docsfw では直後の `CodeBlock:` 行です。
- 現在の zip に入る文書は、README、LICENSE、依存のライセンスです (`scripts/release.ps1`)。

### 決定

- 構成と細部は `backscratcher-mcp` に合わせる。日本語の文章、表記、Markdown の記法は docsfw の規範に合わせる。
- `AGENTS.md` には記法などの要点を書き、詳しい規範は `Hondarer/pub_markdown` の文書へ URL でリンクする。
- `docs/ja/` と `docs/en/` に、`user-guide.md`、`operations.md`、`reference.md`、`tools.md`、`development.md` を置く。
- 検証済みの範囲と制限の詳しい記述は docs に移す。README には概要、ツールの一覧、クイック スタート、安全性の要点、文書の一覧、変更履歴、ライセンスを残す。
- 利用ガイドには Claude Code、VS Code、そのほかのエージェントの登録手順を載せ、動かしていないものは「未検証」と書く。
- リリースの zip に `docs/README.md`、`docs/ja/`、`docs/en/` を入れる。`docs/prompts/` は入れない。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-001](261223-repo-symmetry-discussion.md#q-001-2-つの参考-repo-が食い違うときの基準) | A: `backscratcher-mcp` に合わせる | docsfw の各種規範に合わせる | 新規に決定 |
| 2026-12-23 07:39 | [Q-002](261223-repo-symmetry-discussion.md#q-002-docs-の文書の分け方) | B: 4 文書に加えて `tools.md` を分ける | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-003](261223-repo-symmetry-discussion.md#q-003-readme-に残す内容) | A: docs に移す | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-004](261223-repo-symmetry-discussion.md#q-004-登録手順を載せるエージェント) | A: ほかのエージェントも載せる | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-014](261223-repo-symmetry-discussion.md#q-014-配布する-zip-に入れる文書) | A: docs を入れる | なし | 新規に決定 |
| 2026-12-23 07:47 | [Q-018](261223-repo-symmetry-discussion.md#q-018-文章の規範の示し方) | A: 要点を書き、詳細はリンクする | なし | 決定を補足 |

## LADR-003 MCP とコマンド ラインの help

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

エージェントに使い方を返す help がなく、コマンド ラインのヘルプの動作も参考 repo と異なっていました。

### 得られた事実

- `backscratcher-mcp` は help を話題ごとに分け、MCP の Resource でも公開しています (`2f0597a`)。
- tweezers の `credential --help` は終了コード 2 を返し、`help` は使い方の誤りになります (`ce1a942`)。

### 決定

- help を話題ごとに分け、MCP のツールと Resource の両方で公開する。
- ツールの名前は `tweezers_help` とする。
- 上限値と、許可された操作の状態を載せる。VM の名前は載せず、`vm_list` に案内する。
- コマンド ラインのヘルプの出力先、`help` サブコマンド、終了コード、誤りの表示、終了コードの説明を `backscratcher-mcp` にそろえる。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-005](261223-repo-symmetry-discussion.md#q-005-mcp-の-help-の形) | B: 話題ごとに分ける | 大きくなると 1 つでは長すぎるので、先を見て分割しておく | 新規に決定 |
| 2026-12-23 07:39 | [Q-006](261223-repo-symmetry-discussion.md#q-006-help-のツールの名前) | A: `tweezers_help` | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-007](261223-repo-symmetry-discussion.md#q-007-help-に載せる実行時の設定) | A: 上限値と許可の状態 | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-008](261223-repo-symmetry-discussion.md#q-008-コマンド-ラインのヘルプ) | A: 5 点をそろえる | なし | 新規に決定 |

## LADR-004 スキルと補助ファイル

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

参考 repo にあって tweezers にない、スキルと補助ファイルの扱いを決める必要がありました。

### 得られた事実

- 接続用のスキルは両方の参考 repo にあります。`SECURITY.md` と `dependabot.yml` は `backscratcher-mcp` だけにあります。

### 決定

- `.agents/skills/tweezers-connect/SKILL.md` を追加する。
- `SECURITY.md` を追加する。
- `.github/dependabot.yml` を追加し、Go modules、GitHub Actions、NuGet を対象にする。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-009](261223-repo-symmetry-discussion.md#q-009-接続用のスキル) | A: 今回追加する | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-012](261223-repo-symmetry-discussion.md#q-012-補助ファイルの追加) | A と B: 両方を追加する | なし | 新規に決定 |

## LADR-005 文書の検査と受入れの確認

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

文書とコードの一致を保つ方法と、成果物を確認する範囲を決める必要がありました。

### 得られた事実

- tweezers の CI は `go test ./...` を実行しています。
- `AGENTS.md` は、利用者が指定した試験用の VM だけを操作するよう定めています。

### 決定

- リンクの検査と、ツール名・オプション名の照合を自動テストに入れる。
- 自動テスト、ビルド、ビルドした実行ファイルへの接続で確認する。VM は操作しない。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-011](261223-repo-symmetry-discussion.md#q-011-文書の自動検査) | A: 両方を入れる | なし | 新規に決定 |
| 2026-12-23 07:39 | [Q-015](261223-repo-symmetry-discussion.md#q-015-受入れの確認方法) | A: VM を操作せずに確認する | なし | 新規に決定 |

## LADR-006 製品の機能の追加の見送り

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

参考 repo の文書とスキルの一部は、tweezers にない機能を前提にしています。

### 得られた事実

- シェルからツールを使う機能は両方の参考 repo に、`register` サブコマンドは `backscratcher-mcp` にあります。

### 決定

- シェルからツールを使う機能と `register` サブコマンドは、今回の範囲に含めない。調査結果を残課題として整理する。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-010](261223-repo-symmetry-discussion.md#q-010-製品の機能の追加) | A: 含めず、残課題に記録する | 調査結果を残課題として整理する | 新規に決定 |

## LADR-007 版番号と公開済みリリースの改名

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

参考 repo の版番号は日付の形式で、tweezers は `v0.x.y` でした。公開済みの 2 つのリリースも、新しい形式に改名することが求められました。

### 得られた事実

- `v0.1.0` は 2026-12-23 03:58、`v0.1.1` は同じ日の 07:01 (どちらも日本時間) に公開されました (GitHub Releases)。
- 版は、タグのほか、zip の名前、実行ファイル、リリース ノートに入っています。zip と実行ファイルの版は、作り直さなければ変わりません。

### 決定

- 次のリリースから、版番号を `vYYYYMMDD.N.N` の形式にする。
- `v0.1.0` を `v20261223.0.0`、`v0.1.1` を `v20261223.0.1` に改名する。
- 改名は、同じコミットから新しい版で作り直して行う。新しい配布物を確認したあとに、古い Release とタグを削除する。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:39 | [Q-013](261223-repo-symmetry-discussion.md#q-013-版番号の形式) | A: 次のリリースから日付の形式にする | 以前のリリースも改名する | 新規に決定 |
| 2026-12-23 07:47 | [Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法) | A: 作り直し、確認後に古いものを削除する | なし | 決定を補足 |
| 2026-12-23 07:47 | [Q-017](261223-repo-symmetry-discussion.md#q-017-公開済みリリースの新しい版番号) | A: `v20261223.0.0` と `v20261223.0.1` | なし | 決定を補足 |

## LADR-008 先行 repo へのアドバイザリ

決定者: Tetsuo Honda  
最終更新日: 2026-12-23

### 背景と課題

構成をそろえるための調査で、参考にした 2 つの repo にも改善できる点が見つかりました。

### 得られた事実

- `backscratcher-mcp` (`2f0597a`) の `docs/ja/` には、フェンスの属性に書いたコード ブロックのキャプションが 14 か所あります。
- `agents-watercooler-mcp` (`d922e7b`) の日本語の文書 12 件に `text_style_jp.py --dry-run` を実行すると、266 件の指摘があります。`backscratcher-mcp` の 19 件の文書では、指摘は 0 件です。
- 2 つの repo の `AGENTS.md` は、`docs/prompts/current/` に置く記録の種類を 6 つ挙げていて、`advisory` は含みません。

### 決定

- 2 つの参考 repo の `docs/prompts/current/` に、改善点を書いたアドバイザリを 1 件ずつ残す。

### 経緯

| 日時 (JST) | 源泉 | ユーザーの選択 | ユーザーのコメント | 決定への反映 |
| --- | --- | --- | --- | --- |
| 2026-12-23 07:54 | [Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ) | 対話での指示 | 先行2repoへの改善点を、先行2repoのprompts/current に アドバイザリとして残すことも作業に盛り込んでください | 新規に決定 |
