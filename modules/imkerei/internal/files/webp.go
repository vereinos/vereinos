package files

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

// errWebP is a WebP whose structure cannot be followed.
var errWebP = fmt.Errorf("%w: broken WebP", ErrUnsupported)

// Flags of the VP8X chunk that announce the chunks StripWebP drops.
const (
	vp8xExif = 0x08
	vp8xXMP  = 0x04
)

// StripWebP copies the WebP of src to dst without its EXIF and XMP
// chunks (GPS position, camera, time) and without anything after the
// RIFF container. The image chunks stay byte for byte; the VP8X chunk no
// longer announces Exif and XMP. The size of the container is known only
// at the end, so it is written at offset 4 of at, the file dst writes to
// from its start. A structure it cannot follow is an error wrapping
// ErrUnsupported; errors of dst and at come back as they are.
func StripWebP(dst io.Writer, at io.WriterAt, src io.Reader) error {
	r := bufio.NewReaderSize(src, copyBuffer)
	w := bufio.NewWriterSize(dst, copyBuffer)
	var head [12]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return shortAs(err, errWebP)
	}
	if !bytes.Equal(head[:4], []byte("RIFF")) || !bytes.Equal(head[8:], []byte("WEBP")) {
		return errWebP
	}
	// rest is what the container holds after "WEBP".
	rest := int64(binary.LittleEndian.Uint32(head[4:8])) - 4
	if rest < 8 || rest%2 != 0 {
		return errWebP
	}
	if _, err := w.Write(head[:]); err != nil {
		return err
	}
	var kept int64 = 4
	for first := true; rest > 0; first = false {
		var h [8]byte
		if rest < 8 {
			return errWebP
		}
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return shortAs(err, errWebP)
		}
		name := string(h[:4])
		n := int64(binary.LittleEndian.Uint32(h[4:]))
		padded := n + n%2
		if !chunkName(h[:4]) || 8+padded > rest {
			return errWebP
		}
		rest -= 8 + padded
		if name == "EXIF" || name == "XMP " {
			if err := skip(r, padded, errWebP); err != nil {
				return err
			}
			continue
		}
		if _, err := w.Write(h[:]); err != nil {
			return err
		}
		if first && name == "VP8X" && n > 0 {
			flags, err := r.ReadByte()
			if err != nil {
				return shortAs(err, errWebP)
			}
			if err := w.WriteByte(flags &^ (vp8xExif | vp8xXMP)); err != nil {
				return err
			}
			padded--
		}
		if err := copyExact(w, r, padded, errWebP); err != nil {
			return err
		}
		kept += 8 + n + n%2
	}
	if err := w.Flush(); err != nil {
		return err
	}
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(kept))
	_, err := at.WriteAt(size[:], 4)
	return err
}
