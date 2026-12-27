package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"imageeditor/internal/imaging"
)

// MainWindow は画面全体と処理状態を持つ。
type MainWindow struct {
	win     fyne.Window
	view    *ImageView
	openBtn *widget.Button
	saveBtn *widget.Button
	status  *widget.Label
	picture *imaging.Picture // 未読込なら nil
	busy    bool

	// background は時間のかかる処理を画面とは別に実行する。テストでは同期実行に差し替える。
	background func(func())
}

func NewMainWindow(a fyne.App) *MainWindow {
	m := &MainWindow{
		win:        a.NewWindow("画像切り抜き"),
		view:       NewImageView(),
		status:     widget.NewLabel("画像を開いてください"),
		background: func(work func()) { go work() },
	}
	m.status.Truncation = fyne.TextTruncateEllipsis
	m.openBtn = widget.NewButton("開く", m.chooseFile)
	m.saveBtn = widget.NewButton("切り抜いて保存", m.save)
	m.view.OnSelectionChanged = func(image.Rectangle) { m.updateButtons() }
	m.updateButtons()

	m.win.SetContent(container.NewBorder(
		container.NewHBox(m.openBtn, m.saveBtn), m.status, nil, nil, m.view))
	m.win.Resize(fyne.NewSize(1000, 750))
	return m
}

func (m *MainWindow) ShowAndRun() { m.win.ShowAndRun() }

func (m *MainWindow) chooseFile() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil {
			m.showError(openError(err))
			return
		}
		if r == nil { // キャンセル
			return
		}
		path := r.URI().Path()
		_ = r.Close() // パスだけを使い、読込は imaging に任せる
		m.open(path)
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".jpg", ".jpeg", ".png"}))
	d.Resize(fyne.NewSize(900, 650))
	d.Show()
}

func (m *MainWindow) open(path string) {
	previous := m.begin("読み込み中…")
	m.background(func() {
		p, err := imaging.Load(path)
		fyne.Do(func() {
			if err != nil {
				m.end(previous)
				m.showError(openError(err))
				return
			}
			m.picture = p
			m.view.SetImage(p.Image)
			size := p.Image.Bounds().Size()
			m.end(fmt.Sprintf("%s（%d×%d）", filepath.Base(path), size.X, size.Y))
		})
	})
}

func (m *MainWindow) save() {
	picture, selection := m.picture, m.view.Selection()
	if m.busy || picture == nil || selection.Empty() {
		return
	}
	previous := m.begin("保存中…")
	m.background(func() {
		path, err := imaging.CropAndSave(picture, selection)
		fyne.Do(func() {
			if err != nil {
				m.end(previous)
				m.showError(fmt.Errorf("保存できませんでした: %w", err))
				return
			}
			m.end(filepath.Base(path) + " を保存しました")
		})
	})
}

// begin は処理中の表示に切り替え、直前の状態表示を返す。
func (m *MainWindow) begin(message string) (previous string) {
	previous = m.status.Text
	m.busy = true
	m.status.SetText(message)
	m.updateButtons()
	return previous
}

func (m *MainWindow) end(message string) {
	m.busy = false
	m.status.SetText(message)
	m.updateButtons()
}

func (m *MainWindow) updateButtons() {
	setEnabled(m.openBtn, !m.busy)
	setEnabled(m.saveBtn, !m.busy && m.picture != nil && !m.view.Selection().Empty())
}

func setEnabled(b *widget.Button, enabled bool) {
	if enabled {
		b.Enable()
	} else {
		b.Disable()
	}
}

func (m *MainWindow) showError(err error) { dialog.ShowError(err, m.win) }

func openError(err error) error {
	if errors.Is(err, imaging.ErrUnsupported) {
		return errors.New("JPGまたはPNGの画像を選んでください")
	}
	return fmt.Errorf("画像を開けませんでした: %w", err)
}
