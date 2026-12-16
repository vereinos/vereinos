package main

import (
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/version"
)

func TestPrintVersion(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"version"}, true},
		{[]string{"--version"}, true},
		{nil, false},
		{[]string{"version", "x"}, false},
		{[]string{"-version"}, false},
		{[]string{"serve", "--version"}, false},
		{[]string{"list"}, false},
	}
	for _, tc := range cases {
		var b strings.Builder
		got := printVersion(tc.args, &b)
		want := ""
		if tc.want {
			want = version.Version + "\n"
		}
		if got != tc.want || b.String() != want {
			t.Errorf("printVersion(%q) = %v, %q; want %v, %q", tc.args, got, b.String(), tc.want, want)
		}
	}
}
