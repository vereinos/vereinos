package main

import (
	"errors"
	"strings"
	"testing"
)

func TestPrintConfigErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"single", errors.New("addr: bad"),
			"vos-core: invalid configuration:\n  - addr: bad\n"},
		{"nested joins become one line each",
			errors.Join(errors.New("config file x: bad"), errors.Join(errors.New("addr: bad"), errors.New("log_level: bad"))),
			"vos-core: invalid configuration:\n  - config file x: bad\n  - addr: bad\n  - log_level: bad\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			printConfigErrors(&b, tc.err)
			if b.String() != tc.want {
				t.Fatalf("got:\n%s\nwant:\n%s", b.String(), tc.want)
			}
		})
	}
}
