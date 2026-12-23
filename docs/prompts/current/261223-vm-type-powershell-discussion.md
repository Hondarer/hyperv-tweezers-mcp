# 261223 PowerShell のプロンプトに vm_type の文字が届かない件 検討

## 現象

`layout` を省略した `vm_type` で、Windows ゲストの Windows PowerShell 5.1 のプロンプトに文字が 1 つも入りませんでした。エラーも出ません。別の Claude Code のセッションから報告を受けました。

## 切り分け

報告元のセッションが、同じ VM (Windows 11 Enterprise LTSC 2024) で確認しました。

Table: layout を省略した vm_type の結果

| 入力先 | 結果 |
| --- | --- |
| サインイン画面、「ファイル名を指定して実行」、メモ帳、cmd | 届く |
| PSReadLine 2.0.0 を読み込んだ PowerShell 5.1 | 届かない |
| PSReadLine を外した PowerShell 5.1 | 届く |

PSReadLine を外した PowerShell には、仮想キー コード 231 (`VK_PACKET`) と正しい文字コードが届いていました。`layout=us` では、通常の仮想キー コードが届きます。

## 原因

PSReadLine が、`ConsoleKey.Packet` を無視するキーとして扱っていました。タグごとのソースでは、2.0.0-beta4 から 2.2.0-beta3 までが該当します。[PowerShell/PSReadLine#2632](https://github.com/PowerShell/PSReadLine/pull/2632) で変わり、2.2.0-beta4 以降は該当しません。新しい版の実機での確認はしていません。

## 決定

- 文書、help、引数 `layout` の説明に、PowerShell のプロンプトでは `layout` を指定することを書く。
- Windows ゲストの既定は変えない。キーを押す方法は、ゲストの配列と合わないと記号が変わり、サインイン画面のパスワードの入力にも影響する。
- 画面が変わらなかったことを知らせる機能は加えない。カーソルの点滅や時計でも画面が変わるため、届いたかどうかの判定に使えない。
