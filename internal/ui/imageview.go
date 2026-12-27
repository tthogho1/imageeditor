// Package ui はアプリの画面を提供する。
package ui

import (
	"image"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"imageeditor/internal/imaging"
)

// ImageView は画像と選択枠を表示し、ドラッグで範囲を選ばせるウィジェット。
type ImageView struct {
	widget.BaseWidget
	OnSelectionChanged func(image.Rectangle)

	img            image.Image
	selection      image.Rectangle // 元画像の座標。空なら選択なし
	dragging       bool
	startX, startY float64 // ドラッグ開始点（画面座標）

	picture *canvas.Image
	frame   *canvas.Rectangle
}

var _ fyne.Draggable = (*ImageView)(nil)

func NewImageView() *ImageView {
	v := &ImageView{
		picture: &canvas.Image{FillMode: canvas.ImageFillStretch, ScaleMode: canvas.ImageScaleSmooth},
		frame:   canvas.NewRectangle(color.NRGBA{R: 0x21, G: 0x96, B: 0xf3, A: 0x30}),
	}
	v.frame.StrokeColor = color.NRGBA{R: 0x21, G: 0x96, B: 0xf3, A: 0xff}
	v.frame.StrokeWidth = 2
	v.picture.Hide()
	v.frame.Hide()
	v.ExtendBaseWidget(v)
	return v
}

// SetImage は表示する画像を入れ替え、選択を解除する。
func (v *ImageView) SetImage(img image.Image) {
	v.img = img
	v.dragging = false
	v.picture.Image = img
	v.layoutPicture()
	v.picture.Show()
	v.picture.Refresh()
	v.setSelection(image.Rectangle{})
}

// Selection は選択範囲を元画像の座標で返す。空なら選択なし。
func (v *ImageView) Selection() image.Rectangle { return v.selection }

// Dragged はドラッグ中に呼ばれ、選択範囲を更新する。
func (v *ImageView) Dragged(e *fyne.DragEvent) {
	if v.img == nil {
		return
	}
	x, y := float64(e.Position.X), float64(e.Position.Y)
	if !v.dragging {
		// Fyne は一定量動いてから通知を始めるため、動いた分を引いて押した位置に戻す。
		v.dragging = true
		v.startX, v.startY = x-float64(e.Dragged.DX), y-float64(e.Dragged.DY)
	}
	v.setSelection(v.viewport().ToImageRect(v.startX, v.startY, x, y, v.img.Bounds().Size()))
}

// DragEnd はドラッグの終了時に呼ばれる。
func (v *ImageView) DragEnd() { v.dragging = false }

func (v *ImageView) setSelection(r image.Rectangle) {
	v.selection = r
	v.layoutFrame()
	if v.OnSelectionChanged != nil {
		v.OnSelectionChanged(r)
	}
}

func (v *ImageView) viewport() imaging.Viewport {
	if v.img == nil {
		return imaging.Viewport{}
	}
	s := v.Size()
	return imaging.Fit(float64(s.Width), float64(s.Height), v.img.Bounds().Size())
}

func (v *ImageView) layoutPicture() {
	if v.img != nil {
		place(v.picture, v.viewport(), image.Rectangle{Max: v.img.Bounds().Size()})
	}
}

func (v *ImageView) layoutFrame() {
	if v.selection.Empty() {
		v.frame.Hide()
		return
	}
	place(v.frame, v.viewport(), v.selection)
	v.frame.Show()
}

func place(o fyne.CanvasObject, vp imaging.Viewport, r image.Rectangle) {
	x, y, w, h := vp.ToView(r)
	o.Move(fyne.NewPos(float32(x), float32(y)))
	o.Resize(fyne.NewSize(float32(w), float32(h)))
}

// CreateRenderer は Fyne から呼ばれ、描画方法を返す。
func (v *ImageView) CreateRenderer() fyne.WidgetRenderer { return &imageViewRenderer{view: v} }

type imageViewRenderer struct{ view *ImageView }

func (r *imageViewRenderer) Destroy() {}

func (r *imageViewRenderer) Layout(fyne.Size) {
	r.view.layoutPicture()
	r.view.layoutFrame()
}

func (r *imageViewRenderer) MinSize() fyne.Size { return fyne.NewSize(320, 240) }

func (r *imageViewRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.view.picture, r.view.frame}
}

func (r *imageViewRenderer) Refresh() {
	r.view.picture.Refresh()
	r.view.frame.Refresh()
}
