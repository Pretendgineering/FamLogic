package blobs

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// StripMetadata removes the parts of a picture that can say where or when it was taken or who took it: the
// Exif, XMP and IPTC blocks of a JPEG, the text and Exif chunks of a PNG, and the Exif and XMP chunks of a WebP.
// The picture itself is not re-encoded, so it looks exactly the same. A picture it cannot read to the end is
// refused rather than passed on with its metadata, because the promise is that nothing leaves with a location.
// Other kinds of file are returned as they are.
func StripMetadata(kind string, in []byte) ([]byte, error) {
	switch kind {
	case "image/jpeg":
		return stripJPEG(in)
	case "image/png":
		return stripPNG(in)
	case "image/webp":
		return stripWebP(in)
	}
	return in, nil
}

var errPicture = fmt.Errorf("%w: the picture could not be cleaned", ErrBad)

func stripJPEG(in []byte) ([]byte, error) {
	if len(in) < 4 || in[0] != 0xFF || in[1] != 0xD8 {
		return nil, errPicture
	}
	out := make([]byte, 0, len(in))
	out = append(out, 0xFF, 0xD8)
	i := 2
	for i < len(in) {
		if in[i] != 0xFF {
			return nil, errPicture
		}
		for i < len(in) && in[i] == 0xFF { // fill bytes
			i++
		}
		if i >= len(in) {
			return nil, errPicture
		}
		m := in[i]
		i++
		switch {
		case m == 0xD9: // end of image
			out = append(out, 0xFF, m)
			return out, nil
		case m == 0x01 || (m >= 0xD0 && m <= 0xD7): // markers with no length
			out = append(out, 0xFF, m)
			continue
		}
		if i+2 > len(in) {
			return nil, errPicture
		}
		n := int(binary.BigEndian.Uint16(in[i:]))
		if n < 2 || i+n > len(in) {
			return nil, errPicture
		}
		seg := in[i : i+n]
		if m == 0xE1 || m == 0xED || m == 0xFE { // Exif and XMP, IPTC, comments
			i += n
			continue
		}
		out = append(out, 0xFF, m)
		out = append(out, seg...)
		i += n
		if m == 0xDA { // the picture data follows to the end, copied as it is
			return append(out, in[i:]...), nil
		}
	}
	return nil, errPicture
}

var pngSig = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func stripPNG(in []byte) ([]byte, error) {
	if len(in) < 8 || !bytes.Equal(in[:8], pngSig) {
		return nil, errPicture
	}
	out := append([]byte{}, in[:8]...)
	i := 8
	for i+12 <= len(in) {
		n := int(binary.BigEndian.Uint32(in[i:]))
		if n < 0 || i+12+n > len(in) {
			return nil, errPicture
		}
		typ := string(in[i+4 : i+8])
		chunk := in[i : i+12+n]
		i += 12 + n
		switch typ {
		case "eXIf", "tEXt", "zTXt", "iTXt", "tIME":
		default:
			out = append(out, chunk...)
		}
		if typ == "IEND" {
			return out, nil
		}
	}
	return nil, errPicture
}

func stripWebP(in []byte) ([]byte, error) {
	if len(in) < 12 || string(in[:4]) != "RIFF" || string(in[8:12]) != "WEBP" {
		return nil, errPicture
	}
	body := []byte{}
	i := 12
	end := 8 + int(binary.LittleEndian.Uint32(in[4:]))
	if end > len(in) || end < 12 {
		return nil, errPicture
	}
	for i+8 <= end {
		size := int(binary.LittleEndian.Uint32(in[i+4:]))
		total := 8 + size + size%2
		if i+8+size > end || size < 0 {
			return nil, errPicture
		}
		if i+total > end {
			total = end - i
		}
		fourcc := string(in[i : i+4])
		chunk := append([]byte{}, in[i:i+total]...)
		i += total
		switch fourcc {
		case "EXIF", "XMP ":
			continue
		case "VP8X":
			if len(chunk) >= 9 {
				chunk[8] &^= 0x08 | 0x04 // no Exif, no XMP
			}
		}
		body = append(body, chunk...)
	}
	out := make([]byte, 0, 12+len(body))
	out = append(out, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(4+len(body)))
	out = append(out, "WEBP"...)
	return append(out, body...), nil
}
