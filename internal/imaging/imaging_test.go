package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// numbered は、全画素の色が異なる画像を作る。
func numbered(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 7, 255})
		}
	}
	return m
}

func jpegBytes(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func write(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

func exif(order byteOrder, orientation uint16) []byte {
	b := []byte("MM")
	if order.Uint16([]byte{1, 0}) == 1 {
		b = []byte("II")
	}
	b = order.AppendUint16(b, 42)
	b = order.AppendUint32(b, 8)
	b = order.AppendUint16(b, 2)
	// 向きより前に別のタグを置く。
	b = order.AppendUint16(b, 0x0100)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = append(b, 0, 0, 0, 0)
	b = order.AppendUint16(b, 0x0112)
	b = order.AppendUint16(b, 3)
	b = order.AppendUint32(b, 1)
	b = order.AppendUint16(b, orientation)
	return append(b, 0, 0, 0, 0, 0, 0)
}

func withExif(jpg, tiff []byte) []byte {
	out := []byte{0xff, 0xd8, 0xff, 0xe0, 0, 4, 1, 2, 0xff, 0xe1}
	out = binary.BigEndian.AppendUint16(out, uint16(2+6+len(tiff)))
	out = append(out, "Exif\x00\x00"...)
	out = append(out, tiff...)
	return append(out, jpg[2:]...)
}

func TestLoad(t *testing.T) {
	img := numbered(20, 10)
	for _, c := range []struct {
		name string
		data []byte
		want Format
	}{
		{"a.jpg", jpegBytes(t, img), FormatJPEG},
		{"a.PNG", pngBytes(t, img), FormatPNG},
		{"actually-png.jpg", pngBytes(t, img), FormatPNG},
	} {
		p, err := Load(write(t, c.name, c.data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if p.Format != c.want || p.Image.Bounds().Size() != image.Pt(20, 10) {
			t.Errorf("%s: format %v size %v", c.name, p.Format, p.Image.Bounds())
		}
	}
}

func TestLoadAppliesOrientation(t *testing.T) {
	// 左半分が黒、右半分が白。時計回りに90度回すと、上が黒、下が白になる。
	src := image.NewGray(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 16; x < 32; x++ {
			src.SetGray(x, y, color.Gray{255})
		}
	}
	p, err := Load(write(t, "a.jpg", withExif(jpegBytes(t, src), exif(binary.BigEndian, 6))))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Image.Bounds().Size(); got != image.Pt(16, 32) {
		t.Fatalf("size %v", got)
	}
	top, _, _, _ := p.Image.At(8, 4).RGBA()
	bottom, _, _, _ := p.Image.At(8, 28).RGBA()
	if top > 0x1000 || bottom < 0xf000 {
		t.Errorf("top %x bottom %x", top, bottom)
	}
}

func TestLoadErrors(t *testing.T) {
	var g bytes.Buffer
	if err := gif.Encode(&g, numbered(4, 4), nil); err != nil {
		t.Fatal(err)
	}
	// このテストは image/gif を取り込むため、GIF のデコーダーが登録された状態になる。
	for name, data := range map[string][]byte{"gif.png": g.Bytes(), "text.jpg": []byte("hello"), "empty.png": nil} {
		if _, err := Load(write(t, name, data)); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, data := range map[string][]byte{"a.jpg": jpegBytes(t, numbered(50, 50)), "a.png": pngBytes(t, numbered(50, 50))} {
		if _, err := Load(write(t, name, data[:len(data)/2])); err == nil || errors.Is(err, ErrUnsupported) {
			t.Errorf("truncated %s: %v", name, err)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "none.jpg")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

func TestReadOrientation(t *testing.T) {
	jpg := jpegBytes(t, numbered(8, 8))
	for _, order := range []byteOrder{binary.LittleEndian, binary.BigEndian} {
		for o := 1; o <= 8; o++ {
			if got := readOrientation(withExif(jpg, exif(order, uint16(o)))); got != o {
				t.Errorf("%v: got %d want %d", order, got, o)
			}
		}
		for _, bad := range []uint16{0, 9} {
			if got := readOrientation(withExif(jpg, exif(order, bad))); got != 1 {
				t.Errorf("%v value %d: got %d", order, bad, got)
			}
		}
		broken := exif(order, 6)
		order.PutUint32(broken[4:], 0xffffffff)
		if got := readOrientation(withExif(jpg, broken)); got != 1 {
			t.Errorf("%v bad offset: got %d", order, got)
		}
		// どこで途切れても panic しないこと。
		full := withExif(jpg, exif(order, 6))
		for n := range full {
			readOrientation(full[:n])
		}
		tiff := exif(order, 6)
		for n := range tiff {
			tiffOrientation(tiff[:n])
		}
	}
	if got := readOrientation(jpg); got != 1 {
		t.Errorf("no exif: got %d", got)
	}
}

func TestApplyOrientation(t *testing.T) {
	// 3×2 の画像 "abc/def" の、向きごとの期待結果。
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i, c := range "abcdef" {
		src.SetRGBA(i%3, i/3, color.RGBA{uint8(c), 0, 0, 255})
	}
	for o, want := range map[int][]string{
		1: {"abc", "def"},
		2: {"cba", "fed"},
		3: {"fed", "cba"},
		4: {"def", "abc"},
		5: {"ad", "be", "cf"},
		6: {"da", "eb", "fc"},
		7: {"fc", "eb", "da"},
		8: {"cf", "be", "ad"},
	} {
		got := applyOrientation(src, o)
		if got.Bounds() != image.Rect(0, 0, len(want[0]), len(want)) {
			t.Errorf("%d: bounds %v", o, got.Bounds())
			continue
		}
		for y, row := range want {
			for x, c := range row {
				if r, _, _, _ := got.At(x, y).RGBA(); uint8(r>>8) != uint8(c) {
					t.Errorf("%d (%d,%d): got %c want %c", o, x, y, rune(r>>8), c)
				}
			}
		}
	}
}

func TestFit(t *testing.T) {
	for _, c := range []struct {
		w, h float64
		size image.Point
		want Viewport
	}{
		{100, 100, image.Pt(200, 100), Viewport{0.5, 0, 25}},
		{100, 100, image.Pt(100, 200), Viewport{0.5, 25, 0}},
		{100, 100, image.Pt(20, 10), Viewport{1, 40, 45}},
		{0, 100, image.Pt(20, 10), Viewport{}},
		{100, 100, image.Pt(0, 10), Viewport{}},
	} {
		if got := Fit(c.w, c.h, c.size); got != c.want {
			t.Errorf("Fit(%v,%v,%v) = %v want %v", c.w, c.h, c.size, got, c.want)
		}
	}
}

func TestToImageRect(t *testing.T) {
	size := image.Pt(200, 100)
	v := Fit(100, 100, size) // 倍率0.5、上下の余白25
	want := image.Rect(20, 10, 60, 50)
	for _, p := range [][4]float64{{10, 30, 30, 50}, {30, 50, 10, 30}, {30, 30, 10, 50}, {10, 50, 30, 30}} {
		if got := v.ToImageRect(p[0], p[1], p[2], p[3], size); got != want {
			t.Errorf("%v: got %v", p, got)
		}
	}
	if got := v.ToImageRect(-50, -50, 500, 500, size); got != image.Rect(0, 0, 200, 100) {
		t.Errorf("overflow: %v", got)
	}
	if got := v.ToImageRect(10, 0, 50, 20, size); !got.Empty() {
		t.Errorf("outside: %v", got)
	}
	if got := v.ToImageRect(10, 30, 10.4, 60, size); !got.Empty() {
		t.Errorf("under 1px: %v", got)
	}
	if got := v.ToImageRect(10.2, 30, 10.7, 60, size); got.Dx() != 1 {
		t.Errorf("exactly 1px: %v", got)
	}
	if got := (Viewport{}).ToImageRect(0, 0, 10, 10, size); !got.Empty() {
		t.Errorf("zero viewport: %v", got)
	}
	if x, y, w, h := v.ToView(want); x != 10 || y != 30 || w != 20 || h != 20 {
		t.Errorf("ToView: %v %v %v %v", x, y, w, h)
	}
}

func TestCropAndSavePNG(t *testing.T) {
	img := numbered(20, 10)
	img.SetNRGBA(5, 4, color.NRGBA{9, 8, 7, 100})
	original := pngBytes(t, img)
	src := write(t, "写真.v1.PNG", original)
	p, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	sel := image.Rect(5, 4, 12, 9)
	var first []byte
	for i, name := range []string{"写真.v1_crop.PNG", "写真.v1_crop_2.PNG", "写真.v1_crop_3.PNG"} {
		got, err := CropAndSave(p, sel)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Join(filepath.Dir(src), name) {
			t.Errorf("saved as %s want %s", got, name)
		}
		if i == 0 {
			first, _ = os.ReadFile(got)
			// 次の保存で上書きされないことを確かめるため、中身を変えておく。
			if err := os.WriteFile(got, []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(src), "写真.v1_crop.PNG")); string(b) != "keep" {
		t.Error("existing file was overwritten")
	}
	if b, _ := os.ReadFile(src); !bytes.Equal(b, original) {
		t.Error("original changed")
	}
	out, err := png.Decode(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 7, 5) {
		t.Fatalf("bounds %v", out.Bounds())
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 7; x++ {
			if g, w := color.NRGBAModel.Convert(out.At(x, y)), img.At(x+5, y+4); g != w {
				t.Errorf("(%d,%d) got %v want %v", x, y, g, w)
			}
		}
	}
}

func TestCropAndSaveJPEG(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 64, 64))
	for i := range src.Pix {
		src.Pix[i] = uint8(i % 64 * 3)
	}
	p, err := Load(write(t, "a.jpeg", jpegBytes(t, src)))
	if err != nil {
		t.Fatal(err)
	}
	path, err := CropAndSave(p, image.Rect(3, 5, 34, 28))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.Format != FormatJPEG || out.Image.Bounds().Size() != image.Pt(31, 23) {
		t.Fatalf("format %v bounds %v", out.Format, out.Image.Bounds())
	}
	if g := color.GrayModel.Convert(out.Image.At(10, 3)).(color.Gray).Y; g < 34 || g > 44 {
		t.Errorf("pixel %d want about 39", g)
	}
}

func TestCropAndSaveErrors(t *testing.T) {
	src := write(t, "a.png", pngBytes(t, numbered(10, 10)))
	p, err := Load(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []image.Rectangle{{}, image.Rect(20, 20, 30, 30)} {
		if _, err := CropAndSave(p, r); !errors.Is(err, ErrNoSelection) {
			t.Errorf("%v: %v", r, err)
		}
	}
	dir := filepath.Dir(src)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	if _, err := CropAndSave(p, image.Rect(0, 0, 5, 5)); !errors.Is(err, os.ErrPermission) {
		t.Errorf("read-only dir: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left files: %v", entries)
	}
}
