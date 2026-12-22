// Package jpeg_test checks the guidance for image/jpeg.
package jpeg_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
)

func encode(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, m, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withOrientation puts an EXIF segment with one tag behind the SOI marker.
func withOrientation(b []byte, o uint16) []byte {
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01")
	exif = binary.BigEndian.AppendUint16(exif, o)
	exif = append(exif, 0, 0, 0, 0, 0, 0)
	out := append([]byte{}, b[:2]...)
	out = append(out, 0xff, 0xe1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(exif)+2))
	return append(append(out, exif...), b[2:]...)
}

// orientation returns the EXIF orientation, 1 to 8, or 1 if there is none.
func orientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xff && b[i+1] != 0xda; {
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if i+2+n > len(b) || n < 2 {
			return 1
		}
		seg := b[i+4 : i+2+n]
		if b[i+1] == 0xe1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			tiff := seg[6:]
			var bo binary.ByteOrder = binary.BigEndian
			if tiff[0] == 'I' {
				bo = binary.LittleEndian
			}
			d := int(bo.Uint32(tiff[4:]))
			if d < 0 || d+2 > len(tiff) {
				return 1
			}
			for e, k := d+2, int(bo.Uint16(tiff[d:])); k > 0 && e+12 <= len(tiff); e, k = e+12, k-1 {
				if bo.Uint16(tiff[e:]) == 0x0112 {
					return int(bo.Uint16(tiff[e+8:]))
				}
			}
		}
		i += 2 + n
	}
	return 1
}

func rotate90(m image.Image) image.Image {
	r := m.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, r.Dy(), r.Dx()))
	for y := range r.Dy() {
		for x := range r.Dx() {
			out.Set(r.Dy()-1-y, x, m.At(r.Min.X+x, r.Min.Y+y))
		}
	}
	return out
}

func dark(c color.Color) bool { return color.GrayModel.Convert(c).(color.Gray).Y < 64 }

func TestOrientationIsIgnoredAndLost(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 64, 32)) // black top-left corner on white
	draw.Draw(m, m.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(0, 0, 16, 16), image.Black, image.Point{}, draw.Src)
	photo := withOrientation(encode(t, m), 6) // turn 90 degrees clockwise to show
	got, err := jpeg.Decode(bytes.NewReader(photo))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dx() != 64 || !dark(got.At(4, 4)) {
		t.Errorf("Decode turned the photo: %v", got.Bounds())
	}
	if orientation(photo) != 6 || orientation(encode(t, got)) != 1 {
		t.Error("the card says encoding drops the tag")
	}
	turned := rotate90(got)
	if turned.Bounds().Dx() != 32 || !dark(turned.At(27, 4)) || dark(turned.At(4, 4)) {
		t.Error("rotate90 is wrong")
	}
}

func TestTransparencyTurnsBlack(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 16, 16)) // fully transparent
	at := func(m image.Image) color.Color {
		out, err := jpeg.Decode(bytes.NewReader(encode(t, m)))
		if err != nil {
			t.Fatal(err)
		}
		return out.At(8, 8)
	}
	if !dark(at(m)) {
		t.Error("the card says transparent pixels become black")
	}
	flat := image.NewRGBA(m.Bounds())
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), m, m.Bounds().Min, draw.Over)
	if dark(at(flat)) {
		t.Error("still black over white")
	}
}

func TestSmallFileLargeImage(t *testing.T) {
	const side = 2000
	b := encode(t, image.NewGray(image.Rect(0, 0, side, side)))
	c, _, err := image.DecodeConfig(bytes.NewReader(b[:1024])) // the header is enough
	if err != nil || c.Width != side || c.Height != side {
		t.Errorf("DecodeConfig: %+v, %v", c, err)
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(m.(*image.Gray).Pix); n < 80*len(b) {
		t.Errorf("%d bytes became %d", len(b), n)
	}
}
