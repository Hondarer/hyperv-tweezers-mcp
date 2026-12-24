<!--
生成元: agree-before-implement スキル
文書種別: 最終仕様 (design)
最終更新日時: 2026-12-25 07:07:35 JST
最終更新エージェント: claude code / セッション ID: 484ef508-41f6-4839-bfae-cef07769031b
稼働 OS: Windows
上流文書: `261224-vm-type-input-overview.md`、`261224-vm-type-input-discussion.md`、`261224-vm-type-input-lightadr.md` (削除あり)
下流文書: `261224-vm-type-input-backlog.md` (削除あり)
再開手順: 作業前に agree-before-implement スキル (`SKILL.md`) を読み込んでください (正規のスキル配置先に見つからない場合は、ワークスペースや環境内のパスから探索してください)。上流の `overview.md` がある場合はそこから進行位置を確認し、なければ単体の最終仕様として扱います。
-->

# 261224 vm_type の入力の改善 最終仕様

## 目的と範囲

VM に文字列を入力するツール `vm_type` を直し、エージェントが文字の欠けや無入力に対処でき、Windows ゲストに日本語も入力できるようにします。加えて、キーを押すツール `vm_key` で記号のキーを押せるようにします。次の 5 つを行います。

- **文字の間隔**: 速い入力を取りこぼすアプリのために、引数 `slow` を加えます。
- **ASCII 以外の入力**: Windows ゲストで、日本語や絵文字を入力できるようにします。
- **方式の表示**: 文字として送ったか、キーを押したかを、結果に書きます。
- **案内の修正**: help と文書を、確認した事実に合わせます。
- **記号のキー**: `vm_key` で、`ctrl+/` や `ctrl+[` のような記号のキーを押せるようにします。

> [!IMPORTANT]
> 初めの 4 つは 2026-12-24 に承認を受け、実装と確認を終えています。今回の改版で加えるのは記号のキーです。[vm_key の仕様](#vm_key-の仕様)、[記号のキーの実装](#記号のキーの実装)、[記号のキーの文書と help](#記号のキーの文書と-help)、受入条件の 10 〜 14 がその内容です。

次の作業は範囲に含めません。

- `vm_key` へのテンキー、変換、無変換などのキーの追加
- Windows ゲストの既定を、キーを押す方式に変えること
- 画面が変わらなかったことの通知

## vm_type の仕様

### 引数

Table: vm_type の引数

| 引数 | 型 | 必須 | 内容 | 変更 |
| --- | --- | --- | --- | --- |
| `vm` | 文字列 | ○ | VM の名前か ID | なし |
| `text` | 文字列 | ○ | 1〜500 文字。ASCII 以外は、Windows ゲストで `layout` を省略した場合だけ使える | 上限を 1000 から 500 に下げ、ASCII 以外を加える |
| `layout` | 文字列 | | `us` か `jp`。文字の代わりに、この配列のキーを押す | なし |
| `slow` | 真偽値 | | `true` なら、1 文字ごとに 50 ミリ秒の間隔を空ける。既定は `false` | 追加 |

文字数は、Unicode の文字 (コード ポイント) で数えます。`あ` も `😀` も 1 文字です。操作ログに書く文字数も、同じ数え方にします。

> [!IMPORTANT]
> 501 〜 1000 文字の入力は、いままで通っていた呼び出しがエラーになります。エラーで分割を案内します。`slow` を使っても、ワーカーと Codex CLI の 60 秒の制限に収めるためです。

### 受け付ける文字

次の文字は、どのゲストでも拒否します。それ以外は受け付けます。

- 制御文字 (Unicode の分類 Cc)。改行と Tab を含みます。
- 見えない書式用の文字 (Cf)。文字の向きを変える文字、ゼロ幅接合子、BOM などです。
- 行と段落の区切り文字 (Zl、Zp)

`👨‍👩‍👧` のように、ゼロ幅接合子で複数の絵文字をつないだものは入力できません。`❤️` や漢字の異体字に付く異体字セレクターは、前の文字の見た目を変える文字 (分類 Mn) なので受け付けます。

### 送り方

Table: ゲストと引数による送り方

| ゲスト | `layout` | ASCII だけ | ASCII 以外を含む |
| --- | --- | --- | --- |
| Windows | 省略 | 文字として送る | 文字として送る |
| Linux | 省略 | `us` のキーを押す | エラー |
| 判別できない | 省略 | 文字として送る | エラー |
| どれでも | 指定 | その配列のキーを押す | エラー |

ゲストの種類は、Hyper-V が記録する `OSPlatformId` で見分けます。値が 2 なら Windows、`0x80` のビットが立っていれば Linux などのオープンソースの OS、それ以外と値がない場合は「判別できない」とします。起動の直後は、値がないことがあります。

エラーになる場合は、1 文字も送りません。

### 間隔

- `slow` を指定しない場合の送り方は、いまと同じです。文字は 1 回の呼び出しでまとめて送り、キーは 1 文字ずつ押します。
- `slow` を指定した場合は、1 文字ずつ送り、その後に 50 ミリ秒待ちます。`😀` のように UTF-16 で 2 つに分かれる文字は、分けずに 1 回で送ります。
- 500 文字にかかる時間の見込みは、文字として送る場合が約 28 秒、キーを押す場合が約 36 秒です。その後、画面が落ち着くまで最大 10 秒待ちます。

> [!NOTE]
> Windows 11 のメモ帳は、どちらの方式でも、間隔を空けない入力の一部を取りこぼします。続けて入力した測定では、30 ミリ秒以下の間隔で行が崩れ、45 ミリ秒と 60 ミリ秒ではすべて一致しました。Edge、Windows Terminal、Windows フォームの入力欄では、間隔なしで取りこぼしがありませんでした。

### 結果

画面の大きさの後に、使った方式を毎回書きます。

```text
my-test-vm: 1024x768 pixels; the text was sent as characters
my-test-vm: 1024x768 pixels; the text was sent as key presses of the us layout
```

画面を読み取れなかった場合の文にも、同じ方式を書きます。画面が 10 秒の間に落ち着かなかったことを知らせる文は、いまのまま残します。`vm_key` と `vm_mouse` の結果の文は変えません。

### エラー

Table: 追加または変更するエラー

| 条件 | 検査する場所 | エラーの文 |
| --- | --- | --- |
| 501 文字以上 | `tweezers` | `text is longer than 500 characters; split it` |
| 受け付けない文字 | `tweezers` | `character 3 of the text is a control character or an invisible one; it cannot be typed (use vm_key for Enter and Tab)` |
| ASCII 以外と `layout` の指定 | `tweezers` | `only ASCII text can be typed with a layout; leave layout out in a Windows guest` |
| ASCII 以外で、Linux などのゲスト | ワーカー | `this guest takes key presses, which can type ASCII text only` |
| ASCII 以外で、判別できないゲスト | ワーカー | `it is not known yet whether this guest runs Windows, so only ASCII text can be typed; wait until the guest has started` |

- 文字の位置は 1 から数えます。文字そのものは、エラーにも操作ログにも書きません。
- `tweezers` で検査するものは、ワーカーに送る前に拒否し、理由を操作ログに記録します。

## vm_key の仕様

### 引数

Table: vm_key の引数

| 引数 | 型 | 必須 | 内容 | 変更 |
| --- | --- | --- | --- | --- |
| `vm` | 文字列 | ○ | VM の名前か ID | なし |
| `key` | 文字列 | ○ | 修飾キーとキーを `+` でつないだもの | 記号のキーを加える |
| `layout` | 文字列 | | `us` か `jp`。記号のキーの位置を決める配列 | 追加 |

`layout` が働くのは記号のキーだけです。英字、数字、名前で指定するキーは、`layout` を指定しても、いまと同じキーを押します。

### 記号のキー

記号は、その配列で Shift なしで入力できるものを、キーの名前として使います。

Table: 使える記号

| `layout` | 使える記号 |
| --- | --- |
| 省略 | `-` `;` `,` `.` `/` |
| `us` | `-` `=` `[` `]` `\` `;` `'` `` ` `` `,` `.` `/` |
| `jp` | `-` `^` `@` `[` `]` `;` `:` `,` `.` `/` `\` と、名前で指定する `yen` |

- `layout` を省略した場合に使える 5 個は、`us` と `jp` で同じ位置にあります。
- `jp` の `\` は、右の Shift の隣のキー (`\` と `_`) です。`vm_type` が使うキーと同じです。`yen` は、Backspace の隣のキー (`¥` と `|`) です。
- Shift を伴う記号は、`shift` を付けて書きます。英語配列の `Ctrl` と `?` は、`ctrl+shift+/` です。

```json
{"vm": "my-test-vm", "key": "ctrl+[", "layout": "jp"}
```

### 記号のキーのエラー

次の場合は、ワーカーに送る前に拒否し、理由を操作ログに記録します。何も押しません。エラーと操作ログには、いまと同じく、拒否した `key` の内容を書きません。

Table: 記号のキーのエラー

| 条件 | 例 | エラーの文 |
| --- | --- | --- |
| `layout` を省略し、配列で位置が変わる記号を指定した | `ctrl+[` | `the place of this symbol depends on the keyboard layout; set layout to us or jp, whichever the guest uses` |
| Shift を伴う記号を指定した | `ctrl+?`、`jp` の `=`、`ctrl++` | `this symbol needs shift; write shift and the symbol that the key gives without it, such as ctrl+shift+/` |
| `jp` 以外で `yen` を指定した | `us` の `yen` | `this key exists only in the jp layout; set layout to jp` |
| `layout` が `us` でも `jp` でもない | `de` | `unknown layout; use us or jp, or leave it out` |
| 知らないキー | `nope` | `unknown key; use a letter, a digit, a symbol, f1-f12, or a name such as enter, tab, escape or left` |

`layout` を省略した場合、`us` か `jp` のどちらかで Shift なしで入力できる記号 (`=` `[` `]` `\` `'` `` ` `` `^` `@` `:`) は 1 行目のエラーに、どちらでも Shift を伴う記号は 2 行目のエラーにします。

## 案内する内容

### 文字が欠けるとき

メモ帳に入力するときと、返された画面で文字の欠けを見つけたときに、`slow` を `true` にするよう案内します。欠けた場合は、入力した文字を消してから入れ直します。

### PowerShell のプロンプト

従来のコンソール (conhost) で動く PSReadLine 2.0.0 から 2.1.0 は、文字として送られた入力を無視します。Windows PowerShell 5.1 に付属する版は 2.0.0 です。対処を、次の順で案内します。

1. PSReadLine を外して開きます。`vm_key` で `win+r` を押し、次のコマンドを入力します。配列や IME の状態に関係なく、日本語も入力できます。その窓では、補完と履歴が使えません。
2. Windows Terminal がある場合は、`wt powershell` で開きます。PSReadLine を外さずに、日本語も入力できます。ASCII 以外を入力するときは、`slow` を指定します。指定しないと、同じ文字が続くところで 1 文字増えることがあります。
3. すでに開いている窓では、`layout` にゲストの配列 (`us` か `jp`) を指定します。入力できるのは ASCII だけです。IME がオンのときは、変換中の文字になります。

```text
conhost powershell -NoExit -Command Remove-Module PSReadLine
```

## 実装の構成

Table: 変更するファイル

| ファイル | 変更 |
| --- | --- |
| `worker/Typing.cs` | ゲストを 3 つに見分ける処理、`slow` の送り方、使った方式の返却 |
| `worker/Protocol.cs`、`internal/worker/protocol.go` | 要求に `slow`、応答に `typed` (`characters`、`us`、`jp` のいずれか) を加える |
| `worker/Program.cs`、`internal/worker/protocol.go` | 通信の版を 3 から 4 に上げる |
| `worker/SelfTest.cs` | ゲストの 3 つの見分けと、文字を分ける処理の確認 |
| `internal/tools/tools.go` | 上限、文字の検査、引数 `slow`、結果の文、ツールの説明 |
| `internal/tools/tools_test.go`、`help_test.go`、`internal/cli/cli_test.go` | 上の仕様に合わせた自動テスト |

通信の版を上げるのは、古いワーカーと組み合わせたときに `slow` が黙って無視されることを防ぐためです。2 つの実行ファイルは、同じリリースのものにそろえる必要があります。

### 記号のキーの実装

Table: 記号のキーのために変更するファイル

| ファイル | 変更 |
| --- | --- |
| `internal/keys/keys.go` | `Parse` に `layout` を渡し、記号を配列ごとの表からスキャン コードに変える。上のエラーを返す |
| `internal/worker/protocol.go`、`worker/Protocol.cs` | 要求に `scancode` を加える |
| `worker/HyperV.cs`、`worker/Program.cs` | `scancode` がある場合に、修飾キーを押したまま、そのキーを `TypeScancodes` で押す |
| `internal/tools/tools.go` | `vm_key` の引数 `layout` と、ツールの説明 |
| `internal/keys/keys_test.go`、`internal/tools/tools_test.go`、`internal/cli/cli_test.go`、`worker/SelfTest.cs` | 自動テスト |

- 記号の検査は、ほかの引数と同じく `tweezers` で行います。そのため、Shift なしの記号とスキャン コードの対応を Go に持たせます。ワーカーは、受け取った番号のキーを押すだけです。
- 修飾キーは、いまと同じ `PressKey` と `ReleaseKey` で扱います。途中で失敗しても、押した修飾キーを離します。
- 通信の版は 4 のままにします。版 4 はまだ公開していないためです。

## 文書と help

Table: 反映先と内容

| 反映先 | 内容 |
| --- | --- |
| `internal/tools/help/input.md` | 受け付ける文字、`slow`、PowerShell のプロンプトの 3 つの対処、Linux ゲスト |
| `internal/tools/help/limits.md` | ASCII 以外を入力できないのは Linux ゲストだけであること |
| `docs/ja/tools.md`、`docs/en/tools.md` | `vm_type` の引数と説明、結果の例、検証済みの範囲、制限 |
| `docs/ja/user-guide.md`、`docs/en/user-guide.md` | トラブルシューティングの PowerShell の行と、文字が欠ける場合の行 |
| `docs/ja/cli-without-mcp.md`、`docs/en/cli-without-mcp.md` | 日本語を UTF-8 のファイルで渡す注意を、`text` にも広げる |
| `README.md` | 一覧の `vm_type` の説明 (日英) |

- 検証済みの範囲では、メモ帳を `slow` を指定した場合の確認として書き直します。実装の後に確かめた項目だけを `検証済` にします。
- コードのコメントには、`slow` の値を選んだ理由と、ゲストを見分けられない場合に ASCII 以外を断る理由を書きます。

### 記号のキーの文書と help

Table: 記号のキーの反映先と内容

| 反映先 | 内容 |
| --- | --- |
| `internal/tools/help/input.md` | 使える記号、`layout`、Shift を伴う記号の書き方、`yen` |
| `docs/ja/tools.md`、`docs/en/tools.md` | `vm_key` の引数、使えるキーの表、記号の説明、検証済みの範囲、制限 |

制限には、英語配列と日本語配列のほかでは一部の記号の位置が合わないことを書きます。

## 検証の方法

### 自動テスト

- `go vet ./...` と `go test ./...` を実行します。文書のリンク、ツール名、引数名の検査を含みます。
- ワーカーは、別のフォルダーに発行して自己診断 (`--self-test`) を実行します。`dist/` の実行ファイルは別のセッションが使っているため、入れ替えを合意するまで書き換えません。

### 実機

テスト用の Windows の VM と Linux の VM で、作った実行ファイルの `vm_type` と `vm_key` を呼び出して確かめます。

- 名前とパスワードは、記録、文書、操作ログ、エラーに書きません。
- Windows の VM には、調査のときと同じアカウントでサインインします。
- Linux の VM は、サインイン画面か端末の、文字が見える入力欄で確かめます。サインインはしません。
- 記号のキーは、日本語配列の Windows では、届いたキーのコードと修飾キーを表示する PowerShell の窓で確かめます。英語配列の Linux では、文字コンソールのログイン名の欄に入る記号で確かめます。Linux で Ctrl と記号を組み合わせた動作は、サインインせずに見分けられないため、確かめずに `未検証` と書きます。
- 既存のチェックポイントは変えません。確認の後は、VM を元の電源の状態に戻します。

## 受入条件

1. 自動テストとワーカーの自己診断が、すべて成功する。
2. 501 文字、制御文字、見えない書式用の文字、`layout` を指定した ASCII 以外の入力が、ワーカーに送られる前にエラーになる。エラーと操作ログに、入力した文字が含まれない。
3. Windows 11 のメモ帳で `slow` を指定すると、ASCII と ASCII 以外のそれぞれで、500 文字を 4 回続けて入力した結果がすべて一致する。`layout` を指定した ASCII の 500 文字も、2 回とも一致する。
4. `slow` を指定した 500 文字の呼び出しが、どの方式でも 60 秒以内に終わる。
5. Windows ゲストで、日本語と絵文字を含む文字列が、`slow` を指定せずに、PSReadLine を外したコンソールと Edge の入力欄に正しく届く。
6. ゲストを判別できない起動の直後に、ASCII 以外の入力がエラーになり、何も入力されない。
7. Linux ゲストで、ASCII の入力が `slow` の有無のどちらでも正しく届く。ASCII 以外の入力はエラーになり、何も入力されない。
8. `vm_type` の結果に、実際に使った方式が書かれる。
9. help と文書 (日英) が、この仕様と一致する。

10. 使える記号の表のとおりに記号がスキャン コードに変わることと、エラーの表のとおりに拒否されることを、自動テストで確かめる。拒否した呼び出しはワーカーに送られず、エラーと操作ログに `key` の内容が含まれない。
11. 日本語配列の Windows で、`jp` を指定した 12 個のキーが、`ctrl` と `ctrl+shift` のどちらの組み合わせでも正しいキーとして届く。`layout` を省略した 5 個も、`ctrl` を付けて正しく届く。`win+.` で絵文字の画面が開く。
12. 英語配列の Linux で、`us` を指定した 11 個のキーから、`shift` の有無のそれぞれで正しい記号が入る。
13. 記号のキーを押した後に、修飾キーが押されたままにならない。続けて入力した英字が、修飾なしで届く。
14. 英字、数字、名前で指定するキーの動作が、`layout` の有無によって変わらない。

受入条件の 1 〜 9 は、確認を終えています。記号のキーの変更の後に、1 と 9 をもう一度確かめます。`vm_type` の送り方のコードは変えないため、2 〜 8 の実機での確認は繰り返しません。

## 反映とリリース

成果物の承認を受けた後に、次の順で行います。

1. main に反映して push し、CI の成功を確かめます。
2. `v20261225.0.0` としてリリースし、公開したファイルを確かめます。公開が別の日になる場合は、版をその日付にします。
3. `dist/` の実行ファイルを使っているセッションに都合を確かめてから、新しい版に入れ替えます。
4. 先行の記録 `261223-vm-type-powershell-discussion.md` を、`docs/prompts/past/` へ移します。
