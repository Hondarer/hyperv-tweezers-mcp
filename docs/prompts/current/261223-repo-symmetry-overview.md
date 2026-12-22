<!--
生成元: agree-before-implement スキル
文書種別: 全体管理文書 (overview)
最終更新日時: 2026-12-23 08:46:14 JST
最終更新エージェント: claude code / セッション ID: 1a6568a8-be37-4006-878f-9d102d8336ac
稼働 OS: Windows
下流文書: `261223-repo-symmetry-discussion.md`、`261223-repo-symmetry-lightadr.md`、`261223-repo-symmetry-design.md`、`261223-repo-symmetry-backlog.md` (未作成・削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。この文書と最新の検討用 Markdown、対象成果物の実態を照合し、作業 WBS の `← **CURRENT**` (並行待機時は `🔁️`) から再開します。
-->

# 261223 repo 構成の対称化 全体管理

## 案件の識別

検討 ID: 261223-repo-symmetry

検討用 Markdown の版: 4

状態: 完了

## 作業 WBS と進捗管理

凡例: ⏸️ 未着手、🔁️ 実施中、🚫 ブロック中、⚠️ 要注意、✅ 完了。現在取り組んでいる末端項目の末尾に `← **CURRENT**` を付けます。

フェーズ 4 は、Q-001 から Q-019 の回答を反映した計画です。

- ✅ 1. 検討用 Markdown のための情報収集と質問の実施
    - ✅ 1.1. 3 つの repo の構成、文書、help、配布方法の調査
    - ✅ 1.2. 論点の抽出と確認項目 ([Q-001](261223-repo-symmetry-discussion.md#q-001-2-つの参考-repo-が食い違うときの基準) から [Q-015](261223-repo-symmetry-discussion.md#q-015-受入れの確認方法)) の作成
    - ✅ 1.3. ユーザー回答 (Q-001 から Q-015) の受付と記録
    - ✅ 1.4. 回答検証、補足 (docsfw の規範、改名、残課題) の調査、簡易 ADR (`lightadr.md`) と `backlog.md` への反映、WBS 見直し
    - ✅ 1.5. 追加の質問 ([Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法) から [Q-018](261223-repo-symmetry-discussion.md#q-018-文章の規範の示し方)) への回答の受付と記録
    - ✅ 1.6. 追加の回答の検証と反映
    - ✅ 1.7. 追加の指示 ([Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ)) の調査と反映
- ✅ 2. 前提合意と残懸念の解消 (第 1 ゲート: 自動通過)
    - ✅ 2.1. 全論点の未解決事項・質問の解消確認
    - ✅ 2.2. 方針確定・簡易 ADR 一致確認・合意版記録
- ✅ 3. 最終仕様 (`design.md`) の作成と承認の受付 (第 2 ゲート)
    - ✅ 3.1. 最終仕様 (`261223-repo-symmetry-design.md`) の作成 (各文書の章立て、help の本文の構成、受入条件を含む)
    - ✅ 3.2. 受入条件と整合性の確認
    - ✅ 3.3. 最終仕様の承認の受付 (第 2 ゲート)
- ✅ 4. 承認された最終仕様に従った作業の実施
    - ✅ 4.1. `AGENTS.md` に文書の方針と規範を追加 (Q-001、Q-018)
    - ✅ 4.2. MCP の help の実装とテスト: `internal/tools/help.go`、`internal/tools/help/*.md`、`internal/tools/tools.go` の instructions (Q-005、Q-006、Q-007)
    - ✅ 4.3. コマンド ラインのヘルプの変更とテスト: `cmd/tweezers/main.go`、`cmd/tweezers/credential.go` (Q-008)
    - ✅ 4.4. `docs/ja/tools.md` と `docs/ja/reference.md` の作成 (Q-002。4.2 と 4.3 の結果を反映)
    - ✅ 4.5. `docs/ja/user-guide.md` の作成 (Q-004)
    - ✅ 4.6. `docs/ja/operations.md` の作成
    - ✅ 4.7. `docs/ja/development.md` の作成 (Q-013 の版番号の形式を含む)
    - ✅ 4.8. `docs/en/` の 5 文書の英訳
    - ✅ 4.9. `docs/README.md` の作成と `README.md` の再構成 (Q-003)
    - ✅ 4.10. `.agents/skills/tweezers-connect/SKILL.md` の作成 (Q-009)
    - ✅ 4.11. `SECURITY.md` と `.github/dependabot.yml` の作成 (Q-012)
    - ✅ 4.12. 文書の検査の追加: `internal/doclinks/`、`cmd/tweezers/docsync_test.go` (Q-011)
    - ✅ 4.13. 配布する zip への文書の追加: `scripts/release.ps1` (Q-014)
    - ✅ 4.14. 公開済みリリースの改名 (Q-013、Q-016、Q-017)
    - ✅ 4.15. 機械的検証と、ビルドした実行ファイルでの確認 (Q-015)
    - ✅ 4.16. 2 つの参考 repo へのアドバイザリの作成 (Q-019)
    - ✅ 4.17. 受入条件への適合確認
    - ✅ 4.18. 簡易 ADR (`lightadr.md`) の最終確認
    - ✅ 4.19. 残課題一覧 (`backlog.md`) の再構築と整理 (Q-010 の見送り分を含む)
- ✅ 5. 成果物の承認の受付 (第 3 ゲート)
    - ✅ 5.1. 成果物・検証結果・残課題の提示
    - ✅ 5.2. 成果物の承認の受付 (第 3 ゲート・終了処理)

## 対象と参照資料

対象成果物: tweezers の文書、MCP の help、repo の構成と、2 つの参考 repo のアドバイザリ。ファイルごとの内訳は作業 WBS のフェーズ 4 に記載

今回の対象範囲: 参考 repo と等価な repo のスタイルにすること ([LADR-001](261223-repo-symmetry-lightadr.md#ladr-001-参考-repo-と等価な構成への整備))。製品の機能の追加は含めない ([LADR-006](261223-repo-symmetry-lightadr.md#ladr-006-製品の機能の追加の見送り))。公開済みリリースの改名を含む ([LADR-007](261223-repo-symmetry-lightadr.md#ladr-007-版番号と公開済みリリースの改名))

書き込み可能な検討文書: この文書、検討用 Markdown (`discussion.md`)、簡易 ADR (`lightadr.md`)、残課題一覧 (`backlog.md`)

参照資料と版:

| 資料 | 版 | 参照した内容 |
| --- | --- | --- |
| tweezers (この repo) | `ce1a942` | README、AGENTS.md、`cmd/`、`internal/tools/`、`internal/policy/`、CI、リリース |
| `backscratcher-mcp` | `2f0597a` | README、AGENTS.md、SECURITY.md、`docs/`、`internal/tools/help*`、`internal/doclinks/`、CI、リリース |
| `agents-watercooler-mcp` | `d922e7b` | README、AGENTS.md、`docs/`、`internal/tools/help.go`、スキル、CI |
| docsfw (`Hondarer/pub_markdown`) | `36aab06` | 文章規範、表記、翻訳の表記、表・図・コード ブロックのキャプション、`text_style_jp.py` |
| `v0.1.0`、`v0.1.1` の Release | 2026-12-23 時点 | タグ、配布物、公開日時、リリース ノート、ワークフロー |

### 構成の比較

| 構成要素 | `backscratcher-mcp` | `agents-watercooler-mcp` | tweezers |
| --- | --- | --- | --- |
| `docs/README.md`、`docs/ja/`、`docs/en/` | あり (17 文書) | あり (10 文書) | なし |
| `docs/prompts/current`、`docs/prompts/past` | あり | あり | フォルダーと `past/README.md` あり (未コミット) |
| AGENTS.md の文書の方針 | あり | あり | なし |
| MCP の help のツール | `help_get` | `watercooler_help` | なし |
| 接続用のスキル | あり | あり | なし |
| シェルから使う機能とスキル | あり | あり | なし |
| 文書の自動検査 | あり | なし | なし |
| `SECURITY.md`、`dependabot.yml` | あり | なし | なし |
| 版番号 | `vYYYYMMDD.N.N` | `vYYYYMMDD.N.N` | `v0.x.y` |

## 観点別の確認

| 観点 | 状態 | 根拠・関連 Q |
| --- | --- | --- |
| 目的・利用者 | 確認済み | [LADR-001](261223-repo-symmetry-lightadr.md#ladr-001-参考-repo-と等価な構成への整備)、[Q-004](261223-repo-symmetry-discussion.md#q-004-登録手順を載せるエージェント) |
| 範囲・境界 | 確認済み | [Q-002](261223-repo-symmetry-discussion.md#q-002-docs-の文書の分け方)、[Q-008](261223-repo-symmetry-discussion.md#q-008-コマンド-ラインのヘルプ)、[Q-009](261223-repo-symmetry-discussion.md#q-009-接続用のスキル)、[Q-010](261223-repo-symmetry-discussion.md#q-010-製品の機能の追加)、[Q-012](261223-repo-symmetry-discussion.md#q-012-補助ファイルの追加)、[Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法)、[Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ) |
| 入力・根拠 | 確認済み | 「対象と参照資料」の資料と版 |
| 整合性・依存関係 | 確認済み | [Q-001](261223-repo-symmetry-discussion.md#q-001-2-つの参考-repo-が食い違うときの基準)、[Q-003](261223-repo-symmetry-discussion.md#q-003-readme-に残す内容)、[Q-006](261223-repo-symmetry-discussion.md#q-006-help-のツールの名前)、[Q-013](261223-repo-symmetry-discussion.md#q-013-版番号の形式)、[Q-014](261223-repo-symmetry-discussion.md#q-014-配布する-zip-に入れる文書)、[Q-017](261223-repo-symmetry-discussion.md#q-017-公開済みリリースの新しい版番号)、[Q-018](261223-repo-symmetry-discussion.md#q-018-文章の規範の示し方) |
| 実現性・例外 | 確認済み | [Q-005](261223-repo-symmetry-discussion.md#q-005-mcp-の-help-の形)、[Q-007](261223-repo-symmetry-discussion.md#q-007-help-に載せる実行時の設定)、[Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法) |
| 受入条件・検証 | 確認済み | [Q-011](261223-repo-symmetry-discussion.md#q-011-文書の自動検査)、[Q-015](261223-repo-symmetry-discussion.md#q-015-受入れの確認方法)、[Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法) |

## 質問一覧

| Q-ID | 論点 | 状態 | 依存・関連 | 反映先の決定 |
| --- | --- | --- | --- | --- |
| [Q-001](261223-repo-symmetry-discussion.md#q-001-2-つの参考-repo-が食い違うときの基準) | 2 つの参考 repo が食い違うときの基準 | 解決済み | Q-018 | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-002](261223-repo-symmetry-discussion.md#q-002-docs-の文書の分け方) | docs の文書の分け方 | 解決済み | Q-001、Q-003 | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-003](261223-repo-symmetry-discussion.md#q-003-readme-に残す内容) | README に残す内容 | 解決済み | Q-002、Q-014 | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-004](261223-repo-symmetry-discussion.md#q-004-登録手順を載せるエージェント) | 登録手順を載せるエージェント | 解決済み | なし | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-005](261223-repo-symmetry-discussion.md#q-005-mcp-の-help-の形) | MCP の help の形 | 解決済み | Q-006、Q-007 | [LADR-003](261223-repo-symmetry-lightadr.md#ladr-003-mcp-とコマンド-ラインの-help) |
| [Q-006](261223-repo-symmetry-discussion.md#q-006-help-のツールの名前) | help のツールの名前 | 解決済み | Q-005 | [LADR-003](261223-repo-symmetry-lightadr.md#ladr-003-mcp-とコマンド-ラインの-help) |
| [Q-007](261223-repo-symmetry-discussion.md#q-007-help-に載せる実行時の設定) | help に載せる実行時の設定 | 解決済み | Q-005 | [LADR-003](261223-repo-symmetry-lightadr.md#ladr-003-mcp-とコマンド-ラインの-help) |
| [Q-008](261223-repo-symmetry-discussion.md#q-008-コマンド-ラインのヘルプ) | コマンド ラインのヘルプ | 解決済み | なし | [LADR-003](261223-repo-symmetry-lightadr.md#ladr-003-mcp-とコマンド-ラインの-help) |
| [Q-009](261223-repo-symmetry-discussion.md#q-009-接続用のスキル) | 接続用のスキル | 解決済み | なし | [LADR-004](261223-repo-symmetry-lightadr.md#ladr-004-スキルと補助ファイル) |
| [Q-010](261223-repo-symmetry-discussion.md#q-010-製品の機能の追加) | 製品の機能の追加 | 解決済み | なし | [LADR-006](261223-repo-symmetry-lightadr.md#ladr-006-製品の機能の追加の見送り) |
| [Q-011](261223-repo-symmetry-discussion.md#q-011-文書の自動検査) | 文書の自動検査 | 解決済み | Q-001、Q-002 | [LADR-005](261223-repo-symmetry-lightadr.md#ladr-005-文書の検査と受入れの確認) |
| [Q-012](261223-repo-symmetry-discussion.md#q-012-補助ファイルの追加) | 補助ファイルの追加 | 解決済み | なし | [LADR-004](261223-repo-symmetry-lightadr.md#ladr-004-スキルと補助ファイル) |
| [Q-013](261223-repo-symmetry-discussion.md#q-013-版番号の形式) | 版番号の形式 | 解決済み | Q-016、Q-017 | [LADR-007](261223-repo-symmetry-lightadr.md#ladr-007-版番号と公開済みリリースの改名) |
| [Q-014](261223-repo-symmetry-discussion.md#q-014-配布する-zip-に入れる文書) | 配布する zip に入れる文書 | 解決済み | Q-003 | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-015](261223-repo-symmetry-discussion.md#q-015-受入れの確認方法) | 受入れの確認方法 | 解決済み | なし | [LADR-005](261223-repo-symmetry-lightadr.md#ladr-005-文書の検査と受入れの確認) |
| [Q-016](261223-repo-symmetry-discussion.md#q-016-公開済みリリースの改名の方法) | 公開済みリリースの改名の方法 | 解決済み | Q-013、Q-017 | [LADR-007](261223-repo-symmetry-lightadr.md#ladr-007-版番号と公開済みリリースの改名) |
| [Q-017](261223-repo-symmetry-discussion.md#q-017-公開済みリリースの新しい版番号) | 公開済みリリースの新しい版番号 | 解決済み | Q-013、Q-016 | [LADR-007](261223-repo-symmetry-lightadr.md#ladr-007-版番号と公開済みリリースの改名) |
| [Q-018](261223-repo-symmetry-discussion.md#q-018-文章の規範の示し方) | 文章の規範の示し方 | 解決済み | Q-001 | [LADR-002](261223-repo-symmetry-lightadr.md#ladr-002-文書の構成と従う規範) |
| [Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ) | 先行 repo へのアドバイザリ | 解決済み | Q-001 | [LADR-008](261223-repo-symmetry-lightadr.md#ladr-008-先行-repo-へのアドバイザリ) |

## 対象成果物と合意版

最終仕様の設計書: `261223-repo-symmetry-design.md`

検討用 Markdown の合意版 (第 1 ゲート): 版 4 (Q-001 から Q-019)

最終仕様の合意版 (第 2 ゲート): 2026-12-23 07:57 JST に承認 (検討用 Markdown の版 4 に基づく最終仕様)

更新予定の成果物: [最終仕様](261223-repo-symmetry-design.md) と作業 WBS のフェーズ 4 に記載

受入条件: [最終仕様](261223-repo-symmetry-design.md#受入条件) の 9 項目

## 経緯

| 日時 (JST) | 出来事 | 内容・参照先 |
| --- | --- | --- |
| 2026-12-23 07:34 | 案件の開始 | 3 つの repo を調査し、全体管理文書、検討用 Markdown (Q-001 から Q-015)、簡易 ADR (LADR-001) を作成 |
| 2026-12-23 07:39 | 回答の受領 | Q-001 から Q-015 のすべてに回答。Q-001、Q-005、Q-010、Q-013 に補足あり |
| 2026-12-23 07:43 | 回答の検証と追加の質問 | 14 件を解決済みとし、LADR-002 から LADR-006 と残課題 BL-001、BL-002 を記録。Q-013 は未解決とし、Q-016 から Q-018 を追加 |
| 2026-12-23 07:47 | 追加の回答の受領 | Q-016 から Q-018 に回答。補足なし |
| 2026-12-23 07:49 | 第 1 ゲートの通過 | 全 18 件を解決済みとし、LADR-002 を補足、LADR-007 を記録。未解決の観点なし |
| 2026-12-23 07:49 | 最終仕様の作成 | [最終仕様](261223-repo-symmetry-design.md) を作成し、第 2 ゲートの承認を依頼 |
| 2026-12-23 07:54 | 作業の追加の指示 | 第 2 ゲートの承認前に、参考 repo へのアドバイザリの追加の指示を受け、前提の合意に戻って反映 ([Q-019](261223-repo-symmetry-discussion.md#q-019-先行-repo-へのアドバイザリ)、[LADR-008](261223-repo-symmetry-lightadr.md#ladr-008-先行-repo-へのアドバイザリ)) |
| 2026-12-23 07:54 | 第 1 ゲートの再通過 | 検討用 Markdown を版 4 に改め、最終仕様にアドバイザリを追加。第 2 ゲートの承認を再度依頼 |
| 2026-12-23 07:57 | 第 2 ゲートの承認 | 最終仕様を承認。作業 4.1 に着手 |
| 2026-12-23 08:12 | リリースの改名の開始 | v20261223.0.0 と v20261223.0.1 を公開。ワークフローの完了を待つ間に、アドバイザリの作成を並行して開始 |
| 2026-12-23 08:15 | 古いリリースの削除 | 新しい 2 つの Release を確認し、v0.1.0 と v0.1.1 の Release とタグを削除 |
| 2026-12-23 08:15 | アドバイザリの作成 | 2 つの参考 repo に 1 件ずつ追加 |
| 2026-12-23 08:15 | 作業の完了 | 受入条件 9 項目に適合。残課題を整理し、第 3 ゲートの承認を依頼 |
| 2026-12-23 08:32 | 非公開の報告機能の有効化 | 利用者の了承を得て、gh api で hyperv-tweezers-mcp の Private vulnerability reporting を有効にし、有効になったことを確認。BL-003 を残課題から除外 |
| 2026-12-23 08:46 | 成果物の承認 | 利用者が成果物を承認し、main へのコミットとプッシュ、CI の確認、リリースを依頼。案件を完了 |

## 反映と検証の記録

### 反映先

Table: 作業と対応箇所

| 作業 | 対応箇所 |
| --- | --- |
| 文書の方針と規範 | `AGENTS.md` |
| MCP の help | `internal/tools/help.go`、`internal/tools/help/` (6 話題)、`internal/tools/tools.go` の instructions |
| コマンド ラインのヘルプ | `cmd/tweezers/main.go`、`cmd/tweezers/credential.go` |
| 文書 | `docs/README.md`、`docs/ja/` と `docs/en/` の各 5 文書、`README.md` |
| スキルと補助ファイル | `.agents/skills/tweezers-connect/SKILL.md`、`SECURITY.md`、`.github/dependabot.yml` |
| 文書の検査 | `internal/doclinks/`、`cmd/tweezers/docsync_test.go`、`internal/tools/help_test.go` |
| 配布する zip | `scripts/release.ps1` |
| リリースの改名 | GitHub Releases の `v20261223.0.0` (`0d79f39`) と `v20261223.0.1` (`ce1a942`) |
| アドバイザリ | `backscratcher-mcp` と `agents-watercooler-mcp` の `docs/prompts/current/261223-repo-symmetry-advisory.md` |

### 受入条件の確認

Table: 受入条件の確認結果

| 条件 | 結果 | 確認方法 |
| --- | --- | --- |
| 1. ファイルと日英の構造 | 適合 | 見出し、表、コード ブロック、箇条書きの数と順序をスクリプトで照合 |
| 2. 検証済みの範囲と制限の維持 | 適合 | 旧 README の 12 行と 7 項目を、日英とも文書と照合。言い換えと節の移動は目視で確認 |
| 3. 検査とビルド | 適合 | `go vet ./...`、`go test ./...`、`make build`、`make worker-test` |
| 4. 標準入出力での接続 | 適合 | ツール 12 個、リソース 6 個、全話題の一致を確認。VM は操作していない |
| 5. ヘルプと終了コード | 適合 | 自動テストと、ビルドした実行ファイルで確認 |
| 6. 配布する zip | 適合 | 一時フォルダーのコピーで `make release` を実行。zip の中の相対リンク 101 件に切れなし |
| 7. 日本語の表記 | 適合 | `text_style_jp.py --dry-run` の指摘 0 件 |
| 8. リリースの改名 | 適合 | ハッシュ値、来歴の証明、版、ファイルの一覧を確認したあとに、古い Release とタグを削除 |
| 9. アドバイザリ | 適合 | 各 1 ファイルだけを追加。`backscratcher-mcp` の文書のリンクの検査が成功 |

文書の検査は、一時的なコピーに誤りを入れ、すべて検出することも確かめました。Claude Code 2.1.355 からは、一時的な設定で登録し、`tweezers_help` を呼び出せました。

### 未完了の項目

- 3 つの repo の main へのコミットとプッシュ、CI の確認、この変更を含むリリースは、承認後の作業として行います。結果は、Git の履歴、GitHub Actions、GitHub Releases で確認できます。
- 残課題は [残課題一覧](261223-repo-symmetry-backlog.md) に整理しています。
