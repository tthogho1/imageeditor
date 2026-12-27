// imageeditor は、画像の一部を四角形で選び、その範囲だけを別名で保存するアプリ。
package main

import (
	"fyne.io/fyne/v2/app"

	"imageeditor/internal/ui"
)

func main() {
	ui.NewMainWindow(app.NewWithID("local.imageeditor")).ShowAndRun()
}
