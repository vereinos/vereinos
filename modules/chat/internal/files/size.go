package files

import (
	"bytes"
	"encoding/binary"
	"image/jpeg"
	"image/png"
)

// MaxPreviewSide is the longest side a preview image may have. The
// browser makes them with 480 px; more is no preview.
const MaxPreviewSide = 2048

// PreviewSize reads width and height of a JPEG, PNG or WebP preview image
// from its header only, without decoding the pixels (PNG IHDR, JPEG SOF,
// WebP VP8/VP8L/VP8X). ok is false if the header cannot be read or a side
// is outside 1..MaxPreviewSide.
func PreviewSize(data []byte) (width, height int, ok bool) {
	typ, image := Detect(data[:min(len(data), 512)])
	if !image {
		return 0, 0, false
	}
	switch typ {
	case "image/png":
		c, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return 0, 0, false
		}
		width, height = c.Width, c.Height
	case "image/jpeg":
		c, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return 0, 0, false
		}
		width, height = c.Width, c.Height
	case "image/webp":
		width, height = webpSize(data)
	}
	if width < 1 || height < 1 || width > MaxPreviewSide || height > MaxPreviewSide {
		return 0, 0, false
	}
	return width, height, true
}

// webpSize reads the size from the first chunk of a WebP file; 0, 0 if it
// is none of the three kinds.
func webpSize(data []byte) (width, height int) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0
	}
	p := data[20:] // payload of the first chunk
	switch string(data[12:16]) {
	case "VP8 ":
		// Frame tag (3 bytes, bit 0 = 0 for a key frame), start code, then
		// 14 bits each of width and height.
		if p[0]&1 != 0 || p[3] != 0x9d || p[4] != 0x01 || p[5] != 0x2a {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(p[6:8]) & 0x3fff), int(binary.LittleEndian.Uint16(p[8:10]) & 0x3fff)
	case "VP8L":
		// Signature 0x2f, then 14 bits each of width-1 and height-1.
		if p[0] != 0x2f {
			return 0, 0
		}
		bits := binary.LittleEndian.Uint32(p[1:5])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
	case "VP8X":
		// Flags and reserved (4 bytes), then 24 bits each of width-1 and
		// height-1 of the canvas.
		return int(uint24(p[4:7])) + 1, int(uint24(p[7:10])) + 1
	}
	return 0, 0
}

func uint24(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 }
