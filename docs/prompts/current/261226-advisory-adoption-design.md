<!--
生成元: agree-before-implement スキル
文書種別: 最終仕様 (design)
最終更新日時: 2026-12-26 19:32:43 JST
最終更新エージェント: claude code / セッション ID: df56df41-802d-4112-bb30-6d51568a626b
稼働 OS: Windows
上流文書: `261226-advisory-adoption-overview.md`、`261226-advisory-adoption-discussion.md`、`261226-advisory-adoption-lightadr.md` (削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。上流の `overview.md` がある場合はそこから進行位置を確認し、なければ単体の最終仕様として扱います。
-->

# 261226 アドバイザリの実装可否 最終仕様

## 位置付け

`tweezers` の改善を 5 段階 (信頼性、共通の土台、VM の操作、Linux、VM の作成と削除) に分けて行います。この版は、段階 1 (信頼性) と段階 2 (共通の土台) の仕様です。段階 2 の内容は「段階 2 の仕様」にまとめ、それ以外の章は段階 1 の仕様です。段階 3 以降は、着手するときに章を加え、改めて承認を受けます。

過去の版との互換性は保ちません。動作の変更は、リリース ノートの先頭に書きます。

## 段階 1 の対象

Table: 段階 1 で変えること

| 項目 | 現在の問題 | 変更後 |
| --- | --- | --- |
| VM の照合 | 許可した ID を名前に持つ別の VM も許可される | ID の形の値は、ID としてだけ照合する |
| ワーカーへの要求 | 順番を待つ要求の時間切れで、実行中の処理ごとワーカーが止まる | 1 件ずつ送り、送ってから時間を計る |
| チェックポイントの作成 | 直後に作られた別のチェックポイントと取り違える | Hyper-V が返す関連から特定する |
| チェックポイントの印 | 固定のメモだけで自分のものと判定する | 印に、チェックポイント自身の ID を含める |
| 入力と画面取得 | 間に別の入力が入る | VM ごとに 1 組ずつ行う |
| 操作ログ | 画面取得の失敗と、引数の誤りによる拒否が残らない | どちらも残し、呼び出しの番号を付ける |
| `vm_exec` の出力 | すべてためてから切るため、メモリと時間を使う | 受け取った時点で上限までにする |
| 引数の確認 | 値を引用したエラーを返す。範囲が定義に書かれていない | 値を引用しない。選択肢と範囲を定義に書く |

次は対象外です。ツールの追加、結果の形の変更、ワーカーとの通信の形式の変更は行いません。

## VM の照合

対象は `internal/policy/policy.go` です。

- `--allow-vm` の値が、ハイフンで区切った 36 文字の GUID の形 (8-4-4-4-12 桁の 16 進数) なら、VM の ID とだけ比べます。それ以外の値は、VM の名前とだけ比べます。大文字と小文字は区別しません。
- ツールの引数 `vm` と `tweezers credential` の VM の指定にも、同じ規則を使います。
- GUID の形の名前を持つ VM は、名前では指定できません。ID で指定します。

## ワーカーへの要求の順序

対象は `internal/worker/client.go` です。画面と入力のワーカー、電源とチェックポイントのワーカーのそれぞれに適用します。

- 要求は 1 件ずつ送ります。前の要求の応答を受け取るまで、次の要求を送りません。
- 応答の期限は、要求を送ってから計ります。順番を待つ時間には上限を設けません。
- 順番を待っている間に取り消された呼び出しは、要求を送らずに終わります。
- 送った後に取り消された呼び出しは、すぐに戻ります。要求の監視は続け、応答か期限のどちらかまで、次の要求を待たせます。
- 期限を超えた場合は、これまでどおりワーカーを止め、次の要求で起動し直します。

```mermaid
sequenceDiagram
    participant A as 呼び出し A
    participant B as 呼び出し B
    participant C as client.go
    participant W as ワーカー
    A->>C: 要求 A
    C->>W: 要求 A (期限の計測を開始)
    B->>C: 要求 B
    Note over C: B は順番を待つ (期限は計らない)
    W-->>C: 応答 A
    C-->>A: 応答 A
    C->>W: 要求 B (期限の計測を開始)
    W-->>C: 応答 B
    C-->>B: 応答 B
```

Figure: 2 つの呼び出しが重なったときの順序

テスト用の疑似ワーカーの `hang` は、Go のデッドロック検出で終了しないように直します。現在は、期限を超えた場合の処理を通っていません。

## チェックポイントの作成と所有の印

対象は `worker/Manage.cs` です。

### 作成したチェックポイントの特定

1. 作成の前に、その VM のチェックポイントの ID を控えます。
2. `CreateSnapshot` のジョブが終わったら、ジョブに関連付けられた対象 (`Msvm_AffectedJobElement`) から、その VM のチェックポイントを取り出します。ジョブを使わずに終わった場合は、`ResultingSnapshot` を使います。
3. 取り出せない場合は、作成の前後の ID の差で特定します。
4. 1 つに決まらない場合は、名前もメモも変えずにエラーを返します。

> [!NOTE]
> 停止中の VM での調査では、作成は非同期で終わり、`ResultingSnapshot` は空でした。ジョブに関連付けられた対象からは、3 回とも正しいチェックポイントを得られました。

作成後の失敗は、「チェックポイントは作成済み」と分かるエラーで返します。作成したものを特定できている場合は、その ID を含めます。エラーには、作成を繰り返さないことと、不要なら利用者が Hyper-V マネージャーで削除することを書きます。

### 所有の印

- 印は `Created by tweezers <チェックポイント自身の ID>` です。ID は小文字で書きます。
- 元のメモがある場合は残し、最後の行に印を加えます。
- メモに印の行があり、ID がそのチェックポイントの ID と一致する場合だけ、`own` を `true` にします。
- 以前の版の印 (`Created by tweezers` だけの行) は、自分のものとみなしません。削除を求められた場合のエラーに、以前の版で作ったものは Hyper-V マネージャーで削除することを加えます。

> [!NOTE]
> 印を付けたチェックポイントを適用しても、印は VM のメモや、その後のチェックポイントには写りません (停止中の VM で確認)。ID を含めるのは、利用者がメモを複製した場合に備えるためです。意図した書き換えは防げません。

## 入力と画面取得の排他

対象は `internal/tools/tools.go` と `internal/guest/lock.go` です。

- `vm_type`、`vm_key`、`vm_mouse` は、入力を送る前から、その後の画面を取得するまで、VM ごとの順番を保持します。
- 順番は、`vm_exec` と同じ仕組み (同じユーザーのプロセスで共有する名前付きミューテックス) で決めます。`lock.go` を独立したパッケージに移し、用途ごとに別の名前を使います。
- `vm_exec`、`vm_screenshot`、電源とチェックポイントの操作は、この順番を待ちません。
- 許可と引数は、順番を待つ前に確かめて記録します。待っている間に取り消された場合は、入力を送らず、`error` の行を加えます。

次による画面の変化は防げません。人の操作、ゲストの中の動作、別のユーザーの `tweezers` です。これを文書の制限に書きます。

## 操作ログ

対象は `internal/audit` と `internal/tools` です。

- すべての行に `call` を加えます。同じ呼び出しの行は、同じ値になります。値は、プロセスごとの乱数 (16 進数 8 桁) と連番を `-` でつないだものです。
- `vm_screenshot` で画面を取得できなかった場合は、`error` の行を加えます。
- 入力を送った後に画面を取得できなかった場合も、`error` の行を加えます。内容は `the input was sent, but the screen could not be read: ...` です。呼び出し元への結果は、これまでどおり「入力は送信済み」と伝え、エラーにはしません。この行を書けない場合も同じです。
- 引数が定義に合わないために断った呼び出しも、1 行記録します。`detail` は `invalid arguments` とし、`error` には値を含まない理由を書きます。`vm` は、文字列で渡された場合だけ書きます。

```json
{"time":"2026-12-26T09:15:02.1234567+09:00","call":"7f3a91c2-12","tool":"vm_key","vm":"my-test-vm","vm_id":"0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0","detail":"enter"}
{"time":"2026-12-26T09:15:03.7654321+09:00","call":"7f3a91c2-12","tool":"vm_key","vm":"my-test-vm","vm_id":"0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0","detail":"enter","error":"the input was sent, but the screen could not be read: the VM is not running"}
```

CodeBlock: 入力の後に画面を取得できなかった場合の記録

## 引数の確認

対象は `internal/tools` と `internal/cli/args.go` です。

### 値を引用しないエラー

- MCP の SDK より先に、`tweezers` が引数を入力の定義と照合します。合わない場合は、ツールを実行せず、引数の名前と求める形だけを書いたエラーを返します。
- 引数の値と、知らない引数の名前は、エラーにも操作ログにも書きません。
- `tweezers call` も同じ処理を使います。現在 `args.go` にある確認を、共通の処理に移します。
- SDK が返す照合のエラーが残った場合に備え、値を含まない文に置き換えます。

```text
timeout_seconds must be an integer from 1 to 600
action must be one of: start, shutdown, restart, turn_off
unknown argument; the tool takes: script, timeout_seconds, vm
```

CodeBlock: エラーの例

### 入力の定義に加える制約

Table: 加える制約

| ツール | 引数 | 制約 |
| --- | --- | --- |
| `vm_type`、`vm_key` | `layout` | `us`、`jp` |
| `vm_mouse` | `action` | `move`、`click`、`double_click`、`right_click`、`scroll` |
| `vm_mouse` | `x`、`y` | 0 以上 |
| `vm_mouse` | `scroll` | -50 〜 50 |
| `vm_power` | `action` | `start`、`shutdown`、`restart`、`turn_off` |
| `vm_checkpoint_create` | `name` | 1 〜 100 文字 |
| `vm_exec` | `timeout_seconds` | 1 〜 600 |
| `tweezers_help` | `topic` | help の話題 |

- 値は、コードの定数から作ります。
- `text`、`script`、`key` には制約を書きません。長さや形の誤りは、これまでどおりツールの中で確かめます。
- ツールの中の確認は残します。

### 待ち時間の 0

`timeout_seconds` を省略した場合だけ、既定の 60 秒を使います。0 を明示した場合は、範囲外としてエラーにします。入力の定義の型は「整数」のままとし、`tweezers call vm_exec ... timeout_seconds=30` を今と同じように使えるようにします。

## vm_exec の出力

対象は `internal/guest/exec.ps1` です。

- 標準出力とエラーは、それぞれ上限 (50,000 文字) に達するまで保存し、超えた分は読み捨てます。スクリプトは最後まで実行します。
- 上限を超えた後のエラーは、文字列に整形しません。
- 返す内容、`truncated`、`failed`、`exit_code` の意味は変えません。

## 文書と help への反映

日本語版を先に直し、同じコミットで英語版に反映します。

Table: 反映先

| 文書 | 内容 |
| --- | --- |
| `docs/ja/reference.md` | `--allow-vm` の照合、操作ログの `call`、失敗と拒否の記録、`credential` の VM の指定 |
| `docs/ja/tools.md` | VM の指定、入力の順番、チェックポイントの印、待ち時間、検証済みの範囲、制限 |
| `docs/ja/operations.md` | ID での指定、以前の版で作ったチェックポイントの片付け |
| `docs/ja/development.md` | 引数の確認の手順、入力の定義の制約の書き方、テストの内容 |
| `README.md` | `--allow-vm` の説明 (英語と日本語) |
| `internal/tools/help/` | `policy`、`input`、`power`、`exec` のうち、変わる内容 |

次の設計の理由は、コードのコメントに残します。期限を送信後から計る理由、取り消した要求を監視し続ける理由、ジョブの関連から特定する理由、SDK より先に引数を確かめる理由です。

## 受入条件

Table: 受入条件と確認の方法

| 条件 | 方法 |
| --- | --- |
| 許可した ID を名前に持つ別の VM が、一覧にも操作にも現れない | 自動テスト |
| 上限の 6 割の時間がかかる要求を 2 件同時に送っても、両方が成功し、ワーカーが止まらない | 自動テスト |
| 送った後に取り消した要求が期限を超えると、ワーカーが止まり、次の要求が成功する | 自動テスト |
| 応答しないワーカーが、期限で止まる | 自動テスト |
| 並行した 2 つの入力で、入力と画面取得の組が混ざらない。VM の一覧取得に時間がかかる疑似ワーカーで 100 回確かめる | 自動テスト |
| 画面取得の失敗と、引数の誤りによる拒否が、`call` と `error` を持つ行で残る | 自動テスト |
| 引数に入れた目印の文字列が、エラーと操作ログに現れない。型の誤り、知らない引数、範囲外のそれぞれで確かめる | 自動テスト |
| `timeout_seconds` の 0、負数、601 を断り、1、600、省略を受け付ける。`tweezers call` でも同じ | 自動テスト |
| 3000 件のエラーを出すスクリプトが、既定の 60 秒以内に終わり、`truncated` が `true` になる | 自動テスト (ホストの別プロセス) |
| 既存のテスト、`go vet ./...`、`make worker-test` が成功する | 自動テスト |
| 作成したチェックポイントの名前と印が正しく、元のメモが残り、削除できる | 実機 |
| 印のないものと、以前の版の印だけのものを、`vm_checkpoint_delete` が断る | 実機。確認用に作ったチェックポイントで行う |
| 実際のゲストで、上限を超える出力とエラーを正しく返す | 実機。`vm_exec` のアカウントの登録が必要 |

チェックポイントの作成中に別のチェックポイントが作られる競合は、実機では再現を試みません。特定の処理が、1 つに決まらない場合に何も変えないことを、コードの確認で確かめます。

## 実機での確認の手順

利用者が指定した、Windows のテスト用の VM だけを使います。

1. 現在の状態と、既存のチェックポイントを控えます。
2. 戻すためのチェックポイントを作ります。
3. チェックポイントの操作を確かめます。
4. VM を起動し、入力と `vm_exec` を確かめます。
5. VM を停止し、2 のチェックポイントを適用してから、作ったものだけを削除します。
6. 1 で控えた内容と一致することを確かめます。

## コミットとリリース

- コミットは、成果物の承認を受けてから行います。
- リリースの公開は、コミットとは別に、利用者の指示を受けてから行います。
- リリース ノートの先頭に、次の互換性のない変更を書きます。GUID の形の `--allow-vm` の照合、以前の版で作ったチェックポイントを削除できないこと、`timeout_seconds` の 0 を断ることです。

## 段階 2 の仕様

### 段階 2 の対象

Table: 段階 2 で変えること

| 項目 | 現在 | 変更後 |
| --- | --- | --- |
| 電源とチェックポイントの許可 | すべての操作を一括で許可する | 許可する操作を値で選べる |
| 長い処理 | 終わるまで応答しない (最大 600 秒と、順番を待つ時間) | 50 秒を超えたら番号を返し、処理を続ける |
| 処理の中止 | 呼び出しの取り消しだけ | 番号を返した後の `vm_exec` を中止できる |
| 進捗 | 分からない | エージェントが求めた場合に、状態と割合を通知する |
| 結果 | 一部のツールだけが JSON を返す | 操作のツールがすべて JSON を返す |
| ツールの一覧 | 使えないツールも載せる | 使えないツールを隠すオプションを加える |
| 注釈 `openWorldHint` | すべて `false` | ゲストの中から外部に作用し得るツールを `true` にする |

次は対象外です。VM の操作の追加 (段階 3)、SSH (段階 4)、VM の作成と削除 (段階 5) は行いません。

### 許可の書き方

対象は `internal/policy`、`cmd/tweezers`、`internal/tools` です。

Table: 値を書けるオプション

| オプション | 書ける値 |
| --- | --- |
| `--allow-power` | `start`、`shutdown`、`restart`、`turn_off` |
| `--allow-checkpoint` | `list`、`create`、`apply`、`delete` |

```shell
tweezers --mcp --allow-vm my-test-vm --allow-power=start,shutdown --allow-checkpoint=list,create
```

CodeBlock: 操作を選んで許可する例

- 値は `=` に続けて書き、カンマで区切ります。値を書かなければ、すべての操作を許可します。後の版で加わる操作も含みます。
- 同じオプションを繰り返した場合は、許可した操作を合わせます。
- 空の値と、知らない値はエラーにします。`--allow-power=false` もエラーになります。Go の標準の処理では値なしと区別できないため、`--allow-power=true` は、値を書かない場合と同じ扱いです。
- 各操作の許可は独立しています。`apply` だけを許可した場合も、ID か名前を知っていれば適用できます。
- `tweezers register` は、選んだ操作をそのまま出力します。`tweezers session start` は、選んだ操作を表示します。
- 許可していない操作のエラーには、加えるオプションを書きます。

```text
turn_off is not permitted; the user can permit it by adding --allow-power=turn_off to the options of tweezers
```

CodeBlock: 許可していない操作のエラー

`vm_list` と `tweezers session status` の `permitted` は、名前の配列から、操作まで分かる形に変えます。

```json
{"permitted": {"input": true, "exec": false, "power": ["start", "shutdown"], "checkpoint": []}}
```

CodeBlock: `permitted` の形

### 長い処理

対象は `internal/tools` です。`vm_power`、`vm_checkpoint_create`、`vm_checkpoint_apply`、`vm_checkpoint_delete`、`vm_exec` に適用します。

```mermaid
sequenceDiagram
    participant A as エージェント
    participant T as tweezers
    participant V as VM
    A->>T: vm_exec
    T->>V: スクリプトを開始
    Note over T: 50 秒が経過
    T-->>A: state: running、operation: 7f3a91c2-12
    A->>T: vm_operation_status (operation、wait: true)
    V-->>T: スクリプトの終了
    T-->>A: state: done と、vm_exec の結果
```

Figure: 50 秒を超えた処理の結果の受け取り方

#### 番号を返すまで

- 呼び出しを受けてから 50 秒以内に終わった場合は、結果を返します。順番を待つ時間も、50 秒に含めます。
- 50 秒を超えた場合は、処理を続けたまま番号を返します。番号は、操作ログの `call` と同じ値です。
- 番号を返す前に呼び出しが取り消された場合は、今と同じ動作です。`vm_exec` は中止し、電源とチェックポイントは、Hyper-V に要求した後なら最後まで進みます。
- 番号を返した後は、呼び出しや接続が終わっても処理を続けます。
- 番号を返した後の失敗も、同じ `call` の行として操作ログに残します。

#### 状態の照会

`vm_operation_status` を加えます。読み取り専用で、許可のオプションは要りません。

Table: `vm_operation_status` の引数

| 引数 | 必須 | 意味 |
| --- | --- | --- |
| `operation` | はい | 番号 |
| `wait` | いいえ | `true` にすると、終わるまで最大 50 秒待つ。省略すると、すぐに今の状態を返す |

- 終わっていれば、元のツールと同じ結果を返します。失敗していれば、元のツールと同じエラーを返します。
- 結果は、終わってから 10 分間、新しいものから 20 件まで、プロセスのメモリに保存します。何度でも読めます。`vm_exec` の出力は秘密を含み得るため、ファイルにも操作ログにも書きません。
- 番号を返した処理のうち、終わっていないものは 20 件までです。20 件ある間は、新しい長い処理を断ります。
- 知らない番号にはエラーを返します。エラーには、渡された値を引用せず、期限切れか再起動の可能性を書きます。
- サーバーかセッションが終わると、番号と結果は失われます。動いている `vm_exec` は中止され、Hyper-V の処理は最後まで進みます。

#### 中止

`vm_operation_cancel` を加えます。引数は `operation` だけです。`--allow-exec` が必要です。

- 中止できるのは `vm_exec` だけです。ほかの処理にはエラーを返し、Hyper-V の処理は止められないことを伝えます。
- 操作ログに記録してから、スクリプトのセッションを閉じます。順番を待っている場合は、実行せずに終わります。
- 中止した処理を `vm_operation_status` で調べると、中止したことをエラーで返します。スクリプトが起動した別のプログラムは残ることがあると、エラーに書きます。
- すでに終わっている処理には、エラーを返します。

#### チェックポイントの一覧との関係

`vm_checkpoint_list` は、長い処理の終わりを待たないように、画面と入力のワーカーで実行します。適用と削除の前に行うチェックポイントの照合も同じです。作成の途中では、名前と印が付く前のチェックポイントが一覧に現れることがあります。

### 進捗の通知

対象は `internal/tools`、`internal/worker`、`worker/` です。

- エージェントが呼び出しに進捗の印 (`progressToken`) を付けた場合だけ、5 秒ごとに通知します。対象は、長い処理のツールと、`wait` を付けた `vm_operation_status` です。
- 値 (`progress`) は、経過した秒数です。順番を待つ間も含めて必ず増えるため、MCP の仕様に合います。全体の量 (`total`) は書きません。
- 文 (`message`) に、順番を待っているか、実行中かと、分かる場合は Hyper-V の処理の割合を書きます。例は `running in Hyper-V: 50%` です。
- ワーカーは、Hyper-V のジョブの割合が変わるたびに、途中の行を返します。形式は `{"id":7,"progress":50}` です。`Msvm_ConcreteJob` の `PercentComplete` を使います。
- 通信の版を 5 に上げます。段階 1 までのワーカーと混ぜると、起動時にエラーになります。

> [!NOTE]
> 停止中の VM での調査では、割合は、作成で 50%、100%、削除で 0%、100% と変わりました。途中の値は粗く、残り時間の目安にはなりません。`vm_exec` には割合がありません。

### 結果の JSON

対象は `internal/tools` と `internal/cli` です。

#### 画像を返さないツール

長い処理のツールと `vm_operation_status` は、次の形の JSON を `structuredContent` に入れます。JSON だけを読むエージェントがあるため、文で伝える内容を `message` にも入れます。

Table: 長い処理の JSON

| 項目 | 現れる場合 | 意味 |
| --- | --- | --- |
| `state` | 常に | `done`、`running`、`waiting` (順番を待っていて、まだ始まっていない) |
| `operation` | 番号を返すとき。`vm_operation_status` では常に | 番号 |
| `tool`、`vm` | `vm_operation_status` | 元のツールと、VM の名前 |
| `elapsed_seconds` | 終わっていないとき | 呼び出しを受けてからの秒数 |
| `percent` | 終わっていなくて、分かるとき | Hyper-V の処理の割合 |
| `message` | `vm_exec` と `vm_checkpoint_create` の `done` を除くすべて | 結果か、次にすることの説明 |
| `checkpoints` | `vm_checkpoint_create` の `done` | 今と同じ |
| `stdout`、`stderr`、`failed`、`exit_code`、`truncated` | `vm_exec` の `done` | 今と同じ |

```json
{"state":"running","operation":"7f3a91c2-12","elapsed_seconds":50,"message":"The operation goes on. Call vm_operation_status with this operation and wait=true for its result."}
```

CodeBlock: 番号を返すときの結果

`vm_operation_cancel` は `message` だけを返します。`vm_list` と `vm_checkpoint_list` は、`permitted` の形を除いて変えません。`tweezers_help` は文だけを返します。

#### 画像を返すツール

`vm_screenshot`、`vm_type`、`vm_key`、`vm_mouse` は、`structuredContent` を使いません。`structuredContent` があると画像を捨てるエージェントがあるためです。`content` に、今と同じ文、JSON の文、画像の順に入れます。

Table: 画像を返すツールの JSON

| 項目 | 現れる場合 | 意味 |
| --- | --- | --- |
| `vm` | 常に | VM の名前 |
| `sent` | 入力のツール | 入力を送ったか。結果を返す場合は、常に `true` |
| `typed` | `vm_type` | `characters` か、押したキーの配列 (`us`、`jp`) |
| `width`、`height` | 画面を取得できたとき | 画面の大きさ |
| `settled` | 画面が落ち着くまで待ったとき | 落ち着いたか |
| `screen_error` | 入力の後に画面を取得できなかったとき | 理由 |

```json
{"vm":"my-test-vm","sent":true,"typed":"characters","width":1024,"height":768,"settled":true}
```

CodeBlock: `vm_type` の JSON

#### tweezers call の表示

- 今まで文を表示していたツールは、これからも文を表示します。画像の保存と `image: PATH` の行も変えません。JSON の文は表示しません。
- 今まで JSON を表示していたツールは、これからも JSON を 1 行で表示します。`state` が加わります。
- `--field KEY` は、文を表示するツールでも JSON の値を取り出します。画像を返すツールでは、画像も保存し、`image: PATH` の行は標準エラーに表示します。
- 処理が終わっていない場合は、番号を含む JSON を標準出力に表示し、終了コード 3 で終わります。
- `--field` で選んだ項目が、終わっていない結果にない場合は、標準出力に何も書かず、JSON を標準エラーに表示して、終了コード 3 で終わります。空の出力と区別するためです。

Table: 加える終了コード

| 終了コード | 意味 |
| --- | --- |
| 3 | 処理が続いている。番号を使って `vm_operation_status` で結果を調べる (`call`) |

```shell
tweezers call vm_exec vm=my-test-vm script=@long.ps1 --field operation
tweezers call vm_operation_status operation=7f3a91c2-12 wait=true --field stdout
```

CodeBlock: シェルから長い処理の結果を受け取る例

### 使えないツールを隠すオプション

`--hide-disabled-tools` を、サーバー、`register`、`session start` に加えます。既定では、これまでどおりすべてのツールを載せます。

- 許可がなく、どの操作もできないツールを一覧から除きます。
- `vm_power` は、一部の操作だけを許可している場合、`action` の選択肢を許可した操作に絞ります。
- `vm_operation_status` は、長い処理のツールが 1 つも使えない場合に除きます。`vm_operation_cancel` は、`vm_exec` を使えない場合に除きます。
- `vm_list`、`vm_screenshot`、`tweezers_help` は常に載せます。`tweezers_help` は、許可の状態と、ツールを隠していることを伝えます。

### 注釈

`vm_exec`、`vm_type`、`vm_key`、`vm_mouse` の `openWorldHint` を `true` にします。ほかのツールは `false` のままです。`vm_operation_status` は読み取り専用、`vm_operation_cancel` は破壊的な操作とします。

### 段階 2 の文書と help への反映

日本語版を先に直し、同じコミットで英語版に反映します。

Table: 段階 2 の反映先

| 文書 | 内容 |
| --- | --- |
| `docs/ja/reference.md` | オプションの値、`--hide-disabled-tools`、`permitted` の形、終了コード 3、`--field`、操作ログの番号 |
| `docs/ja/tools.md` | 長い処理、2 つのツール、結果の JSON、進捗、注釈、検証済みの範囲、制限 |
| `docs/ja/operations.md` | 操作を選んで許可する方法 |
| `docs/ja/cli-without-mcp.md` | 長い処理の受け取り方、`--field`、終了コード |
| `docs/ja/development.md` | 長い処理のツールの加え方、結果の JSON の置き場所、隠すオプションと設計上の約束の関係、通信の途中の行 |
| `README.md` | 許可のオプションの説明 (英語と日本語) |
| `internal/tools/help/` | `overview`、`policy`、`power`、`exec`、`limits`、`shell` のうち、変わる内容 |
| `.agents/skills/` | `tweezers-connect` の許可の選び方、`tweezers-cli` の長い処理と終了コード |

次の設計の理由は、コードのコメントに残します。画像を返すツールで `structuredContent` を使わない理由、番号を返した後に処理を呼び出しから切り離す理由、進捗の値を経過時間にする理由、`--field` で値がないことを終了コードで伝える理由です。

### 段階 2 の受入条件

Table: 段階 2 の受入条件と確認の方法

| 条件 | 方法 |
| --- | --- |
| 選んだ操作だけが許可される。値なし、繰り返し、空の値、知らない値を正しく扱い、`register` の出力から同じ許可を再現できる | 自動テスト |
| `permitted` が、`vm_list` と `session status` で同じ形になる | 自動テスト |
| 期限を超えた処理が番号を返し、照会で元のツールと同じ結果とエラーを返す。期限は、テストでは短くする | 自動テスト |
| 番号を返した後に接続が切れても処理が続き、別の接続から結果を読める (セッション) | 自動テスト |
| 結果が 10 分と 20 件の上限で消える。終わっていない処理が 20 件あると、新しい処理を断る | 自動テスト |
| `vm_exec` を、実行中と順番待ちのどちらでも中止できる。ほかの処理と、終わった処理の中止を断る | 自動テスト |
| 番号を返した後の失敗が、同じ `call` で操作ログに残る。出力とスクリプトは残らない | 自動テスト |
| 進捗の通知が、求めた場合だけ届き、値が必ず増える | 自動テスト |
| 途中の行を受け取っても、要求と応答の対応が崩れない | 自動テスト (疑似ワーカー) |
| 画像を返すツールの結果に `structuredContent` がなく、JSON の文と画像がある | 自動テスト |
| `tweezers call` の表示、画像の保存、`--field`、終了コード 3 が仕様どおりになる | 自動テスト |
| `--hide-disabled-tools` で、使えるツールだけが一覧に載る | 自動テスト |
| 文書と help が、すべてのツールとオプションを説明している。既存のテスト、`go vet ./...`、`make worker-test` が成功する | 自動テスト |
| 60 秒以上かかるスクリプトの結果を、MCP と `tweezers call` の両方で受け取れる。中止すると、ゲストのスクリプトが止まる | 実機 |
| チェックポイントの操作で、割合の通知が届く | 実機 |
| 一部だけを許可した設定で、許可していない電源とチェックポイントの操作を断る | 実機 |

実機では、段階 1 と同じ手順で、利用者が指定したテスト用の VM だけを使い、最後に元の状態に戻します。Codex と Claude Code での画像の表示は、実際のエージェントでは確かめません。未検証として文書に書きます。

### 段階 2 の互換性のない変更

コミットは成果物の承認の後、リリースの公開は別の指示の後に行います。リリース ノートの先頭に、次を書きます。

- `vm_list` と `session status` の `permitted` の形が変わること。
- 50 秒を超える処理が、結果の代わりに番号を返すこと。`tweezers call` は終了コード 3 で終わること。
- `--allow-power=false` と `--allow-checkpoint=false` がエラーになること。値を書かない場合の動作は変わりません。
- 2 つの実行ファイルを、必ず同じ版にすること。
