package imaging

import (
	"image"
	"math"
)

// Viewport は画像の表示位置。Scale は「画面上の長さ ÷ 元画像のピクセル数」。
type Viewport struct {
	Scale, OffsetX, OffsetY float64
}

// Fit は、画像全体が表示領域の中央に収まる位置を返す。元より大きくは拡大しない。
func Fit(viewW, viewH float64, size image.Point) Viewport {
	if viewW <= 0 || viewH <= 0 || size.X <= 0 || size.Y <= 0 {
		return Viewport{}
	}
	w, h := float64(size.X), float64(size.Y)
	scale := min(1, viewW/w, viewH/h)
	return Viewport{
		Scale:   scale,
		OffsetX: (viewW - w*scale) / 2,
		OffsetY: (viewH - h*scale) / 2,
	}
}

// ToImageRect は、画面上の2点を対角とする範囲を元画像の座標で返す。
// はみ出した部分は画像の端までに収め、幅か高さが1ピクセル未満なら空を返す。
func (v Viewport) ToImageRect(x0, y0, x1, y1 float64, size image.Point) image.Rectangle {
	if v.Scale <= 0 {
		return image.Rectangle{}
	}
	left, right := span(x0, x1, v.OffsetX, v.Scale, size.X)
	top, bottom := span(y0, y1, v.OffsetY, v.Scale, size.Y)
	if right-left < 1 || bottom-top < 1 {
		return image.Rectangle{}
	}
	return image.Rect(
		int(math.Round(left)), int(math.Round(top)),
		int(math.Round(right)), int(math.Round(bottom)),
	)
}

// span は画面上の2点を元画像の座標に変換し、小さい順に、0〜limit に収めて返す。
func span(a, b, offset, scale float64, limit int) (lo, hi float64) {
	clamp := func(p float64) float64 {
		return max(0, min(float64(limit), (p-offset)/scale))
	}
	a, b = clamp(a), clamp(b)
	return min(a, b), max(a, b)
}

// ToView は元画像の座標の範囲を、画面上の位置と大きさに変換する。
func (v Viewport) ToView(r image.Rectangle) (x, y, w, h float64) {
	return v.OffsetX + float64(r.Min.X)*v.Scale,
		v.OffsetY + float64(r.Min.Y)*v.Scale,
		float64(r.Dx()) * v.Scale,
		float64(r.Dy()) * v.Scale
}
