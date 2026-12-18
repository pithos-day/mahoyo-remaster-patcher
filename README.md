# mahoyo-remaster-patcher

リマスター版「魔法使いの夜」(Steam) で、没シーン 7-1b（「その、二時間前の話」）を再生できるようにするファイルを作る CLI。Linux で動く。Windows 向けにもビルドできるが、動作は未確認。
原作（2012 年の PC 版）が手元にあれば、そのシナリオから演出を変換して付ける。無ければ、リマスター版だけで本文とボイスだけの簡易版を作る。ゲームのデータは含まず、出力は手元のファイルからその場で作る。

## インストール

必要なもの: Go 1.27 以上。

```sh
git clone https://github.com/pithos-day/mahoyo-remaster-patcher
cd mahoyo-remaster-patcher
go build ./cmd/mahoyo-remaster-patcher
```

## 使い方

```sh
mahoyo-remaster-patcher [-kirikiri <原作のフォルダ>] -remaster <リマスター版のフォルダ> [-o <出力先>]
```

- `-kirikiri` を付けると演出付き、省略すると簡易版になる。簡易版は黒い背景に本文とボイスだけで、背景・立ち絵・音楽・効果音は付かない
- 簡易版のページの分け方は日本語の本文でだけ確かめてある

- リマスター版のフォルダは読むだけで、書き換えない。作った `data01100.hfa` は自分でゲームのフォルダに入れる
- リマスター版の `data01100.hfa` は未改変のものが要る。パッチ済みのときは元に戻してから実行する

- `-kirikiri`: 原作のインストールフォルダ（`data.xp3` がある場所。既定 なし）
- `-remaster`: リマスター版のインストールフォルダ（`WoH.exe` がある場所）
- `-o`: 作った `data01100.hfa` の出力先フォルダ（既定 `.`）
- `-force`: 動作を確かめた版と違うファイルでも続ける（既定 オフ）

例:

```sh
mahoyo-remaster-patcher -kirikiri ~/mahoyo -remaster ~/WoH -o out   # 演出付きの out/data01100.hfa を作る
mahoyo-remaster-patcher -remaster ~/WoH -o out                      # 原作なしで簡易版を作る
```

入れ方:

1. ゲームを終了する
2. リマスター版のフォルダの `data01100.hfa` を別の場所に保存する（元に戻すときに使う）
3. 作った `data01100.hfa` で上書きする

没シーンは 7_1 の続きとして再生される。本編でも書庫でも、7_1 が終わるとそのまま始まる。
Steam の「ファイルの整合性を確認」やゲームの更新で元に戻る。

## 開発

```sh
# ゲームのデータが無くても動くテスト
go test ./...
# 手元のデータから実際に作り、ゲーム内で動作を確かめたファイルと同じになることを確かめる
MAHOYO_KIRIKIRI=<原作のフォルダ> MAHOYO_STOCK_HFA=<未改変の data01100.hfa> MAHOYO_TEXT_HFA=<data00200.hfa> go test ./...
```

変換の挙動を変えたときは、ゲーム内で確かめてから `internal/cut71b/patch.go` の `PatchedHash`（演出付き）と `TextOnlyHash`（簡易版）を更新する。

## ライセンス

GPL-3.0。移植・参考にしたコードの表示は [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) にある。
