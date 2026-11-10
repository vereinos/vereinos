// Package termframe is the frame format on pty.sock of a terminal, shared
// by the agent in the terminal container and the core: 1 byte type, 4
// bytes length (big endian), then the payload (docs/supervisor.md,
// "Terminal"). It uses only the standard library, so the supervisor may
// import it.
package termframe

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// Frame types.
const (
	Input  byte = 0x01
	Output byte = 0x02
	// Resize carries rows and columns, each a big-endian uint16 of 1 to
	// MaxSize.
	Resize byte = 0x03
	// Init comes first and only once: JSON {"token":"…"}.
	Init byte = 0x04
	// End carries the exit code of the shell as a big-endian int32.
	End byte = 0x05

	MaxPayload     = 32 << 10
	MaxInitPayload = 1 << 10
	MaxSize        = 500
	HeaderLen      = 5
)

// ErrInvalid marks a frame that ends the session: unknown type, too long,
// in the wrong place or with a wrong payload.
var ErrInvalid = errors.New("invalid frame")

func errorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Read reads one frame of at most MaxPayload bytes. It checks only the
// length; Decoder checks the rest.
func Read(r io.Reader) (byte, []byte, error) {
	var h [HeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > MaxPayload {
		return 0, nil, errorf("length %d over %d", n, MaxPayload)
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, err
	}
	return h[0], p, nil
}

// Append appends the frame typ with payload p to b.
func Append(b []byte, typ byte, p []byte) []byte {
	b = append(b, typ)
	b = binary.BigEndian.AppendUint32(b, uint32(len(p)))
	return append(b, p...)
}

// Frame is a checked frame the core sent to the agent.
type Frame struct {
	Type       byte
	Input      []byte
	Rows, Cols uint16
	Token      string
}

// Decoder reads the frames the core sends: Init first and once, then
// input and sizes. Any other frame is an error that ends the session.
type Decoder struct {
	R       io.Reader
	started bool
}

// Next reads and checks the next frame.
func (d *Decoder) Next() (Frame, error) {
	typ, p, err := Read(d.R)
	if err != nil {
		return Frame{}, err
	}
	if !d.started && typ != Init {
		return Frame{}, errorf("type %#02x before init", typ)
	}
	switch typ {
	case Init:
		if d.started {
			return Frame{}, errorf("second init")
		}
		d.started = true
		tok, err := ParseInit(p)
		if err != nil {
			return Frame{}, err
		}
		return Frame{Type: typ, Token: tok}, nil
	case Input:
		return Frame{Type: typ, Input: p}, nil
	case Resize:
		if len(p) != 4 {
			return Frame{}, errorf("size with %d bytes", len(p))
		}
		rows, cols := binary.BigEndian.Uint16(p), binary.BigEndian.Uint16(p[2:])
		if !ValidSize(int(rows), int(cols)) {
			return Frame{}, errorf("size out of range")
		}
		return Frame{Type: typ, Rows: rows, Cols: cols}, nil
	}
	return Frame{}, errorf("type %#02x", typ)
}

// ValidSize reports whether rows and cols are both within 1 to MaxSize.
func ValidSize(rows, cols int) bool {
	return rows >= 1 && rows <= MaxSize && cols >= 1 && cols <= MaxSize
}

// ParseInit returns the token of an init frame: JSON with exactly the
// field token, a non-empty string of visible ASCII characters.
func ParseInit(p []byte) (string, error) {
	if len(p) > MaxInitPayload {
		return "", errorf("init with %d bytes", len(p))
	}
	var in struct {
		Token *string `json:"token"`
	}
	dec := json.NewDecoder(bytes.NewReader(p))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() || in.Token == nil {
		return "", errorf("init is not {\"token\":…}")
	}
	if *in.Token == "" {
		return "", errorf("empty token")
	}
	for i := 0; i < len(*in.Token); i++ {
		if c := (*in.Token)[i]; c <= ' ' || c > '~' {
			return "", errorf("token with a character that is not visible ASCII")
		}
	}
	return *in.Token, nil
}

// InitPayload is the payload of an Init frame for token.
func InitPayload(token string) []byte {
	b, _ := json.Marshal(struct {
		Token string `json:"token"`
	}{token})
	return b
}

// ResizePayload is the payload of a Resize frame.
func ResizePayload(rows, cols uint16) []byte {
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, rows), cols)
}

// EndPayload is the payload of an End frame for exit code code.
func EndPayload(code int) []byte {
	return binary.BigEndian.AppendUint32(nil, uint32(int32(code)))
}

// Writer writes frames, one at a time; each write must finish within
// Timeout if W has a write deadline.
type Writer struct {
	W       io.Writer
	Timeout time.Duration
	mu      sync.Mutex
	buf     []byte
}

// Write writes the frame typ with payload p.
func (fw *Writer) Write(typ byte, p []byte) error {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	if d, ok := fw.W.(interface{ SetWriteDeadline(time.Time) error }); ok && fw.Timeout > 0 {
		_ = d.SetWriteDeadline(time.Now().Add(fw.Timeout))
	}
	fw.buf = Append(fw.buf[:0], typ, p)
	_, err := fw.W.Write(fw.buf)
	return err
}
