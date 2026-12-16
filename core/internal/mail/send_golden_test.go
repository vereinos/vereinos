package mail

import (
	"errors"
	"flag"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/i18n"
)

var update = flag.Bool("update", false, "write the golden files of the test mail to testdata")

var messageID = regexp.MustCompile(`(?m)^Message-ID: <[0-9a-f]{32}@`)

// TestTestMailGolden keeps the test mail byte for byte as it is; the files
// in testdata were written before the texts moved to the locale files.
func TestTestMailGolden(t *testing.T) {
	for _, tc := range []struct{ lang, golden string }{
		{"de", "de"},
		{"en", "en"},
		{"fr", "de"},
		{"", "de"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			f := newFixture(t)
			f.svc.now = func() time.Time { return time.Date(2026, 3, 7, 9, 5, 0, 0, time.UTC) }
			srv := f.server()
			f.configure(srv.start(), StartTLS)
			if err := f.svc.SendTest(t.Context(), audit.Actor{Type: audit.ActorUser, ID: "acc-" + tc.lang}, testRecipient, tc.lang); err != nil {
				t.Fatal(err)
			}
			srv.mu.Lock()
			got := messageID.ReplaceAllString(srv.data, "Message-ID: <00000000000000000000000000000000@")
			srv.mu.Unlock()
			path := filepath.Join("testdata", "testmail-"+tc.golden+".golden.eml")
			if *update && tc.lang == tc.golden {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("test mail differs from %s:\n%s", path, got)
			}
		})
	}
}

func TestTestMailTextsExist(t *testing.T) {
	for _, key := range []string{"mail.test.subject", "mail.test.body"} {
		for _, lang := range []string{"de", "en"} {
			if !i18n.Has(lang, key) {
				t.Errorf("%s.json misses %s", lang, key)
			}
		}
	}
}

// A message with an unsubscribe URL gets the headers of RFC 8058; one
// with a line break in it or without https is refused.
func TestUnsubscribeHeaders(t *testing.T) {
	from := mail.Address{Name: "Verein", Address: "verein@verein.example"}
	now := time.Date(2026, 3, 7, 9, 5, 0, 0, time.UTC)
	got, err := Format(from, Message{To: testRecipient, Subject: "Hallo", Text: "Text", Unsubscribe: "https://verein.example/api/v1/mail/unsubscribe/abc"}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"List-Unsubscribe: <https://verein.example/api/v1/mail/unsubscribe/abc>\r\n",
		"List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	plain, err := Format(from, Message{To: testRecipient, Subject: "Hallo", Text: "Text"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "List-Unsubscribe") {
		t.Error("List-Unsubscribe without an URL")
	}
	for _, u := range []string{"http://verein.example/x", "https://verein.example/x\r\nBcc: a@b.example", "https://", "https://verein.example/<x>", "mailto:a@b.example"} {
		if _, err := Format(from, Message{To: testRecipient, Subject: "Hallo", Text: "Text", Unsubscribe: u}, now); !errors.Is(err, ErrInvalidMessage) {
			t.Errorf("%q: err = %v", u, err)
		}
	}
}
