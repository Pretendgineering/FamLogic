package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// withOrientation puts an EXIF APP1 segment carrying orientation o right after a JPEG's SOI.
func withOrientation(t *testing.T, jpg []byte, o uint16, bo binary.ByteOrder) []byte {
	t.Helper()
	tiff := make([]byte, 8+2+12+4)
	if bo == binary.LittleEndian {
		copy(tiff, "II")
	} else {
		copy(tiff, "MM")
	}
	bo.PutUint16(tiff[2:], 42)
	bo.PutUint32(tiff[4:], 8)
	bo.PutUint16(tiff[8:], 1)
	bo.PutUint16(tiff[10:], 0x0112)
	bo.PutUint16(tiff[12:], 3)
	bo.PutUint32(tiff[14:], 1)
	bo.PutUint16(tiff[18:], o)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	out := append([]byte{}, jpg[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

func TestPhotosTurnUpright(t *testing.T) {
	// 64 wide, 32 tall: red on top, blue underneath.
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			c := color.RGBA{220, 20, 20, 255}
			if y >= 16 {
				c = color.RGBA{20, 20, 220, 255}
			}
			src.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	plain := buf.Bytes()
	if o := jpegOrientation(plain); o != 1 {
		t.Fatalf("no EXIF: orientation %d, want 1", o)
	}
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		tagged := withOrientation(t, plain, 6, bo)
		if o := jpegOrientation(tagged); o != 6 {
			t.Fatalf("%v: orientation %d, want 6", bo, o)
		}
		// Orientation 6 means "turn a quarter clockwise": red (the top) ends up on the right.
		out, err := avatarJPEG(tagged)
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		if b.Dx() != b.Dy() {
			t.Fatalf("avatar %v is not square", b)
		}
		l, _, _, _ := img.At(b.Min.X+2, b.Dy()/2).RGBA()
		r, _, _, _ := img.At(b.Max.X-3, b.Dy()/2).RGBA()
		if !(r > l+20000) {
			t.Fatalf("%v: not turned upright: left red %d, right red %d", bo, l>>8, r>>8)
		}
	}
	// Every orientation keeps or swaps the sides as it should.
	for o := 1; o <= 8; o++ {
		got := upright(src, o).Bounds()
		w, h := 64, 32
		if o >= 5 {
			w, h = 32, 64
		}
		if got.Dx() != w || got.Dy() != h {
			t.Fatalf("orientation %d: %v, want %dx%d", o, got, w, h)
		}
	}
	// Junk never panics.
	for _, junk := range [][]byte{nil, {0xFF}, {0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 10}, "Exif\x00\x00MM"...)} {
		_ = jpegOrientation(junk)
	}
}
