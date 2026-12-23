package blobs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	pngenc "image/png"
	"testing"
)

func picture() image.Image {
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		im.Set(x, x, color.RGBA{R: 200, A: 255})
	}
	return im
}

// marker is a JPEG segment: FF, the marker, a two byte length that counts itself, and the data.
func marker(m byte, data string) []byte {
	b := []byte{0xFF, m, 0, 0}
	binary.BigEndian.PutUint16(b[2:], uint16(len(data)+2))
	return append(b, data...)
}

func TestJPEGLosesExifXMPAndCommentsButKeepsThePicture(t *testing.T) {
	var buf bytes.Buffer
	jpeg.Encode(&buf, picture(), nil)
	raw := buf.Bytes()
	dirty := append([]byte{}, raw[:2]...)
	dirty = append(dirty, marker(0xE1, "Exif\x00\x00GPSLatitude 10.5")...)
	dirty = append(dirty, marker(0xE1, "http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta>made at the lake</x:xmpmeta>")...)
	dirty = append(dirty, marker(0xFE, "taken with a phone")...)
	dirty = append(dirty, marker(0xE2, "ICC_PROFILE")...)
	dirty = append(dirty, raw[2:]...)
	clean, err := StripMetadata("image/jpeg", dirty)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"GPSLatitude", "xmpmeta", "phone", "Exif"} {
		if bytes.Contains(clean, []byte(leak)) {
			t.Fatalf("%q survived", leak)
		}
	}
	if !bytes.Contains(clean, []byte("ICC_PROFILE")) {
		t.Fatal("the colour profile stays, the picture should look the same")
	}
	im, err := jpeg.Decode(bytes.NewReader(clean))
	if err != nil || im.Bounds().Dx() != 8 {
		t.Fatalf("the cleaned picture still opens: %v", err)
	}
}

func TestPNGLosesTextAndExifChunksButStillDecodes(t *testing.T) {
	var buf bytes.Buffer
	pngenc.Encode(&buf, picture())
	raw := buf.Bytes()
	chunk := func(typ, data string) []byte {
		b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		b = append(b, typ...)
		b = append(b, data...)
		return append(b, 0, 0, 0, 0) // the check value is not looked at when dropping
	}
	dirty := append([]byte{}, raw[:33]...) // signature and IHDR
	dirty = append(dirty, chunk("eXIf", "GPS 10.5 20.25")...)
	dirty = append(dirty, chunk("tEXt", "Comment\x00at the lake")...)
	dirty = append(dirty, raw[33:]...)
	clean, err := StripMetadata("image/png", dirty)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(clean, []byte("GPS")) || bytes.Contains(clean, []byte("lake")) {
		t.Fatal("metadata survived")
	}
	if _, err := pngenc.Decode(bytes.NewReader(clean)); err != nil {
		t.Fatalf("still a picture: %v", err)
	}
}

func TestWebPLosesExifAndXMPAndFixesItsSizeAndFlags(t *testing.T) {
	riff := func(chunks ...[]byte) []byte {
		body := []byte("WEBP")
		for _, c := range chunks {
			body = append(body, c...)
		}
		out := append([]byte("RIFF"), 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(out[4:], uint32(len(body)))
		return append(out, body...)
	}
	ch := func(id string, data []byte) []byte {
		c := append([]byte(id), 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(c[4:], uint32(len(data)))
		c = append(c, data...)
		if len(data)%2 == 1 {
			c = append(c, 0)
		}
		return c
	}
	vp8x := make([]byte, 10)
	vp8x[0] = 0x08 | 0x04 | 0x10
	dirty := riff(ch("VP8X", vp8x), ch("EXIF", []byte("GPS 10.5")), ch("XMP ", []byte("lake")), ch("VP8L", []byte{1, 2, 3}))
	clean, err := StripMetadata("image/webp", dirty)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(clean, []byte("GPS")) || bytes.Contains(clean, []byte("lake")) {
		t.Fatal("metadata survived")
	}
	if int(binary.LittleEndian.Uint32(clean[4:]))+8 != len(clean) {
		t.Fatal("the size at the top matches what is left")
	}
	if clean[20]&(0x08|0x04) != 0 || clean[20]&0x10 == 0 {
		t.Fatalf("the Exif and XMP flags are cleared and the others kept: %x", clean[20])
	}
}

func TestAPictureThatCannotBeReadToTheEndIsRefusedNotPassedOn(t *testing.T) {
	var buf bytes.Buffer
	jpeg.Encode(&buf, picture(), nil)
	raw := buf.Bytes()
	broken := append(append([]byte{}, raw[:2]...), 0xFF, 0xE1, 0xFF, 0xFF) // a block that claims to run past the end
	if _, err := StripMetadata("image/jpeg", broken); err == nil {
		t.Fatal("refused")
	}
	if out, err := StripMetadata("application/pdf", []byte("%PDF")); err != nil || string(out) != "%PDF" {
		t.Fatal("other kinds are left alone")
	}
}

func TestAPictureUploadedForChatIsStoredWithoutItsMetadataAndOthersAreNotTouched(t *testing.T) {
	f, ctx := newFx(t)
	var buf bytes.Buffer
	jpeg.Encode(&buf, picture(), nil)
	raw := buf.Bytes()
	dirty := append(append(append([]byte{}, raw[:2]...), marker(0xE1, "Exif\x00\x00GPS 10.5 20.25")...), raw[2:]...)
	b, err := f.s.Put(ctx, f.jules, PurposeChat, "lake.jpg", bytes.NewReader(dirty))
	if err != nil {
		t.Fatal(err)
	}
	_, rc, err := f.s.Open(ctx, f.jules, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, rc)
	if bytes.Contains(got, []byte("GPS")) || b.Size != int64(len(got)) {
		t.Fatal("what is stored has no metadata, and the size is the cleaned size")
	}
	o, _ := f.s.Put(ctx, f.jules, "document", "lake.jpg", bytes.NewReader(dirty))
	_, rc2, _ := f.s.Open(ctx, f.jules, o.ID)
	if !bytes.Contains(read(t, rc2), []byte("GPS")) {
		t.Fatal("other purposes keep the file exactly as uploaded")
	}
	if _, err := f.s.Put(ctx, f.jules, PurposeChat, "bad.jpg", bytes.NewReader(append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0xFF, 0xFF}, make([]byte, 10)...))); !errors.Is(err, ErrBad) {
		t.Fatalf("a picture that cannot be cleaned is refused: %v", err)
	}
}
