package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	jpegQuality = 95
	maxSuffix   = 9999
)

// ErrNoSelection は切り抜く範囲がないことを示す。
var ErrNoSelection = errors.New("no selection")

// CropAndSave は sel の範囲を切り抜き、元の画像と同じフォルダに別名で保存する。
// 既存のファイルは上書きしない。戻り値は保存したファイルのパス。
func CropAndSave(p *Picture, sel image.Rectangle) (string, error) {
	sel = sel.Intersect(p.Image.Bounds())
	if sel.Empty() {
		return "", ErrNoSelection
	}
	// 途中で失敗しても不完全なファイルが残らないよう、先にメモリ上で完成させる。
	data, err := encode(crop(p.Image, sel), p.Format)
	if err != nil {
		return "", err
	}

	ext := filepath.Ext(p.Path)
	base := strings.TrimSuffix(p.Path, ext) + "_crop"
	for n := 1; n <= maxSuffix; n++ {
		path := base + ext
		if n > 1 {
			path = fmt.Sprintf("%s_%d%s", base, n, ext)
		}
		err := writeNew(path, data)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf("no available file name for %s", base+ext)
}

func crop(img image.Image, r image.Rectangle) image.Image {
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	return dst
}

func encode(img image.Image, format Format) ([]byte, error) {
	var buf bytes.Buffer
	var err error
	switch format {
	case FormatJPEG:
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality})
	case FormatPNG:
		err = png.Encode(&buf, img)
	default:
		err = ErrUnsupported
	}
	if err != nil {
		return nil, fmt.Errorf("encode image: %w", err)
	}
	return buf.Bytes(), nil
}

// writeNew はファイルを新規作成して書き込む。既にあれば fs.ErrExist を返す。
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
