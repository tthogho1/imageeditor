// Package imaging は画像の読込・座標変換・切り抜き・保存を行う。画面には依存しない。
package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
)

// Format は画像ファイルの形式。
type Format int

const (
	FormatJPEG Format = iota + 1
	FormatPNG
)

// ErrUnsupported は JPG・PNG 以外のファイルを開こうとしたことを示す。
var ErrUnsupported = errors.New("unsupported image format")

// Picture は読み込んだ画像。作成後は変更しない。
type Picture struct {
	Image  image.Image // 向き補正済み
	Format Format      // ファイルの中身から判定した形式
	Path   string      // 元のファイルのパス
}

// Load は画像を読み込み、JPGなら撮影時の向きを反映する。
func Load(path string) (*Picture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p := &Picture{Path: path}

	// image.Decode は、GUIライブラリなどが登録した他の形式も受け付けるため使わない。
	switch {
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode jpeg: %w", err)
		}
		p.Format = FormatJPEG
		p.Image = applyOrientation(img, readOrientation(data))
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("decode png: %w", err)
		}
		p.Format = FormatPNG
		p.Image = img
	default:
		return nil, ErrUnsupported
	}
	return p, nil
}
