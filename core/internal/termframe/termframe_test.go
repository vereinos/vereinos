package termframe

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func frame(typ byte, p []byte) []byte { return Append(nil, typ, p) }

func size(rows, cols uint16) []byte { return ResizePayload(rows, cols) }

var initOK = frame(Init, []byte(`{"token":"abc.DEF-123"}`))

func TestFrameDecoder(t *testing.T) {
	cat := func(fs ...[]byte) []byte { return bytes.Join(fs, nil) }
	tooLong := make([]byte, HeaderLen)
	tooLong[0] = Input
	binary.BigEndian.PutUint32(tooLong[1:], MaxPayload+1)
	cases := []struct {
		name string
		in   []byte
		// frames is how many frames are accepted before the error.
		frames int
		// invalid: the error is ErrInvalid; otherwise the stream ended.
		invalid bool
	}{
		{"init, input, size", cat(initOK, frame(Input, []byte("ls\n")), frame(Resize, size(24, 80))), 3, false},
		{"smallest and largest size", cat(initOK, frame(Resize, size(1, 1)), frame(Resize, size(500, 500))), 3, false},
		{"input of 32 KiB", cat(initOK, frame(Input, make([]byte, MaxPayload))), 2, false},
		{"empty input", cat(initOK, frame(Input, nil)), 2, false},
		{"unknown type", cat(initOK, frame(0x07, nil)), 1, true},
		{"type 0", cat(initOK, frame(0x00, nil)), 1, true},
		{"output from the core", cat(initOK, frame(Output, []byte("x"))), 1, true},
		{"end from the core", cat(initOK, frame(End, EndPayload(0))), 1, true},
		{"length over 32 KiB", cat(initOK, tooLong), 1, true},
		{"input before init", cat(frame(Input, []byte("x")), initOK), 0, true},
		{"size before init", frame(Resize, size(24, 80)), 0, true},
		{"second init", cat(initOK, initOK), 1, true},
		{"rows 0", cat(initOK, frame(Resize, size(0, 80))), 1, true},
		{"columns 0", cat(initOK, frame(Resize, size(24, 0))), 1, true},
		{"rows 501", cat(initOK, frame(Resize, size(501, 80))), 1, true},
		{"columns 501", cat(initOK, frame(Resize, size(24, 501))), 1, true},
		{"size with 3 bytes", cat(initOK, frame(Resize, []byte{0, 1, 0})), 1, true},
		{"init over 1 KiB", frame(Init, []byte(`{"token":"`+strings.Repeat("a", MaxInitPayload)+`"}`)), 0, true},
		{"init without token", frame(Init, []byte(`{}`)), 0, true},
		{"init with empty token", frame(Init, []byte(`{"token":""}`)), 0, true},
		{"init with other field", frame(Init, []byte(`{"token":"a","x":1}`)), 0, true},
		{"init with two objects", frame(Init, []byte(`{"token":"a"}{}`)), 0, true},
		{"init with space in token", frame(Init, []byte(`{"token":"a b"}`)), 0, true},
		{"init with newline in token", frame(Init, []byte(`{"token":"a\nb"}`)), 0, true},
		{"init not JSON", frame(Init, []byte(`token`)), 0, true},
		{"cut header", cat(initOK, []byte{Input, 0}), 1, false},
		{"cut payload", cat(initOK, []byte{Input, 0, 0, 0, 5, 'a'}), 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &Decoder{R: bytes.NewReader(tc.in)}
			n := 0
			var err error
			for {
				if _, err = d.Next(); err != nil {
					break
				}
				n++
			}
			if n != tc.frames {
				t.Errorf("accepted %d frames, want %d (err %v)", n, tc.frames, err)
			}
			if got := errors.Is(err, ErrInvalid); got != tc.invalid {
				t.Errorf("err %v: invalid %v, want %v", err, got, tc.invalid)
			}
		})
	}
}

func TestFrameDecoderValues(t *testing.T) {
	in := bytes.Join([][]byte{initOK, frame(Input, []byte("echo hi\n")), frame(Resize, size(24, 80))}, nil)
	d := &Decoder{R: bytes.NewReader(in)}
	want := []Frame{
		{Type: Init, Token: "abc.DEF-123"},
		{Type: Input, Input: []byte("echo hi\n")},
		{Type: Resize, Rows: 24, Cols: 80},
	}
	for i, w := range want {
		f, err := d.Next()
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if f.Type != w.Type || string(f.Input) != string(w.Input) || f.Rows != w.Rows || f.Cols != w.Cols || f.Token != w.Token {
			t.Errorf("frame %d: %+v, want %+v", i, f, w)
		}
	}
	if _, err := d.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("end: %v", err)
	}
}

func TestFrameWriterAndEnd(t *testing.T) {
	var b bytes.Buffer
	w := &Writer{W: &b}
	if err := w.Write(Output, []byte("hi")); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(End, EndPayload(-1)); err != nil {
		t.Fatal(err)
	}
	want := []byte{Output, 0, 0, 0, 2, 'h', 'i', End, 0, 0, 0, 4, 0xff, 0xff, 0xff, 0xff}
	if !bytes.Equal(b.Bytes(), want) {
		t.Errorf("% x, want % x", b.Bytes(), want)
	}
	typ, p, err := Read(bytes.NewReader(frame(End, EndPayload(3))))
	if err != nil || typ != End || int32(binary.BigEndian.Uint32(p)) != 3 {
		t.Errorf("end frame: %x %v %v", typ, p, err)
	}
}

func TestInitPayload(t *testing.T) {
	for _, tok := range []string{"abc.DEF-123", "a", strings.Repeat("x", 43)} {
		got, err := ParseInit(InitPayload(tok))
		if err != nil || got != tok {
			t.Errorf("%q: %q, %v", tok, got, err)
		}
	}
}

func TestValidSize(t *testing.T) {
	cases := []struct {
		rows, cols int
		ok         bool
	}{{1, 1, true}, {500, 500, true}, {24, 80, true}, {0, 80, false}, {24, 0, false}, {501, 1, false}, {1, 501, false}, {-1, 5, false}}
	for _, tc := range cases {
		if got := ValidSize(tc.rows, tc.cols); got != tc.ok {
			t.Errorf("%dx%d: %v", tc.rows, tc.cols, got)
		}
	}
}

// FuzzFrameDecoder feeds arbitrary bytes to the decoder: it must never
// panic, never accept a frame over the limit and never accept a frame
// before the init.
func FuzzFrameDecoder(f *testing.F) {
	f.Add(initOK)
	f.Add(bytes.Join([][]byte{initOK, frame(Input, []byte("ls\n")), frame(Resize, size(24, 80))}, nil))
	f.Add([]byte{Init, 0xff, 0xff, 0xff, 0xff})
	f.Add(frame(Init, []byte(`{"token":"ä"}`)))
	f.Fuzz(func(t *testing.T, data []byte) {
		d := &Decoder{R: bytes.NewReader(data)}
		for i := 0; ; i++ {
			fr, err := d.Next()
			if err != nil {
				return
			}
			if i == 0 && fr.Type != Init {
				t.Fatalf("first frame %#x", fr.Type)
			}
			if i > 0 && fr.Type == Init {
				t.Fatal("second init accepted")
			}
			if len(fr.Input) > MaxPayload || len(fr.Token) > MaxInitPayload {
				t.Fatal("frame over the limit accepted")
			}
			if fr.Type == Resize && (fr.Rows < 1 || fr.Rows > MaxSize || fr.Cols < 1 || fr.Cols > MaxSize) {
				t.Fatalf("size %dx%d accepted", fr.Rows, fr.Cols)
			}
		}
	})
}
