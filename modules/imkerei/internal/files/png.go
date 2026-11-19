package files

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// errPNG is a PNG whose structure cannot be followed.
var errPNG = fmt.Errorf("%w: broken PNG", ErrUnsupported)

var pngSignature = [8]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// pngMetadata are the chunks StripPNG drops: Exif, text (XMP sits in an
// iTXt chunk) and the time of the last change. All are ancillary, the
// image does not need them.
var pngMetadata = map[string]bool{"eXIf": true, "tEXt": true, "zTXt": true, "iTXt": true, "tIME": true}

// StripPNG copies the PNG of src to dst without its metadata chunks
// (pngMetadata: Exif with the GPS position, XMP, comments) and without
// anything after IEND. Every chunk carries its own checksum, so the rest
// stays byte for byte. A structure it cannot follow is an error wrapping
// ErrUnsupported; errors of dst come back as they are.
func StripPNG(dst io.Writer, src io.Reader) error {
	r := bufio.NewReaderSize(src, copyBuffer)
	w := bufio.NewWriterSize(dst, copyBuffer)
	var sig [8]byte
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return shortAs(err, errPNG)
	}
	if sig != pngSignature {
		return errPNG
	}
	if _, err := w.Write(sig[:]); err != nil {
		return err
	}
	for {
		var h [8]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return shortAs(err, errPNG)
		}
		n := int64(binary.BigEndian.Uint32(h[:4]))
		typ := string(h[4:])
		if n > 1<<31-1 || !chunkName(h[4:]) {
			return errPNG
		}
		// The data and the CRC after it.
		if pngMetadata[typ] {
			if err := skip(r, n+4, errPNG); err != nil {
				return err
			}
			continue
		}
		if _, err := w.Write(h[:]); err != nil {
			return err
		}
		if err := copyExact(w, r, n+4, errPNG); err != nil {
			return err
		}
		if typ == "IEND" {
			return w.Flush()
		}
	}
}

// chunkName reports four ASCII letters, the name of a PNG chunk or a
// RIFF chunk of WebP (which may also hold a space or digits).
func chunkName(b []byte) bool {
	for _, c := range b {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == ' ') {
			return false
		}
	}
	return true
}

// copyExact copies n bytes; a short source is broken.
func copyExact(w io.Writer, r io.Reader, n int64, broken error) error {
	k, err := io.CopyN(w, r, n)
	if k == n {
		return nil
	}
	if err == nil {
		return broken
	}
	return shortAs(err, broken)
}

// skip drops n bytes; a short source is broken.
func skip(r io.Reader, n int64, broken error) error {
	return copyExact(io.Discard, r, n, broken)
}

// shortAs makes the end of src broken; other errors (a request too
// large, a write error) stay as they are.
func shortAs(err, broken error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return broken
	}
	return err
}
