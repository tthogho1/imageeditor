# 詳細設計書: 画像切り抜きアプリ

- 作成日: 2026-12-27
- 元資料: `docs/specs/requirements-definition.md`、`docs/specs/basic-design.md`

## 1. モジュール構成・ファイル構成

モジュール名は `imageeditor`。

```
imageeditor/
├── go.mod / go.sum
├── main.go                    起動とウィンドウの作成
├── internal/
│   ├── imaging/               画像処理部（Fyneに依存しない）
│   │   ├── load.go            読込、形式判定
│   │   ├── orientation.go     EXIFの向きの読み取りと補正
│   │   ├── viewport.go        表示位置の計算、座標変換
│   │   ├── save.go            切り抜き、ファイル名決定、書き出し
│   │   └── *_test.go
│   └── ui/                    画面部
│       ├── mainwindow.go      ボタン、状態表示、処理の呼び出し
│       ├── imageview.go       画像と選択枠を表示するウィジェット
│       └── *_test.go
└── docs/
```

依存の向きは `main` → `ui` → `imaging` のみ。

## 2. 型・関数の設計

### 2-1. 画像処理部 `imaging`

```go
type Format int

const (
	FormatJPEG Format = iota + 1
	FormatPNG
)

// Picture は読み込んだ画像。作成後は変更しない。
type Picture struct {
	Image  image.Image // 向き補正済み
	Format Format      // ファイルの中身から判定した形式
	Path   string      // 元のファイルのパス
}

func Load(path string) (*Picture, error)

// Viewport は画像の表示位置。Scale は「画面上の長さ ÷ 元画像のピクセル数」。
type Viewport struct {
	Scale, OffsetX, OffsetY float64
}

func Fit(viewW, viewH float64, size image.Point) Viewport
func (v Viewport) ToImageRect(x0, y0, x1, y1 float64, size image.Point) image.Rectangle
func (v Viewport) ToView(r image.Rectangle) (x, y, w, h float64)

func CropAndSave(p *Picture, sel image.Rectangle) (savedPath string, err error)

var (
	ErrUnsupported = errors.New("unsupported image format")
	ErrNoSelection = errors.New("no selection")
)
```

#### Load

1. `os.ReadFile` で全体を読む
2. 先頭の識別値で形式を判定し、`jpeg.Decode` か `png.Decode` を直接呼ぶ。`image.Decode` は、GUIライブラリなどが登録した他の形式も受け付けるため使わない
3. どちらの識別値にも一致しなければ `ErrUnsupported` を返す。デコードのエラーは `%w` で包んで返す
4. JPGなら `readOrientation` の値で `applyOrientation` を行う

#### readOrientation(data []byte) int

JPGのデータから向き（1〜8）を返す。値がない、壊れている、範囲外の場合は 1 を返す。エラーにはしない。

1. 先頭が `FF D8` であることを確認する
2. セグメントを順に読む。`FF DA`（画像データの開始）か `FF D9`（終端）に達したら 1 を返す
3. `FF E1` で、中身が `Exif\0\0` で始まるものを探す
4. 続くTIFFヘッダーからバイト順を判定する（`II` はリトルエンディアン、`MM` はビッグエンディアン）
5. 最初のIFDから、タグ `0x0112`、型 SHORT（3）、個数 1 の値を読む

オフセットと長さは、読む前に必ずデータの範囲内か確認する。

#### applyOrientation(src image.Image, o int) image.Image

1なら `src` をそのまま返す。それ以外は `image/draw` で `*image.RGBA` に写してから、次の対応で新しい画像を作る。W・H は補正前の幅と高さ。

| 値 | 補正後の大きさ | 補正後の (x, y) に置く補正前の画素 |
| --- | --- | --- |
| 2 | W×H | (W-1-x, y) |
| 3 | W×H | (W-1-x, H-1-y) |
| 4 | W×H | (x, H-1-y) |
| 5 | H×W | (y, x) |
| 6 | H×W | (y, H-1-x) |
| 7 | H×W | (W-1-y, H-1-x) |
| 8 | H×W | (W-1-y, x) |

画素は `Pix` を直接読み書きして写す。

#### Fit

- `Scale = min(1, viewW/画像の幅, viewH/画像の高さ)`
- `Offset` は画像が中央に来る値にする
- 表示領域か画像の幅・高さが0以下なら、`Scale` が0の `Viewport` を返す

#### ToImageRect

1. `Scale` が0なら空の四角形を返す
2. 2点を `(画面座標 - Offset) / Scale` で元画像の座標に変換する
3. 左上と右下に並べ替え、0〜画像の幅・高さの範囲に収める
4. 幅か高さが1未満なら空の四角形を返す
5. 各辺を `math.Round` で整数にして返す

#### CropAndSave

1. `sel` を画像の範囲に収める。空なら `ErrNoSelection`
2. `SubImage` で切り抜く。`SubImage` を持たない型の場合は `*image.NRGBA` に写す
3. `bytes.Buffer` に書き出す。JPGは `Quality: 95`、PNGは既定の設定
4. 出力名を `_crop`、`_crop_2`、`_crop_3` … `_crop_9999` の順に試す
   - `os.OpenFile` に `O_WRONLY|O_CREATE|O_EXCL`、権限 `0o644` を指定する
   - `fs.ErrExist` なら次の番号へ進み、それ以外のエラーなら中止する
   - 9999まで使用済みならエラーを返す
5. 書き込みと `Close` を行う。どちらかが失敗したら、作成したファイルを削除してエラーを返す
6. 保存したパスを返す

拡張子は元のファイル名のもの（大文字・小文字を含む）をそのまま使う。

### 2-2. 画面部 `ui`

```go
// ImageView は画像と選択枠を表示し、ドラッグで範囲を選ばせるウィジェット。
type ImageView struct {
	widget.BaseWidget
	OnSelectionChanged func(image.Rectangle)

	img            image.Image
	selection      image.Rectangle // 元画像の座標。空なら選択なし
	dragging       bool
	startX, startY float64         // ドラッグ開始点（画面座標）
	picture        *canvas.Image
	frame          *canvas.Rectangle
}

func NewImageView() *ImageView
func (v *ImageView) SetImage(img image.Image) // 選択とドラッグ状態も解除する
func (v *ImageView) Selection() image.Rectangle
func (v *ImageView) Dragged(e *fyne.DragEvent)
func (v *ImageView) DragEnd()

// MainWindow は画面全体と処理状態を持つ。
type MainWindow struct {
	win     fyne.Window
	view    *ImageView
	openBtn *widget.Button
	saveBtn *widget.Button
	status  *widget.Label
	picture *imaging.Picture // 未読込なら nil
	busy    bool

	// 時間のかかる処理の実行方法。通常は goroutine、テストでは同期実行
	background func(func())
}

func NewMainWindow(a fyne.App) *MainWindow
func (m *MainWindow) ShowAndRun()
```

#### ImageView

- 描画するもの: `canvas.Image`（`ImageScaleSmooth`）と、その上に重ねる `canvas.Rectangle`（枠線2、塗りは薄い半透明）
- `Layout` で `Fit` を計算し、画像と枠を配置する。枠は `selection` から `ToView` で求める
- 最小の大きさは 320×240
- ドラッグ中は枠の位置だけを更新し、`canvas.Image` は更新しない

ドラッグの処理:

- 最初の `Dragged` では、開始点を `Position - Dragged` とする。Fyneは一定量動いてから通知を始めるため、押した位置に戻す
- 2回目以降は開始点を変えず、`Position` を現在点とする
- 毎回 `ToImageRect` で選択を更新し、`OnSelectionChanged` を呼ぶ
- `DragEnd` で `dragging` を戻す
- 画像がないときは何もしない

#### MainWindow

- ウィンドウの初期サイズは 1000×750、題名は「画像切り抜き」
- `container.NewBorder` で、上にボタン、下に状態表示、中央に `ImageView` を置く
- `updateButtons()`: 「開く」は `!busy`、「切り抜いて保存」は `!busy && picture != nil && 選択が空でない` のとき押せる
- アプリは `app.NewWithID("local.imageeditor")` で作る

## 3. 処理シーケンス

### 3-1. 画像を開く（F-01、F-02）

```mermaid
sequenceDiagram
  actor U as 利用者
  participant M as MainWindow
  participant G as goroutine
  participant I as imaging
  U->>M: 「開く」
  M->>U: ファイル選択（.jpg .jpeg .png）
  U->>M: ファイルを選ぶ
  Note over M: reader を閉じ、パスだけ使う<br/>busy = true
  M->>G: 開始
  G->>I: Load(path)
  I-->>G: Picture / エラー
  G->>M: fyne.Do で結果を渡す
  alt 成功
    Note over M: picture を入れ替え、SetImage で選択を解除
  else 失敗
    M->>U: エラーを表示（前の画像と選択は維持）
  end
  Note over M: busy = false
```

ファイル選択をキャンセルした場合（`reader` が `nil` でエラーなし）は何もしない。

### 3-2. 範囲選択（F-03）

```mermaid
sequenceDiagram
  actor U as 利用者
  participant V as ImageView
  participant I as imaging
  participant M as MainWindow
  U->>V: ドラッグ
  loop 動くたび
    V->>I: ToImageRect(開始点, 現在点)
    I-->>V: 元画像の座標の四角形
    Note over V: 枠だけを更新
    V->>M: OnSelectionChanged
    Note over M: updateButtons
  end
```

### 3-3. 切り抜いて保存（F-04）

```mermaid
sequenceDiagram
  actor U as 利用者
  participant M as MainWindow
  participant G as goroutine
  participant I as imaging
  U->>M: 「切り抜いて保存」
  Note over M: picture と選択範囲を変数に控える<br/>busy = true
  M->>G: 開始
  G->>I: CropAndSave(picture, 選択範囲)
  I-->>G: 保存したパス / エラー
  G->>M: fyne.Do で結果を渡す
  alt 成功
    M->>U: 保存したファイル名を表示（画像と選択は維持）
  else 失敗
    M->>U: エラーを表示
  end
  Note over M: busy = false
```

## 4. テーブル定義・APIエンドポイント定義

該当なし（データベースもサーバAPIも持たない）。関数の仕様は2章のとおり。

## 5. 一覧

### 5-1. メッセージ

| 場面 | 表示先 | 文言 |
| --- | --- | --- |
| 起動直後 | 状態表示 | 画像を開いてください |
| 読込中 | 状態表示 | 読み込み中… |
| 読込成功 | 状態表示 | `{ファイル名}`（`{幅}`×`{高さ}`） |
| 保存中 | 状態表示 | 保存中… |
| 保存成功 | 状態表示 | `{ファイル名}` を保存しました |
| 対象外の形式 | ダイアログ | JPGまたはPNGの画像を選んでください |
| その他の読込失敗 | ダイアログ | 画像を開けませんでした: `{原因}` |
| 保存失敗 | ダイアログ | 保存できませんでした: `{原因}` |

失敗したときは、状態表示を処理前の文言に戻す。

### 5-2. 定数

| 名前 | 値 | 用途 |
| --- | --- | --- |
| `jpegQuality` | 95 | JPGの品質 |
| `maxSuffix` | 9999 | 連番の上限 |

## 6. エラー処理と実装上の決まり

- `imaging` はエラーを返すだけで、表示用の文言は `ui` で決める
- エラーは握りつぶさない。例外は `readOrientation` だけで、読めなければ補正なしとする
- ログは出力しない。エラーは画面に表示する
- goroutine から画面の部品や `MainWindow` の項目に触れるときは、必ず `fyne.Do` を通す
- 元の画像を書き込み用に開かない。`os.Create` は既存ファイルを上書きするため使わない
- `imaging` から Fyne を import しない

既知の制約:

- 書き込みの最中にアプリが強制終了すると、不完全なファイルが残ることがある。画像データをメモリ上で完成させてから書き込むため、その時間は短い
- ファイル選択の表示形式など、Fyne 自身が設定を保存することがある

## 7. テスト方針

### 7-1. 自動テスト（`go test ./...`）

テスト画像はコードで作り、ファイルは `t.TempDir()` に置く。

| 対象 | 確認すること |
| --- | --- |
| `Load` | JPG・PNGを開ける。拡張子と中身が違っても中身で判定する。破損・対象外・存在しないファイルはエラーになる |
| `readOrientation` | 両方のバイト順で1〜8を読める。EXIFなし、途中で切れたデータ、不正なオフセットでは1を返し、panicしない |
| `applyOrientation` | 縦横の異なる小さな画像で、2〜8の全画素が2章の表と一致する |
| `Fit` | 横長・縦長・小さい画像で、倍率と位置が正しい。大きさ0でも安全 |
| `ToImageRect` | 4方向のドラッグ、はみ出し、画像の外だけのドラッグ、1ピクセル未満 |
| `CropAndSave` | 大きさと画素が正しい。PNGの透明が残る。連番になる。既存ファイルと元の画像が変わらない。書き込めないフォルダではエラーになり、ファイルが残らない |
| `ImageView` | 開始点の補正、選び直し、画像の入れ替えで選択が解除されること |
| `MainWindow` | 画像の有無・選択の有無・処理中の組み合わせで、ボタンの状態が正しい |

`ImageView` のテストは `Dragged` を直接呼ぶ。Fyne の `test.Drag` は `Position` にドラッグの開始位置を入れるが、実際のウィンドウでは現在位置が入り、意味が異なるため（v2.8.5で確認）。

### 7-2. 手動の総合テスト

1. JPG・PNGを開き、囲んで保存した画像が、囲んだ範囲と一致する
2. スマートフォンで撮った縦向きの写真が正しい向きで表示され、保存後も同じ向きになる
3. 同じ画像から続けて2回保存すると `_crop` と `_crop_2` ができる
4. ウィンドウの大きさを変えても、枠が画像の同じ場所を囲んでいる
5. 1,200万画素の写真で、開く・保存する操作がそれぞれ3秒以内に終わり、枠がドラッグに追従する
6. 日本語を含むファイル名とフォルダで、開く・保存ができる

## 8. 要件との対応

| 要件 | 実装 |
| --- | --- |
| F-01 画像を開く | `Load` `readOrientation` `applyOrientation` `MainWindow` |
| F-02 画像の表示 | `Fit` `ImageView` |
| F-03 範囲選択 | `ToImageRect` `ImageView` |
| F-04 切り抜いて保存 | `CropAndSave` `MainWindow` |

## 9. 実装の順序

1. `imaging` とそのテスト
2. `ui` と `main.go`、そのテスト
3. 手動の総合テスト
