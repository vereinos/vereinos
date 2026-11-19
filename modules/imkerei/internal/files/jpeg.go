package files

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// errJPEG is a JPEG whose structure cannot be followed.
var errJPEG = fmt.Errorf("%w: broken JPEG", ErrUnsupported)

// StripJPEG copies the JPEG of src to dst without its APP1 segments
// (Exif and XMP, which hold the GPS position, the camera and the time of
// a photo) and without anything after the end of the image. The image
// data stays as it is, so the result decodes like the original. It walks
// the segments and the entropy-coded data after each start of scan, so an
// APP1 segment between the scans of a progressive JPEG goes as well. A
// structure it cannot follow is an error wrapping ErrUnsupported; errors
// of dst come back as they are.
func StripJPEG(dst io.Writer, src io.Reader) error {
	r := bufio.NewReaderSize(src, copyBuffer)
	w := bufio.NewWriterSize(dst, copyBuffer)
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil {
		return readErr(err)
	}
	if soi != [2]byte{0xff, 0xd8} {
		return errJPEG
	}
	if _, err := w.Write(soi[:]); err != nil {
		return err
	}
	// marker is the code of a marker the entropy-coded data ended with.
	var marker byte
	for {
		m := marker
		marker = 0
		if m == 0 {
			b, err := r.ReadByte()
			if err != nil {
				return readErr(err)
			}
			if b != 0xff {
				return errJPEG
			}
			if m, err = nextCode(r); err != nil {
				return err
			}
		}
		switch {
		case m == 0xd9: // end of image: what follows is dropped
			if _, err := w.Write([]byte{0xff, m}); err != nil {
				return err
			}
			return w.Flush()
		case m >= 0xd0 && m <= 0xd7 || m == 0x01: // no length
			if _, err := w.Write([]byte{0xff, m}); err != nil {
				return err
			}
			continue
		case m == 0x00 || m == 0xd8:
			return errJPEG
		}
		var l [2]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return readErr(err)
		}
		n := int64(l[0])<<8 | int64(l[1])
		if n < 2 {
			return errJPEG
		}
		if m == 0xe1 {
			if _, err := r.Discard(int(n - 2)); err != nil {
				return readErr(err)
			}
			continue
		}
		if _, err := w.Write([]byte{0xff, m, l[0], l[1]}); err != nil {
			return err
		}
		if err := copyN(w, r, n-2); err != nil {
			return err
		}
		if m == 0xda {
			var err error
			if marker, err = copyScan(w, r); err != nil {
				return err
			}
		}
	}
}

// nextCode reads the code of a marker after its 0xff, skipping fill
// bytes (more 0xff).
func nextCode(r *bufio.Reader) (byte, error) {
	for {
		c, err := r.ReadByte()
		if err != nil {
			return 0, readErr(err)
		}
		if c != 0xff {
			return c, nil
		}
	}
}

// copyN copies n bytes of a segment; a short source is a broken JPEG.
func copyN(w *bufio.Writer, r *bufio.Reader, n int64) error {
	k, err := io.CopyN(w, r, n)
	if k == n {
		return nil
	}
	if err == nil {
		return errJPEG
	}
	return readErr(err)
}

// readErr makes the end of src a broken JPEG; other errors (a request
// too large, a write error) stay as they are.
func readErr(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errJPEG
	}
	return err
}

// copyScan copies entropy-coded data up to the next marker and returns
// its code: 0xff 0x00 (a stuffed 0xff) and restart markers belong to the
// data.
func copyScan(w *bufio.Writer, r *bufio.Reader) (byte, error) {
	for {
		chunk, err := r.ReadSlice(0xff)
		if errors.Is(err, bufio.ErrBufferFull) {
			if _, err := w.Write(chunk); err != nil {
				return 0, err
			}
			continue
		}
		if err != nil {
			return 0, readErr(err)
		}
		if _, err := w.Write(chunk[:len(chunk)-1]); err != nil {
			return 0, err
		}
		c, err := nextCode(r)
		if err != nil {
			return 0, err
		}
		if c == 0x00 || c >= 0xd0 && c <= 0xd7 {
			if _, err := w.Write([]byte{0xff, c}); err != nil {
				return 0, err
			}
			continue
		}
		return c, nil
	}
}
