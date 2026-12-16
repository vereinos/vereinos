package modcall

import (
	"net/url"
	"testing"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

func TestClubExportTarget(t *testing.T) {
	if MaxClubExportPage != vosconform.MaxClubExportPage {
		t.Fatalf("MaxClubExportPage = %d, vosconform says %d", MaxClubExportPage, vosconform.MaxClubExportPage)
	}
	up, err := ingress.ParseUpstream("http://127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		kind, subject string
		columns       []string
		cursor, want  string
	}{
		{"hives", "s-1", []string{"apiary", "name"}, "", "/vos/club-export/hives?subject=s-1&columns=apiary,name"},
		{"hives", "a+b/c d", []string{"name"}, "c2.x~_-", "/vos/club-export/hives?subject=a%2Bb%2Fc+d&columns=name&cursor=c2.x~_-"},
		{"a/b", "s", []string{"x,y", "z&cursor=1"}, "a&b", "/vos/club-export/a%2Fb?subject=s&columns=x%2Cy,z%26cursor%3D1&cursor=a%26b"},
	}
	for _, tc := range cases {
		got := ClubExportTarget(tc.kind, tc.subject, tc.columns, tc.cursor)
		if got != tc.want {
			t.Errorf("ClubExportTarget = %s, want %s", got, tc.want)
		}
		// It goes out byte for byte, so the token fits.
		if _, err := targetURL(up, got); err != nil {
			t.Errorf("%s: %v", got, err)
		}
		u, _ := url.ParseRequestURI(got)
		if q := u.Query(); q.Get("subject") != tc.subject || q.Get("cursor") != tc.cursor || len(q["subject"]) != 1 {
			t.Errorf("%s: query %v", got, q)
		}
	}
}
