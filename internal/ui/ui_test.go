package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

// drag は、実際のウィンドウと同じく Position に現在位置を入れて通知する。
func drag(v *ImageView, x0, y0 float32, points ...fyne.Position) {
	last := fyne.NewPos(x0, y0)
	for _, p := range points {
		v.Dragged(&fyne.DragEvent{
			PointEvent: fyne.PointEvent{Position: p},
			Dragged:    fyne.NewDelta(p.X-last.X, p.Y-last.Y),
		})
		last = p
	}
	v.DragEnd()
}

func TestImageViewSelection(t *testing.T) {
	test.NewTempApp(t)
	v := NewImageView()
	v.Resize(fyne.NewSize(400, 400))
	drag(v, 10, 10, fyne.NewPos(50, 50))
	if !v.Selection().Empty() {
		t.Error("selection without image")
	}

	v.SetImage(image.NewNRGBA(image.Rect(0, 0, 800, 400))) // 倍率0.5、上下の余白100
	drag(v, 50, 150, fyne.NewPos(60, 160), fyne.NewPos(100, 200))
	if got := v.Selection(); got != image.Rect(100, 100, 200, 200) {
		t.Errorf("selection %v", got)
	}
	if v.frame.Position() != fyne.NewPos(50, 150) || v.frame.Size() != fyne.NewSize(50, 50) || !v.frame.Visible() {
		t.Errorf("frame %v %v", v.frame.Position(), v.frame.Size())
	}

	drag(v, 200, 250, fyne.NewPos(150, 200))
	if got := v.Selection(); got != image.Rect(300, 200, 400, 300) {
		t.Errorf("reselection %v", got)
	}

	test.WidgetRenderer(v)
	v.Resize(fyne.NewSize(800, 400)) // 倍率1、余白なし
	if v.Selection() != image.Rect(300, 200, 400, 300) || v.frame.Position() != fyne.NewPos(300, 200) {
		t.Errorf("after resize: %v at %v", v.Selection(), v.frame.Position())
	}

	v.SetImage(image.NewNRGBA(image.Rect(0, 0, 10, 10)))
	if !v.Selection().Empty() || v.frame.Visible() {
		t.Error("selection kept after image change")
	}
}

func newTestWindow(t *testing.T) *MainWindow {
	m := NewMainWindow(test.NewTempApp(t))
	m.background = func(work func()) { work() }
	return m
}

func checkButtons(t *testing.T, m *MainWindow, open, save bool) {
	t.Helper()
	if m.openBtn.Disabled() == open || m.saveBtn.Disabled() == save {
		t.Errorf("open enabled=%v save enabled=%v", !m.openBtn.Disabled(), !m.saveBtn.Disabled())
	}
}

func TestMainWindowFlow(t *testing.T) {
	m := newTestWindow(t)
	checkButtons(t, m, true, false)

	path := filepath.Join(t.TempDir(), "photo.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 100, 80))); err != nil {
		t.Fatal(err)
	}
	f.Close()

	m.open(path)
	if m.status.Text != "photo.png（100×80）" {
		t.Errorf("status %q", m.status.Text)
	}
	checkButtons(t, m, true, false)

	c := fyne.NewPos(m.view.Size().Width/2, m.view.Size().Height/2)
	drag(m.view, c.X-20, c.Y-10, c, c.AddXY(20, 10))
	checkButtons(t, m, true, true)
	selection := m.view.Selection()

	// 処理中はどちらのボタンも押せない。
	previous := m.begin("x")
	checkButtons(t, m, false, false)
	m.end(previous)

	test.Tap(m.saveBtn)
	if m.status.Text != "photo_crop.png を保存しました" {
		t.Errorf("status %q", m.status.Text)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "photo_crop.png")); err != nil {
		t.Error(err)
	}
	if m.view.Selection() != selection {
		t.Error("selection lost after save")
	}

	// 読込に失敗しても、前の画像・選択・状態表示を保つ。
	picture, status := m.picture, m.status.Text
	m.open(filepath.Join(filepath.Dir(path), "none.png"))
	if m.picture != picture || m.view.Selection() != selection || m.status.Text != status {
		t.Error("state changed after failed open")
	}
	if m.win.Canvas().Overlays().Top() == nil {
		t.Error("no error dialog")
	}
	checkButtons(t, m, true, true)
}
