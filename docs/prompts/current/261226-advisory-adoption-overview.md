<!--
生成元: agree-before-implement スキル
文書種別: 全体管理文書 (overview)
最終更新日時: 2026-12-26 20:25:51 JST
最終更新エージェント: claude code / セッション ID: df56df41-802d-4112-bb30-6d51568a626b
稼働 OS: Windows
上流文書: `261226-mcp-advisory-backlog.md`、`261226-mcp-advisory-validation.md`
下流文書: `261226-advisory-adoption-discussion.md`、`261226-advisory-adoption-lightadr.md`、`261226-advisory-adoption-design.md`、`261226-advisory-adoption-backlog.md` (削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。この文書と最新の検討用 Markdown、対象成果物の実態を照合し、作業 WBS の `← **CURRENT**` (並行待機時は `🔁️`) から再開します。
-->

# 261226 アドバイザリの実装可否 全体管理

## 案件の識別

検討 ID: 261226-advisory-adoption

検討用 Markdown の版: 5

状態: 検討中

## 作業 WBS と進捗管理

凡例: ⏸️ 未着手、🔁️ 実施中、🚫 ブロック中、⚠️ 要注意、✅ 完了。現在取り組んでいる末端項目の末尾に `← **CURRENT**` を付けます。3 つのゲートは段階ごとに通過します。段階 2 以降の項目は、着手するときに具体化します。

- ✅ 1. 検討用 Markdown のための情報収集と質問の実施
    - ✅ 1.1. 一次報告、コード、文書、公式の仕様の調査と、指摘の再検証
    - ✅ 1.2. 課題・論点の抽出と確認項目 (Q-001 〜 Q-043) の作成
    - ✅ 1.3. ユーザー回答の受付 (版 1、Q-001 〜 Q-043)
    - ✅ 1.4. 回答検証、簡易 ADR (`lightadr.md`) 反映、WBS 見直し
    - ✅ 1.5. 追加の確認項目 (Q-044 〜 Q-049) の作成
    - ✅ 1.6. ユーザー回答の受付 (版 2、Q-044 〜 Q-049)
    - ✅ 1.7. 回答検証、簡易 ADR 反映、段階に合わせた WBS 見直し
- 🔁️ 2. 段階 1 信頼性 (Q-005 〜 Q-013、Q-032)
    - ✅ 2.1. Windows の VM の名前の受領と、チェックポイントの参照と印の調査 (Q-004)
    - ✅ 2.2. 残懸念の解消確認と合意版の記録 (第 1 ゲート: 自動通過)
    - ✅ 2.3. 最終仕様 (`261226-advisory-adoption-design.md`) の作成と、受入条件の確認
    - ✅ 2.4. 最終仕様の承認の受付 (第 2 ゲート)
    - ✅ 2.5. VM の照合 (`internal/policy`) の修正とテスト
    - ✅ 2.6. 要求の直列化 (`internal/worker`) の修正とテスト
    - ✅ 2.7. チェックポイントの特定と印 (`worker/Manage.cs`、`internal/tools`) の修正とテスト
    - ✅ 2.8. 入力の排他、操作ログ、入力スキーマ (`internal/tools`、`internal/audit`) の修正とテスト
    - ✅ 2.9. 出力の上限と待ち時間 (`internal/guest`、`internal/tools`、`internal/cli`) の修正とテスト
    - ✅ 2.10. help と文書 (日英) への反映
    - ✅ 2.11. 機械的検証 (`make worker-test` を含む) と、Windows の VM での確認
    - ✅ 2.12. 受入条件への適合確認、簡易 ADR の最終確認、残課題一覧の整理
    - ✅ 2.13. 成果物の承認の受付 (第 3 ゲート) とコミット
    - ⏸️ 2.14. リリースの公開 (ユーザーの指示を受けてから行う。ノートの案は作成済み)
- 🔁️ 3. 段階 2 共通の土台 (Q-019、Q-024、Q-033 〜 Q-036、Q-047)
    - ✅ 3.1. 決定と実装の調査、設計のための判断の洗い出し
    - ✅ 3.2. 追加の確認項目 (Q-050 〜 Q-052) の作成
    - ✅ 3.3. ユーザー回答の受付 (版 5、Q-050 〜 Q-052)
    - ✅ 3.4. 回答検証、簡易 ADR 反映、残懸念の解消確認 (第 1 ゲート: 自動通過)
    - ✅ 3.5. 最終仕様への段階 2 の章の追加と、承認の受付 (第 2 ゲート)
    - ✅ 3.6. 許可の細分化 (`internal/policy`、`cmd/tweezers`) の実装とテスト
    - ✅ 3.7. 通信の途中の行 (`worker/`、`internal/worker`) の実装とテスト
    - ✅ 3.8. 長い処理、照会、中止、進捗の通知 (`internal/tools`) の実装とテスト
    - ✅ 3.9. 結果の JSON、注釈、使えないツールを隠すオプションの実装とテスト
    - ✅ 3.10. `tweezers call` の表示と終了コード (`internal/cli`) の実装とテスト
    - ✅ 3.11. help、文書 (日英)、スキルへの反映
    - ✅ 3.12. 機械的検証 (`make worker-test` を含む) と、Windows の VM での確認
    - ✅ 3.13. 受入条件への適合確認、簡易 ADR の最終確認、残課題一覧の整理
    - ✅ 3.14. 成果物の承認の受付 (第 3 ゲート) とコミット
    - ⏸️ 3.15. リリースの公開 (ユーザーの指示を受けてから行う)
- ⏸️ 4. 段階 3 VM の操作 (Q-014 〜 Q-018、Q-020 〜 Q-023、Q-025、Q-026、Q-029、Q-037、Q-048)
    - ⏸️ 4.1. 追加の質問、実機の調査、最終仕様の作成と承認
    - ⏸️ 4.2. 実装、検証、成果物の承認とリリース
- ⏸️ 5. 段階 4 Linux (Q-030、Q-049)
    - ⏸️ 5.1. 追加の質問、実機の調査、最終仕様の作成と承認
    - ⏸️ 5.2. 実装、検証、成果物の承認とリリース
- ⏸️ 6. 段階 5 VM の作成と削除 (Q-038 〜 Q-042、Q-045、Q-046)
    - ⏸️ 6.1. 追加の質問、実機の調査、最終仕様の作成と承認
    - ⏸️ 6.2. 実装、検証、成果物の承認とリリース
- ⏸️ 7. 案件の終了
    - ⏸️ 7.1. 残課題一覧と、対策元の残課題一覧の最終確認

## 対象と参照資料

対象成果物: `cmd/`、`internal/`、`worker/`、help、文書 (日英)。段階ごとの一覧は最終仕様で確定します

今回の対象範囲: 一次報告の BL-001 〜 BL-011 のうち、採用が決まった項目。対象外は [LADR-019](261226-advisory-adoption-lightadr.md#ladr-019-対象外とする機能)

書き込み可能な検討文書: この文書、検討用 Markdown (`discussion.md`)、簡易 ADR (`lightadr.md`)、残課題一覧 (`backlog.md`、必要時・対策元を含む)

参照資料と版:

- tweezers: コミット `f77ef8e`
- 一次報告: [残課題一覧](261226-mcp-advisory-backlog.md)、[検証記録](261226-mcp-advisory-validation.md)
- 公式の仕様: Hyper-V の WMI と PowerShell (Microsoft Learn)、MCP 2025-11-25。各質問からリンク
- 規範: この repo の `AGENTS.md`

## 観点別の確認

| 観点 | 状態 | 根拠・関連 Q |
| --- | --- | --- |
| 目的・利用者 | 確認済み | [LADR-001](261226-advisory-adoption-lightadr.md#ladr-001-案件の目的と進め方) |
| 範囲・境界 | 確認済み | [Q-044](261226-advisory-adoption-discussion.md#q-044-段階の構成) |
| 入力・根拠 | 確認済み | 段階 1 に関わる実機の調査を完了 (「反映と検証の記録」を参照)。段階 2 以降の調査は、各段階で行う |
| 整合性・依存関係 | 確認済み | [Q-045](261226-advisory-adoption-discussion.md#q-045-昇格時の-vm-の作成と削除)、[Q-046](261226-advisory-adoption-discussion.md#q-046-作成した-vm-の片付けの時点)、[Q-048](261226-advisory-adoption-discussion.md#q-048-mcp-の診断ツールが返す範囲)。段階 2 以降に残る判断は「段階ごとに確認する事項」に記載 |
| 実現性・例外 | 確認済み | チェックポイントの特定と印の前提を、実機で確認。段階 2 以降は、各段階で確認する |
| 受入条件・検証 | 確認済み | 段階 1 の受入条件は、最終仕様に記載 |

## 質問一覧

| Q-ID | 論点 | 状態 | 依存・関連 | 反映先の決定 |
| --- | --- | --- | --- | --- |
| [Q-001](261226-advisory-adoption-discussion.md#q-001-実装の進め方) | 実装の進め方 | 解決済み | Q-005、Q-006、Q-012、Q-044 | LADR-002 |
| [Q-002](261226-advisory-adoption-discussion.md#q-002-互換性のない変更の扱い) | 互換性のない変更の扱い | 解決済み | Q-005、Q-011、Q-013、Q-033 | LADR-003 |
| [Q-003](261226-advisory-adoption-discussion.md#q-003-実機の確認に使う-vm) | 実機の確認に使う VM | 解決済み | Q-007、Q-012 | LADR-002 |
| [Q-004](261226-advisory-adoption-discussion.md#q-004-最終仕様の前の実機調査) | 最終仕様の前の実機調査 | 解決済み | Q-003、Q-007、Q-012、Q-015、Q-018、Q-021 | LADR-002 |
| [Q-005](261226-advisory-adoption-discussion.md#q-005-vm-の-id-と名前の照合) | VM の ID と名前の照合 | 解決済み | Q-002、Q-038 | LADR-004 |
| [Q-006](261226-advisory-adoption-discussion.md#q-006-ワーカーへの要求の直列化) | ワーカーへの要求の直列化 | 解決済み | なし | LADR-005 |
| [Q-007](261226-advisory-adoption-discussion.md#q-007-作成したチェックポイントの特定) | 作成したチェックポイントの特定 | 解決済み | Q-004、Q-012 | LADR-006 |
| [Q-008](261226-advisory-adoption-discussion.md#q-008-入力から画面取得までの排他) | 入力から画面取得までの排他 | 解決済み | Q-006 | LADR-007 |
| [Q-009](261226-advisory-adoption-discussion.md#q-009-操作ログへの失敗の記録) | 操作ログへの失敗の記録 | 解決済み | なし | LADR-008 |
| [Q-010](261226-advisory-adoption-discussion.md#q-010-vm_exec-の出力の上限) | vm_exec の出力の上限 | 解決済み | なし | LADR-009 |
| [Q-011](261226-advisory-adoption-discussion.md#q-011-待ち時間の-0-の扱い) | 待ち時間の 0 の扱い | 解決済み | Q-032 | LADR-009 |
| [Q-012](261226-advisory-adoption-discussion.md#q-012-チェックポイントの所有の印) | チェックポイントの所有の印 | 解決済み | Q-004、Q-007、Q-013、Q-039 | LADR-006 |
| [Q-013](261226-advisory-adoption-discussion.md#q-013-既存のチェックポイントの印の扱い) | 既存のチェックポイントの印の扱い | 解決済み | Q-002、Q-004、Q-012 | LADR-006 |
| [Q-014](261226-advisory-adoption-discussion.md#q-014-ファイル転送の方向) | ファイル転送の方向 | 解決済み | Q-015、Q-016 | LADR-010 |
| [Q-015](261226-advisory-adoption-discussion.md#q-015-ファイル転送の方式) | ファイル転送の方式 | 解決済み | Q-004、Q-014 | LADR-010 |
| [Q-016](261226-advisory-adoption-discussion.md#q-016-昇格時のファイル転送) | 昇格時のファイル転送 | 解決済み | Q-014、Q-045 | LADR-010 |
| [Q-017](261226-advisory-adoption-discussion.md#q-017-vm-の詳細情報) | VM の詳細情報 | 解決済み | Q-018、Q-037、Q-038 | LADR-011 |
| [Q-018](261226-advisory-adoption-discussion.md#q-018-状態の待機) | 状態の待機 | 解決済み | Q-004、Q-006、Q-020、Q-047 | LADR-011 |
| [Q-019](261226-advisory-adoption-discussion.md#q-019-許可の細分化) | 許可の細分化 | 解決済み | なし | LADR-012 |
| [Q-020](261226-advisory-adoption-discussion.md#q-020-画面の変化の待機) | 画面の変化の待機 | 解決済み | Q-006、Q-018 | LADR-013 |
| [Q-021](261226-advisory-adoption-discussion.md#q-021-マウスのドラッグ) | マウスのドラッグ | 解決済み | Q-004、Q-006 | LADR-013 |
| [Q-022](261226-advisory-adoption-discussion.md#q-022-iso-の接続) | ISO の接続 | 解決済み | Q-014、Q-015、Q-038 | LADR-014 |
| [Q-023](261226-advisory-adoption-discussion.md#q-023-電源操作の追加) | 電源操作の追加 | 解決済み | Q-019 | LADR-014 |
| [Q-024](261226-advisory-adoption-discussion.md#q-024-長い処理の状態の照会) | 長い処理の状態の照会 | 解決済み | Q-006、Q-036、Q-047 | LADR-015 |
| [Q-025](261226-advisory-adoption-discussion.md#q-025-cpu-とメモリの変更) | CPU とメモリの変更 | 解決済み | Q-038 | LADR-014 |
| [Q-026](261226-advisory-adoption-discussion.md#q-026-ネットワークの接続と切断) | ネットワークの接続と切断 | 解決済み | なし | LADR-014 |
| [Q-027](261226-advisory-adoption-discussion.md#q-027-vm-の複製) | VM の複製 | 解決済み | Q-038 | LADR-019 |
| [Q-028](261226-advisory-adoption-discussion.md#q-028-vm-のエクスポートとインポート) | VM のエクスポートとインポート | 解決済み | なし | LADR-019 |
| [Q-029](261226-advisory-adoption-discussion.md#q-029-画面の部分取得と縮小) | 画面の部分取得と縮小 | 解決済み | Q-020 | LADR-013 |
| [Q-030](261226-advisory-adoption-discussion.md#q-030-linux-ゲストでのコマンド実行) | Linux ゲストでのコマンド実行 | 解決済み | Q-049 | LADR-016 |
| [Q-031](261226-advisory-adoption-discussion.md#q-031-リモート-ホストの管理) | リモート ホストの管理 | 解決済み | なし | LADR-019 |
| [Q-032](261226-advisory-adoption-discussion.md#q-032-入力スキーマの制約) | 入力スキーマの制約 | 解決済み | Q-011 | LADR-017 |
| [Q-033](261226-advisory-adoption-discussion.md#q-033-構造化した結果) | 構造化した結果 | 解決済み | Q-002、Q-020 | LADR-017 |
| [Q-034](261226-advisory-adoption-discussion.md#q-034-使えないツールの非表示) | 使えないツールの非表示 | 解決済み | なし | LADR-017 |
| [Q-035](261226-advisory-adoption-discussion.md#q-035-openworldhint-の見直し) | openWorldHint の見直し | 解決済み | なし | LADR-017 |
| [Q-036](261226-advisory-adoption-discussion.md#q-036-進捗通知) | 進捗通知 | 解決済み | Q-006、Q-024 | LADR-005 |
| [Q-037](261226-advisory-adoption-discussion.md#q-037-診断コマンド) | 診断コマンド | 解決済み | Q-017、Q-048 | LADR-020 |
| [Q-038](261226-advisory-adoption-discussion.md#q-038-vm-の作成と削除の範囲) | VM の作成と削除の範囲 | 解決済み | Q-001、Q-005、Q-039、Q-040、Q-041、Q-042 | LADR-018 |
| [Q-039](261226-advisory-adoption-discussion.md#q-039-作成した-vm-の所有の記録) | 作成した VM の所有の記録 | 解決済み | Q-012、Q-038 | LADR-018 |
| [Q-040](261226-advisory-adoption-discussion.md#q-040-作成した-vm-に許す操作) | 作成した VM に許す操作 | 解決済み | Q-038、Q-039、Q-046 | LADR-018 |
| [Q-041](261226-advisory-adoption-discussion.md#q-041-作成した-vm-のディスクの削除) | 作成した VM のディスクの削除 | 解決済み | Q-016、Q-038、Q-045、Q-046 | LADR-018 |
| [Q-042](261226-advisory-adoption-discussion.md#q-042-作成した-vm-のゲストのアカウント) | 作成した VM のゲストのアカウント | 解決済み | Q-014、Q-038 | LADR-018 |
| [Q-043](261226-advisory-adoption-discussion.md#q-043-一次報告が保留とした機能) | 一次報告が保留とした機能 | 解決済み | なし | LADR-019 |
| [Q-044](261226-advisory-adoption-discussion.md#q-044-段階の構成) | 段階の構成 | 解決済み | Q-001、Q-002 | LADR-002 |
| [Q-045](261226-advisory-adoption-discussion.md#q-045-昇格時の-vm-の作成と削除) | 昇格時の VM の作成と削除 | 解決済み | Q-016、Q-041 | LADR-018 |
| [Q-046](261226-advisory-adoption-discussion.md#q-046-作成した-vm-の片付けの時点) | 作成した VM の片付けの時点 | 解決済み | Q-040、Q-041、Q-045 | LADR-018 |
| [Q-047](261226-advisory-adoption-discussion.md#q-047-長い処理の返し方) | 長い処理の返し方 | 解決済み | Q-006、Q-018、Q-024、Q-036 | LADR-015 |
| [Q-048](261226-advisory-adoption-discussion.md#q-048-mcp-の診断ツールが返す範囲) | MCP の診断ツールが返す範囲 | 解決済み | Q-017、Q-037 | LADR-020 |
| [Q-049](261226-advisory-adoption-discussion.md#q-049-linux-ゲストへの-ssh-の経路) | Linux ゲストへの SSH の経路 | 解決済み | Q-003、Q-004、Q-030 | LADR-016 |
| [Q-050](261226-advisory-adoption-discussion.md#q-050-画像を返すツールの-json-の置き場所) | 画像を返すツールの JSON の置き場所 | 解決済み | Q-033 | LADR-017 |
| [Q-051](261226-advisory-adoption-discussion.md#q-051-シェルでの長い処理の待ち方) | シェルでの長い処理の待ち方 | 解決済み | Q-033、Q-047 | LADR-015 |
| [Q-052](261226-advisory-adoption-discussion.md#q-052-番号を返した後の-vm_exec-の中止) | 番号を返した後の vm_exec の中止 | 解決済み | Q-024、Q-047 | LADR-015 |

## 段階ごとに確認する事項

採用は決まったものの、設計のための判断が残る事項です。該当する段階の最終仕様を作る前に、質問を追加します。

- 段階 3: 接続済みの ISO の扱いと、CPU とメモリを元の値に戻す方法
- 段階 4: Linux の SSH の認証、ホスト鍵の確認、ファイル転送の要否
- 段階 5: VM の作成でのディスクの方式 (差分か複製か)、台数と資源の上限の既定値、ISO から作った VM のアカウント

## 対象成果物と合意版

最終仕様の設計書: `261226-advisory-adoption-design.md` (段階ごとに加筆し、承認を受けます)

検討用 Markdown の合意版 (第 1 ゲート): 段階 1 は版 4、段階 2 は版 5。段階 3 以降は未確定

最終仕様の合意版 (第 2 ゲート): 段階 1 と段階 2 は 2026-12-26 に承認

更新予定の成果物: 段階 1 は `internal/policy`、`internal/worker`、`internal/tools`、`internal/audit`、`internal/guest`、`internal/cli`、`worker/Manage.cs`、help、`README.md`、`docs/ja/`、`docs/en/`。段階 2 は、これに `cmd/tweezers`、`internal/session`、`worker/`、`.agents/skills/` を加えたもの

受入条件: 段階 1 は [最終仕様の受入条件](261226-advisory-adoption-design.md#受入条件)。段階 2 は [段階 2 の受入条件](261226-advisory-adoption-design.md#段階-2-の受入条件)

## 経緯

| 日時 (JST) | 出来事 | 内容・参照先 |
| --- | --- | --- |
| 2026-12-26 17:19 | 案件の開始 | ユーザーの指示により、一次報告の指摘を再検証し、全体管理文書、検討用 Markdown (Q-001 〜 Q-043)、簡易 ADR を作成。対策元の残課題を「検討中」に変更 |
| 2026-12-26 17:50 | 回答の受領 | 検討用 Markdown の版 1 の全 43 問に回答。検証を開始 |
| 2026-12-26 17:53 | 回答の検証 | 41 問を解決済みとし、簡易 ADR に反映。Q-037 と Q-041 は未解決。Q-044 〜 Q-049 を追加し、WBS を見直し。回答日時は、回答を保存したファイルの更新時刻を使用 |
| 2026-12-26 17:53 | 記録の訂正 | 対策元の残課題一覧に追記した継続案件の説明が、1 つずれた課題に入っていたため、全 11 件を書き直し |
| 2026-12-26 18:16 | 回答の検証 | Q-044 〜 Q-049 と、未解決だった Q-037、Q-041 を解決済みとし、簡易 ADR に反映。WBS を 5 段階に組み替え |
| 2026-12-26 18:18 | 実機の調査 | テスト用の VM の指定を受け、停止中の VM でチェックポイントの参照と印を調査。作成した 3 件を削除し、開始時点と同じ状態に戻ったことを照合 |
| 2026-12-26 18:20 | 第 1 ゲートの通過 (段階 1) | 段階 1 に関わる質問の解決と、簡易 ADR との一致を確認。最終仕様の作成を開始 |
| 2026-12-26 18:20 | 最終仕様の提示 (段階 1) | 段階 1 の最終仕様を作成し、承認を依頼 |
| 2026-12-26 18:38 | 第 2 ゲートの通過 (段階 1) | ユーザーが段階 1 の最終仕様を承認。実装を開始 |
| 2026-12-26 18:49 | コードと文書の変更の完了 (段階 1) | 2.5〜2.10 のコード、テスト、help、日英の文書を変更。`credential delete` の照合が独自の処理だったため、`internal/policy` の規則に統一 |
| 2026-12-26 18:53 | 機械的検証と実機での確認 (段階 1) | `go vet`、`go test`、`make build worker-test`、Windows のテスト用の VM での確認が成功。VM は開始時点と同じ状態に戻した |
| 2026-12-26 18:54 | 受入条件への適合の確認 (段階 1) | 全 13 条件に適合。簡易 ADR は、段階 1 の決定と実装が一致し、変更なし。対策元の BL-001〜008 を「対応済み」に変更。作業中に見つかった 3 件を残課題一覧に記録。成果物の承認を依頼 |
| 2026-12-26 19:07 | 第 3 ゲートの通過 (段階 1) | ユーザーが段階 1 の成果物を承認し、手元の `main` へのコミットを指示。プッシュとリリースは、別の指示を待つ |
| 2026-12-26 19:15 | プッシュと CI (段階 1) | ユーザーの指示により、コミット `394aae1` を `main` にプッシュ。CI が成功。リリース ノートの案を作成し、公開の承認を依頼 |
| 2026-12-26 19:19 | 段階 2 への着手 | ユーザーの指示により、段階 1 のリリースを保留したまま段階 2 に着手 |
| 2026-12-26 19:23 | 質問の追加 (段階 2) | Q-033 の決定どおりでは Codex に画像が届かないことを、公開コードで確認。Q-050 〜 Q-052 を追加し、WBS を見直し |
| 2026-12-26 19:31 | 回答の受領 (段階 2) | Q-050 〜 Q-052 に回答。検証を開始 |
| 2026-12-26 19:32 | 第 1 ゲートの通過 (段階 2) | Q-050 〜 Q-052 を解決済みとし、簡易 ADR に反映。Hyper-V の処理の割合をテスト用の VM で調べ、途中の値が粗いことを確認。調査の後、VM は開始時点の状態と一致 |
| 2026-12-26 19:32 | 最終仕様の提示 (段階 2) | 段階 2 の章を最終仕様に加え、承認を依頼 |
| 2026-12-26 19:36 | 第 2 ゲートの通過 (段階 2) | ユーザーが段階 2 の最終仕様を承認。実装に着手 |
| 2026-12-26 19:54 | 段階 2 の機械的検証と MCP での実機確認 | `go vet`、すべての Go のテスト、`make worker-test` (12 項目) に成功した。テスト用の VM では、65 秒のスクリプトの番号と結果、順番待ち、中止後にゲストで動いていないこと、一部だけを許可した設定での拒否、ツールを隠すオプションを確認した。割合の通知は、停止中の VM の作成 (数秒以内) では届かず、メモリを 4 GB 埋めた稼働中の VM の作成 (6.9 秒) で `running in Hyper-V: 79%` が届いた。VM は開始時の状態に戻した。割合が細かく変わる場合もあるため、「粗く変わる」という説明を直した。残りは `tweezers call` での確認で、セッションの開始を利用者に依頼する |
| 2026-12-26 20:08 | `tweezers call` での実機確認 (段階 2) | 利用者が開始したセッションで、番号と終了コード 3、まだない値を選んだ `--field`、`vm_operation_status` での結果、画像を返すツールの `--field` を確認した。VM は開始時の状態に戻した。`vm_operation_status` の `vm` が、ID で指定した場合に ID のまま返っていたため、最終仕様のとおり VM の名前を返すように直し、テスト (`TestStatusNamesTheVM`) を加えた |
| 2026-12-26 20:09 | 受入条件への適合の確認 (段階 2) | 全 16 条件に適合。簡易 ADR の決定と実装は一致し、変更なし。残課題に BL-004 (競合を検出するテスト) を追加。対策元の BL-010 に、段階 2 で対策した項目を記載。成果物の承認を依頼 |
| 2026-12-26 20:25 | 第 3 ゲートの通過 (段階 2) | ユーザーが段階 2 の成果物を承認。手元の `main` にコミットする。プッシュとリリースは、別の指示を待つ |

## 反映と検証の記録

段階 2 は、対象成果物への反映と検証を終え、成果物の承認を受けました。

Table: 段階 2 の受入条件への適合

| 条件 | 状態 | 方法と結果 |
| --- | --- | --- |
| 選んだ操作だけの許可、値の書き方、`register` での再現 | 検証済 | `internal/policy` の `TestActions`、`cmd/tweezers` の `TestRegisterActions` |
| `permitted` が `vm_list` と `session status` で同じ形になる | 検証済 | 同じ型 (`policy.Permitted`) を使う。自動テストと実機 |
| 期限を超えた処理の番号と、照会での同じ結果とエラー | 検証済 | `internal/tools` の `TestLongOperations` (5 ツールの成功と失敗)、`TestStatusNamesTheVM` |
| 接続が切れた後も続き、別の接続から読める | 検証済 | `TestOperationOutlivesTheConnection`、`internal/cli` の `TestUnfinishedOperation` |
| 結果の期限と件数、終わっていない処理の件数の上限 | 検証済 | `TestOperationLimits` (期限はテスト用に短縮) |
| `vm_exec` の中止と、中止できない場合の拒否 | 検証済 | `TestCancelOperation`、`TestCancelNeedsPermission`、`TestCanceledCallEndsTheScript` |
| 番号を返した後の失敗が同じ `call` で残り、スクリプトと出力は残らない | 検証済 | `TestLongOperations` と実機の操作ログ |
| 進捗の通知が、求めた場合だけ届き、値が増える | 検証済 | `TestProgressNotifications` と実機 |
| 途中の行を受け取っても、要求と応答の対応が崩れない | 検証済 | `internal/worker` の `TestProgress` |
| 画像を返すツールに `structuredContent` がなく、JSON の文と画像がある | 検証済 | `TestScreenshot` と入力ツールの既存のテスト |
| `tweezers call` の表示、画像の保存、`--field`、終了コード 3 | 検証済 | `internal/cli` の `TestResults`、`TestUnfinishedOperation` と実機 |
| `--hide-disabled-tools` | 検証済 | `TestHideDisabledTools` (6 通り) と実機 |
| 文書と help、既存のテスト、`go vet ./...`、`make worker-test` | 検証済 | すべて成功。ビルドは作業ツリーの複製で実行 |
| 60 秒以上かかるスクリプトの結果と、中止 | 検証済 | 実機。結果は MCP と `tweezers call` の両方、中止は MCP で確認。中止の後、ゲストのファイルへの追記が止まった |
| チェックポイントの操作での割合の通知 | 検証済 | 実機。作成が 6.9[秒] かかる条件で `running in Hyper-V: 79%`。5[秒] 以内に終わる操作では、通知の前に結果が返る |
| 一部だけを許可した設定での拒否 | 検証済 | 実機。`turn_off` と、チェックポイントの作成、適用、削除 |

実機では、作ったチェックポイントを最後に適用して削除し、VM の状態、メモ、既存のチェックポイントが開始時点と一致することを毎回確かめました。Codex と Claude Code での画像の表示と、データの競合の検出 (`go test -race`。C コンパイラがないため) は未検証です。
段階 1 は、対象成果物への反映と検証を終え、成果物の承認を受けました。

Table: 段階 1 の受入条件への適合

| 条件 | 状態 | 方法と結果 |
| --- | --- | --- |
| ID を名前に持つ別の VM が、一覧にも操作にも現れない | 検証済 | `internal/policy` の `TestNameThatIsAnID` |
| 上限の 6 割の時間がかかる要求が重なっても、すべて成功する | 検証済 | `internal/worker` の `TestOneAtATime` (3 件) |
| 送った後に取り消した要求が期限を超えると、ワーカーが止まり、次の要求が成功する | 検証済 | `TestCancelHang` |
| 応答しないワーカーが、期限で止まる | 検証済 | `TestRestart` (疑似ワーカーの `hang` を修正) |
| 並行した入力と画面取得の組が混ざらない | 検証済 | `internal/tools` の `TestInputAndScreenStayTogether` (100 回)。排他を外した複製では 1 回目で失敗 |
| 失敗と拒否が、`call` と `error` を持つ行で残る | 検証済 | `TestFailuresAreRecorded`、`TestInvalidArguments` と実機 |
| 引数に入れた目印が、エラーと操作ログに現れない | 検証済 | `TestInvalidArguments` (24 通り)、`TestErrorOfTheSDK`、`internal/cli` の既存のテスト |
| `timeout_seconds` の範囲 | 検証済 | `TestInvalidArguments`、`TestTimeout`、`internal/cli` の `TestResults` と実機 |
| 3000 件のエラーが 60 秒以内に終わり、`truncated` が `true` になる | 検証済 | `internal/guest` の `TestLimit` と実機 (3.0[秒]) |
| 既存のテスト、`go vet ./...`、`make worker-test` | 検証済 | 作業ツリーの複製で `make build worker-test` が成功。repo の `dist/` は、利用中の実行ファイルがあるため使わない |
| 作成したチェックポイントの名前と印、元のメモ、削除 | 検証済 | 実機 (停止中の VM)。メモは 1 つの要素に改行で保存される |
| 印のないものと、以前の版の印だけのものの削除を断る | 検証済 | 実機。別の ID の印と、ID の後に文字が続く印も確認 |
| 実際のゲストで、上限を超える出力とエラーを正しく返す | 検証済 | 実機。200000 行の出力とエラー 3000 件。アカウントは登録済みのものを使用 |

実機では、最初に作ったチェックポイントを最後に適用して削除し、VM の状態、メモ、既存のチェックポイントが開始時点と一致することを確かめました。チェックポイントの作成の競合は、最終仕様のとおり再現を試みていません。特定の規則を、ワーカーの自己診断で確かめました。

検討のための再検証は、コミット `f77ef8e` を一時フォルダーに複製して行いました。Windows、Go 1.27.5 を使い、Hyper-V の VM は操作していません。追加のテストと試作は、この repo に入れていません。

Table: 再検証の結果

| 対象 | 状態 | 方法と結果 |
| --- | --- | --- |
| BL-001、BL-002、BL-005、BL-007 | 検証済 | 追加のテストで再現 |
| BL-004 | 検証済 | 疑似ワーカーに 2 つの入力を同時に送信。VM の一覧取得に 20[ミリ秒] 以上かかる条件では 100 回すべてで割り込みが起き、即時に終わる条件では 0 回。実機では未測定 |
| BL-006 | 検証済 | ホストの別プロセスをゲストの代わりにして、メモリと時間を測定。実際のゲストでは未測定 |
| BL-003 | 未検証 | 競合は実機で再現していない。コードと公式の仕様との照合まで |
| BL-003 の対策の前提 | 検証済 | 実機 (停止中の VM、作成 3 回)。非同期で終わり、`ResultingSnapshot` は空。ジョブに関連付けられた `Msvm_VirtualSystemSettingData` が、作成前後の ID の差と 3 回とも一致 |
| BL-008 の仮説 (適用で印が写る) | 検証済 | 実機 (停止中の VM)。印を付けたチェックポイントを適用しても、VM のメモと、その後に作ったチェックポイントのメモには写らない。仮説は誤り |
| BL-002 と BL-006 の対策 | 検証済 | 複製の中の試作が、関係する既存のテスト (BL-002 は `hang` の疑似ワーカーを修正したもの) と追加のテストに成功 |
| BL-009、BL-011 の新しい機能 | 未検証 | 公式の仕様と既存のコードとの照合まで |
| BL-010 の入力スキーマ、構造化した結果、進捗通知 | 検証済 | 使っている SDK と `tweezers call` での動作を追加のテストで確認 |
| 既存のテスト | 検証済 | 複製で `go vet ./...` と `go test ./...` が成功。`internal/guest` の `TestLock` は、試作の側でだけ実行 |
| 発行後のワーカー (`make worker-test`) | 未検証 | `worker/` を変えていないため未実施 |
