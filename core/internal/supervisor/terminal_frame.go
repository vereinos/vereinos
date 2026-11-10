package supervisor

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

// Frames on pty.sock of a terminal: 1 byte type, 4 bytes length (big
// endian), then the payload (docs/supervisor.md, "Terminal").
const (
	frameInput  byte = 0x01
	frameOutput byte = 0x02
	// frameResize carries rows and columns, each a big-endian uint16 of
	// 1 to maxTermSize.
	frameResize byte = 0x03
	// frameInit comes first and only once: JSON {"token":"…"}.
	frameInit byte = 0x04
	// frameEnd carries the exit code of the shell as a big-endian int32.
	frameEnd byte = 0x05

	maxFramePayload = 32 << 10
	maxInitPayload  = 1 << 10
	maxTermSize     = 500
	frameHeaderLen  = 5
)

// errFrame marks a frame that ends the session: unknown type, too long,
// in the wrong place or with a wrong payload.
var errFrame = errors.New("invalid frame")

func frameErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errFrame, fmt.Sprintf(format, args...))
}

// readFrame reads one frame of at most maxFramePayload bytes. It checks
// only the length; frameDecoder checks the rest.
func readFrame(r io.Reader) (byte, []byte, error) {
	var h [frameHeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > maxFramePayload {
		return 0, nil, frameErrorf("length %d over %d", n, maxFramePayload)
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

// appendFrame appends the frame typ with payload p to b.
func appendFrame(b []byte, typ byte, p []byte) []byte {
	b = append(b, typ)
	b = binary.BigEndian.AppendUint32(b, uint32(len(p)))
	return append(b, p...)
}

// clientFrame is a checked frame the core sent to the agent.
type clientFrame struct {
	typ        byte
	input      []byte
	rows, cols uint16
	token      string
}

// frameDecoder reads the frames the core sends: Init first and once, then
// input and sizes. Any other frame is an error that ends the session.
type frameDecoder struct {
	r       io.Reader
	started bool
}

func (d *frameDecoder) next() (clientFrame, error) {
	typ, p, err := readFrame(d.r)
	if err != nil {
		return clientFrame{}, err
	}
	if !d.started && typ != frameInit {
		return clientFrame{}, frameErrorf("type %#02x before init", typ)
	}
	switch typ {
	case frameInit:
		if d.started {
			return clientFrame{}, frameErrorf("second init")
		}
		d.started = true
		tok, err := parseInit(p)
		if err != nil {
			return clientFrame{}, err
		}
		return clientFrame{typ: typ, token: tok}, nil
	case frameInput:
		return clientFrame{typ: typ, input: p}, nil
	case frameResize:
		if len(p) != 4 {
			return clientFrame{}, frameErrorf("size with %d bytes", len(p))
		}
		rows, cols := binary.BigEndian.Uint16(p), binary.BigEndian.Uint16(p[2:])
		if rows < 1 || rows > maxTermSize || cols < 1 || cols > maxTermSize {
			return clientFrame{}, frameErrorf("size out of range")
		}
		return clientFrame{typ: typ, rows: rows, cols: cols}, nil
	}
	return clientFrame{}, frameErrorf("type %#02x", typ)
}

// parseInit returns the token of an init frame: JSON with exactly the
// field token, a non-empty string of visible ASCII characters.
func parseInit(p []byte) (string, error) {
	if len(p) > maxInitPayload {
		return "", frameErrorf("init with %d bytes", len(p))
	}
	var in struct {
		Token *string `json:"token"`
	}
	dec := json.NewDecoder(bytes.NewReader(p))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() || in.Token == nil {
		return "", frameErrorf("init is not {\"token\":…}")
	}
	if *in.Token == "" {
		return "", frameErrorf("empty token")
	}
	for i := 0; i < len(*in.Token); i++ {
		if c := (*in.Token)[i]; c <= ' ' || c > '~' {
			return "", frameErrorf("token with a character that is not visible ASCII")
		}
	}
	return *in.Token, nil
}

// frameWriter writes frames to the core, one at a time; each write must
// finish within timeout.
type frameWriter struct {
	mu      sync.Mutex
	w       io.Writer
	timeout time.Duration
	buf     []byte
}

func (fw *frameWriter) write(typ byte, p []byte) error {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	if d, ok := fw.w.(interface{ SetWriteDeadline(time.Time) error }); ok && fw.timeout > 0 {
		_ = d.SetWriteDeadline(time.Now().Add(fw.timeout))
	}
	fw.buf = appendFrame(fw.buf[:0], typ, p)
	_, err := fw.w.Write(fw.buf)
	return err
}

// endPayload is the payload of frameEnd for exit code code.
func endPayload(code int) []byte {
	return binary.BigEndian.AppendUint32(nil, uint32(int32(code)))
}
