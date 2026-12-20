package crypto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
)

// A sealed stream is how a backup is written: a header, then chunks, each
// sealed on its own so a large archive never has to sit in memory.
//
//	header: magic "FLBK1\n" · key ID (8 bytes, hex text) · salt (16 bytes)
//	chunk:  length (4 bytes, big-endian) · XChaCha20-Poly1305 ciphertext
//
// The nonce of a chunk is the salt followed by the chunk number, so no nonce
// repeats. The header, the chunk number and a "last chunk" flag are
// authenticated, so a reordered, dropped, repeated or truncated chunk is
// detected, not just a changed byte.
const (
	streamMagic = "FLBK1\n"
	chunkSize   = 64 * 1024
	saltSize    = 16
	maxChunk    = chunkSize + chunkenOverhead
	// chunkenOverhead is the Poly1305 tag size.
	chunkenOverhead = 16
)

var errStream = errors.New("cannot read this backup: wrong key, damaged or cut short")

func chunkNonce(salt []byte, n uint64) []byte {
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	copy(nonce, salt)
	binary.BigEndian.PutUint64(nonce[saltSize:], n)
	return nonce
}

func chunkAAD(header []byte, last bool) []byte {
	aad := append(append([]byte{}, header...), 0)
	if last {
		aad[len(aad)-1] = 1
	}
	return aad
}

type streamWriter struct {
	w    io.Writer
	aead interface {
		Seal(dst, nonce, plaintext, additionalData []byte) []byte
	}
	header []byte
	salt   []byte
	buf    []byte
	n      uint64
	closed bool
	err    error
}

// NewSealedWriter returns a writer whose output is the sealed form of what is
// written to it. Close must be called to write the final chunk.
func NewSealedWriter(w io.Writer, key Key) (io.WriteCloser, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	salt, err := NewKey()
	if err != nil {
		return nil, err
	}
	sw := &streamWriter{w: w, aead: aead, salt: salt[:saltSize]}
	sw.header = append(append([]byte(streamMagic), key.ID()...), sw.salt...)
	if _, err := w.Write(sw.header); err != nil {
		return nil, err
	}
	return sw, nil
}

func (s *streamWriter) flush(last bool) error {
	ct := s.aead.Seal(nil, chunkNonce(s.salt, s.n), s.buf, chunkAAD(s.header, last))
	var l [4]byte
	binary.BigEndian.PutUint32(l[:], uint32(len(ct)))
	if _, err := s.w.Write(append(l[:], ct...)); err != nil {
		return err
	}
	s.n++
	s.buf = s.buf[:0]
	return nil
}

func (s *streamWriter) Write(p []byte) (int, error) {
	if s.closed {
		return 0, errors.New("write after close")
	}
	if s.err != nil {
		return 0, s.err
	}
	total := len(p)
	for len(p) > 0 {
		// Hold back a full buffer until more arrives, so the last chunk is
		// never empty unless the whole stream is.
		if len(s.buf) == chunkSize {
			if s.err = s.flush(false); s.err != nil {
				return 0, s.err
			}
		}
		n := min(chunkSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p = p[n:]
	}
	return total, nil
}

func (s *streamWriter) Close() error {
	if s.closed {
		return s.err
	}
	s.closed = true
	if s.err != nil {
		return s.err
	}
	s.err = s.flush(true)
	return s.err
}

type streamReader struct {
	r    io.Reader
	aead interface {
		Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
	}
	header []byte
	salt   []byte
	n      uint64
	cur    []byte
	done   bool
}

// NewSealedReader opens a stream made by NewSealedWriter. It checks the header
// and key ID at once; damage deeper in shows when the bad chunk is read.
func NewSealedReader(r io.Reader, key Key) (io.Reader, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	header := make([]byte, len(streamMagic)+16+saltSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, errStream
	}
	if !bytes.HasPrefix(header, []byte(streamMagic)) {
		return nil, errors.New("this is not a FamLogic backup")
	}
	if got := string(header[len(streamMagic) : len(streamMagic)+16]); got != key.ID() {
		return nil, fmt.Errorf("this backup was sealed with a different key (%s), not %s. Use the recovery kit that belongs to it", got, key.ID())
	}
	return &streamReader{r: r, aead: aead, header: header, salt: header[len(header)-saltSize:]}, nil
}

func (s *streamReader) Read(p []byte) (int, error) {
	for len(s.cur) == 0 {
		if s.done {
			return 0, io.EOF
		}
		if err := s.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, s.cur)
	s.cur = s.cur[n:]
	return n, nil
}

func (s *streamReader) next() error {
	var l [4]byte
	if _, err := io.ReadFull(s.r, l[:]); err != nil {
		return errStream // the stream ended without its last chunk
	}
	size := binary.BigEndian.Uint32(l[:])
	if size < chunkenOverhead || size > maxChunk {
		return errStream
	}
	ct := make([]byte, size)
	if _, err := io.ReadFull(s.r, ct); err != nil {
		return errStream
	}
	nonce := chunkNonce(s.salt, s.n)
	// A chunk is the last one if it opens with the last flag. Try the
	// ordinary flag first; a stream is never accepted without a last chunk.
	if pt, err := s.aead.Open(nil, nonce, ct, chunkAAD(s.header, false)); err == nil {
		s.cur = pt
	} else if pt, err := s.aead.Open(nil, nonce, ct, chunkAAD(s.header, true)); err == nil {
		s.cur = pt
		s.done = true
		// Nothing may follow the last chunk.
		var one [1]byte
		if n, _ := s.r.Read(one[:]); n != 0 {
			return errStream
		}
	} else {
		return errStream
	}
	s.n++
	return nil
}
