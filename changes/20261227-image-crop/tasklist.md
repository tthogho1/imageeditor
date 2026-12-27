# タスクリスト: 画像切り抜き（初版）

作成日: 2026-12-27  
ステータス: 進行中

## 機能概要
JPG・PNG画像を開き、四角形で選択した範囲を切り抜いて別名で保存する（F-01〜F-04）。

## 受け入れ条件
- 要件定義書のF-01〜F-04を満たす
- `go vet ./...` と `go test ./...` が成功する
- 詳細設計書7-2の手動テストを満たす

## タスク

### グループ1: 画像処理部（並行実行可能）
- [x] T1: 読込と形式判定（`load.go`）
- [x] T2: EXIFの向きの読み取りと補正（`orientation.go`）
- [x] T3: 表示位置と座標変換（`viewport.go`）
- [x] T4: 切り抜きと保存（`save.go`）

### グループ2: 画面部（グループ1完了後）
- [x] T5: 画像と選択枠のウィジェット（`imageview.go`）
- [x] T6: メイン画面と起動処理（`mainwindow.go`、`main.go`）

### グループ3: 確認（グループ2完了後）
- [x] T7: 自動テスト
- [ ] T8: 手動の総合テスト（利用者が実施）

## 参照ドキュメント
- 要件定義: `docs/specs/requirements-definition.md`
- 基本設計: `docs/specs/basic-design.md`
- 詳細設計: `docs/specs/detailed-design.md`
