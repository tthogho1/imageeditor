package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
)

// readOrientation は JPG データから EXIF の向き（1〜8）を返す。
// 値がない場合や読み取れない場合は、補正不要を表す 1 を返す。
func readOrientation(data []byte) int {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	for pos := 2; pos+4 <= len(data) && data[pos] == 0xff; {
		marker := data[pos+1]
		if marker == 0xff { // 詰め物
			pos++
			continue
		}
		if marker == 0xda || marker == 0xd9 { // 画像データの開始・終端
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[pos+2:])) // 長さ欄の2バイトを含む
		end := pos + 2 + size
		if size < 2 || end > len(data) {
			return 1
		}
		if marker == 0xe1 {
			if tiff, ok := bytes.CutPrefix(data[pos+4:end], []byte("Exif\x00\x00")); ok {
				return tiffOrientation(tiff)
			}
		}
		pos = end
	}
	return 1
}

// tiffOrientation は TIFF 形式の EXIF データの、最初の IFD から向きを読む。
func tiffOrientation(b []byte) int {
	const (
		tagOrientation = 0x0112
		typeShort      = 3
		entrySize      = 12
	)
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(b[2:]) != 42 {
		return 1
	}
	offset := int64(order.Uint32(b[4:]))
	if offset+2 > int64(len(b)) {
		return 1
	}
	count := int(order.Uint16(b[offset:]))
	entries := b[offset+2:]
	for i := 0; i < count && len(entries) >= entrySize; i++ {
		if order.Uint16(entries) == tagOrientation {
			value := int(order.Uint16(entries[8:]))
			if order.Uint16(entries[2:]) != typeShort || order.Uint32(entries[4:]) != 1 || value < 1 || value > 8 {
				return 1
			}
			return value
		}
		entries = entries[entrySize:]
	}
	return 1
}

// applyOrientation は EXIF の向き o に従って回転・反転した画像を返す。
func applyOrientation(img image.Image, o int) image.Image {
	if o < 2 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)

	dw, dh := w, h
	if o >= 5 { // 5〜8 は縦横が入れ替わる
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			d, s := y*dst.Stride+x*4, sy*src.Stride+sx*4
			copy(dst.Pix[d:d+4], src.Pix[s:s+4])
		}
	}
	return dst
}
