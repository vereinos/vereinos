package supervisor

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func frame(typ byte, p []byte) []byte { return appendFrame(nil, typ, p) }

func size(rows, cols uint16) []byte {
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, rows), cols)
}

var initOK = frame(frameInit, []byte(`{"token":"abc.DEF-123"}`))

func TestFrameDecoder(t *testing.T) {
	cat := func(fs ...[]byte) []byte { return bytes.Join(fs, nil) }
	tooLong := make([]byte, frameHeaderLen)
	tooLong[0] = frameInput
	binary.BigEndian.PutUint32(tooLong[1:], maxFramePayload+1)
	cases := []struct {
		name string
		in   []byte
		// frames is how many frames are accepted before the error.
		frames int
		// invalid: the error is errFrame; otherwise the stream ended.
		invalid bool
	}{
		{"init, input, size", cat(initOK, frame(frameInput, []byte("ls\n")), frame(frameResize, size(24, 80))), 3, false},
		{"smallest and largest size", cat(initOK, frame(frameResize, size(1, 1)), frame(frameResize, size(500, 500))), 3, false},
		{"input of 32 KiB", cat(initOK, frame(frameInput, make([]byte, maxFramePayload))), 2, false},
		{"empty input", cat(initOK, frame(frameInput, nil)), 2, false},
		{"unknown type", cat(initOK, frame(0x07, nil)), 1, true},
		{"type 0", cat(initOK, frame(0x00, nil)), 1, true},
		{"output from the core", cat(initOK, frame(frameOutput, []byte("x"))), 1, true},
		{"end from the core", cat(initOK, frame(frameEnd, endPayload(0))), 1, true},
		{"length over 32 KiB", cat(initOK, tooLong), 1, true},
		{"input before init", cat(frame(frameInput, []byte("x")), initOK), 0, true},
		{"size before init", frame(frameResize, size(24, 80)), 0, true},
		{"second init", cat(initOK, initOK), 1, true},
		{"rows 0", cat(initOK, frame(frameResize, size(0, 80))), 1, true},
		{"columns 0", cat(initOK, frame(frameResize, size(24, 0))), 1, true},
		{"rows 501", cat(initOK, frame(frameResize, size(501, 80))), 1, true},
		{"columns 501", cat(initOK, frame(frameResize, size(24, 501))), 1, true},
		{"size with 3 bytes", cat(initOK, frame(frameResize, []byte{0, 1, 0})), 1, true},
		{"init over 1 KiB", frame(frameInit, []byte(`{"token":"`+strings.Repeat("a", maxInitPayload)+`"}`)), 0, true},
		{"init without token", frame(frameInit, []byte(`{}`)), 0, true},
		{"init with empty token", frame(frameInit, []byte(`{"token":""}`)), 0, true},
		{"init with other field", frame(frameInit, []byte(`{"token":"a","x":1}`)), 0, true},
		{"init with two objects", frame(frameInit, []byte(`{"token":"a"}{}`)), 0, true},
		{"init with space in token", frame(frameInit, []byte(`{"token":"a b"}`)), 0, true},
		{"init with newline in token", frame(frameInit, []byte(`{"token":"a\nb"}`)), 0, true},
		{"init not JSON", frame(frameInit, []byte(`token`)), 0, true},
		{"cut header", cat(initOK, []byte{frameInput, 0}), 1, false},
		{"cut payload", cat(initOK, []byte{frameInput, 0, 0, 0, 5, 'a'}), 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &frameDecoder{r: bytes.NewReader(tc.in)}
			n := 0
			var err error
			for {
				if _, err = d.next(); err != nil {
					break
				}
				n++
			}
			if n != tc.frames {
				t.Errorf("accepted %d frames, want %d (err %v)", n, tc.frames, err)
			}
			if got := errors.Is(err, errFrame); got != tc.invalid {
				t.Errorf("err %v: invalid %v, want %v", err, got, tc.invalid)
			}
		})
	}
}

func TestFrameDecoderValues(t *testing.T) {
	in := bytes.Join([][]byte{initOK, frame(frameInput, []byte("echo hi\n")), frame(frameResize, size(24, 80))}, nil)
	d := &frameDecoder{r: bytes.NewReader(in)}
	want := []clientFrame{
		{typ: frameInit, token: "abc.DEF-123"},
		{typ: frameInput, input: []byte("echo hi\n")},
		{typ: frameResize, rows: 24, cols: 80},
	}
	for i, w := range want {
		f, err := d.next()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if f.typ != w.typ || string(f.input) != string(w.input) || f.rows != w.rows || f.cols != w.cols || f.token != w.token {
			t.Errorf("frame %d: %+v, want %+v", i, f, w)
		}
	}
	if _, err := d.next(); !errors.Is(err, io.EOF) {
		t.Errorf("end: %v", err)
	}
}

func TestFrameWriterAndEnd(t *testing.T) {
	var b bytes.Buffer
	w := &frameWriter{w: &b}
	if err := w.write(frameOutput, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if err := w.write(frameEnd, endPayload(-1)); err != nil {
		t.Fatal(err)
	}
	want := []byte{frameOutput, 0, 0, 0, 2, 'h', 'i', frameEnd, 0, 0, 0, 4, 0xff, 0xff, 0xff, 0xff}
	if !bytes.Equal(b.Bytes(), want) {
		t.Errorf("% x, want % x", b.Bytes(), want)
	}
	typ, p, err := readFrame(bytes.NewReader(frame(frameEnd, endPayload(3))))
	if err != nil || typ != frameEnd || int32(binary.BigEndian.Uint32(p)) != 3 {
		t.Errorf("end frame: %x %v %v", typ, p, err)
	}
}

// FuzzFrameDecoder feeds arbitrary bytes to the decoder: it must never
// panic, never accept a frame over the limit and never accept a frame
// before the init.
func FuzzFrameDecoder(f *testing.F) {
	f.Add(initOK)
	f.Add(bytes.Join([][]byte{initOK, frame(frameInput, []byte("ls\n")), frame(frameResize, size(24, 80))}, nil))
	f.Add([]byte{frameInit, 0xff, 0xff, 0xff, 0xff})
	f.Add(frame(frameInit, []byte(`{"token":"ä"}`)))
	f.Fuzz(func(t *testing.T, data []byte) {
		d := &frameDecoder{r: bytes.NewReader(data)}
		for i := 0; ; i++ {
			fr, err := d.next()
			if err != nil {
				return
			}
			if i == 0 && fr.typ != frameInit {
				t.Fatalf("first frame %#x", fr.typ)
			}
			if i > 0 && fr.typ == frameInit {
				t.Fatal("second init accepted")
			}
			if len(fr.input) > maxFramePayload || len(fr.token) > maxInitPayload {
				t.Fatal("frame over the limit accepted")
			}
			if fr.typ == frameResize && (fr.rows < 1 || fr.rows > maxTermSize || fr.cols < 1 || fr.cols > maxTermSize) {
				t.Fatalf("size %dx%d accepted", fr.rows, fr.cols)
			}
		}
	})
}
