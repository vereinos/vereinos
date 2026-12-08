package mail

import (
	"bytes"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"
)

func ptr(s string) *string { return &s }

func validInput() Input {
	return Input{Host: "smtp.verein.example", Port: 587, Security: StartTLS, Username: testUser,
		SenderAddress: "vorstand@verein.example", SenderName: "Vorstand", Password: ptr(testPassword)}
}

func TestPasswordStoredEncrypted(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Get(t.Context()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Get before setup: %v", err)
	}
	s, err := f.svc.Update(t.Context(), actor, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if !s.PasswordSet {
		t.Error("PasswordSet false after Update with password")
	}
	var enc []byte
	if err := f.svc.st.DB().QueryRowContext(t.Context(), `SELECT password_enc FROM mail_settings`).Scan(&enc); err != nil {
		t.Fatal(err)
	}
	if len(enc) == 0 || bytes.Contains(enc, []byte(testPassword)) {
		t.Errorf("password_enc holds the plain password or nothing (%d bytes)", len(enc))
	}
	got, err := f.svc.Get(t.Context())
	if err != nil || !got.PasswordSet || got.Host != "smtp.verein.example" {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	// Same row, another core key: not decryptable, counts as not set.
	other, err := New(f.svc.st, f.log, Options{Key: testKey(2), Logger: slog.New(slog.NewTextHandler(f.logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	got, err = other.Get(t.Context())
	if err != nil || got.PasswordSet {
		t.Fatalf("other key: %+v, %v", got, err)
	}
	if !strings.Contains(f.logs.String(), "cannot be decrypted") || strings.Contains(f.logs.String(), testPassword) {
		t.Errorf("log: %s", f.logs)
	}
}

func TestUpdateKeepsPasswordAndAudits(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Update(t.Context(), actor, validInput()); err != nil {
		t.Fatal(err)
	}
	in := validInput()
	in.Password = nil
	in.Host = "mail.verein.example"
	in.Port = 465
	in.Security = TLS
	s, err := f.svc.Update(t.Context(), actor, in)
	if err != nil || !s.PasswordSet {
		t.Fatalf("Update without password: %+v, %v", s, err)
	}
	// Nothing changed: no entry.
	if _, err := f.svc.Update(t.Context(), actor, in); err != nil {
		t.Fatal(err)
	}
	recs := f.entries(ActionUpdate)
	if len(recs) != 2 {
		t.Fatalf("%d entries, want 2", len(recs))
	}
	if got := recs[0].Details["fields"]; got != "host,port,security" {
		t.Errorf("fields = %q", got)
	}
	if got := recs[1].Details["fields"]; got != "host,port,security,username,sender_address,sender_name,password" {
		t.Errorf("first fields = %q", got)
	}
	for _, r := range recs {
		for v := range maps.Values(r.Details) {
			for _, secret := range []string{testPassword, testUser, "vorstand@", "verein.example"} {
				if strings.Contains(v, secret) {
					t.Errorf("audit details carry a value: %v", r.Details)
				}
			}
		}
	}

	// Removing the login drops the password.
	in.Username = ""
	s, err = f.svc.Update(t.Context(), actor, in)
	if err != nil || s.PasswordSet {
		t.Fatalf("without login: %+v, %v", s, err)
	}
	if got := f.entries(ActionUpdate)[0].Details["fields"]; got != "username,password" {
		t.Errorf("fields = %q", got)
	}
	// A login again needs a password.
	in.Username = testUser
	var verr *ValidationError
	if _, err := f.svc.Update(t.Context(), actor, in); !errors.As(err, &verr) || verr.Fields["password"] != CodeRequired {
		t.Fatalf("login without password: %v", err)
	}
}

func TestDelete(t *testing.T) {
	f := newFixture(t)
	if err := f.svc.Delete(t.Context(), actor); err != nil {
		t.Fatal(err)
	}
	if n := len(f.entries(ActionDelete)); n != 0 {
		t.Errorf("delete without settings audited %d times", n)
	}
	if _, err := f.svc.Update(t.Context(), actor, validInput()); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(t.Context(), actor); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.svc.st.DB().QueryRowContext(t.Context(), `SELECT count(*) FROM mail_settings`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows = %d, %v", n, err)
	}
	if _, err := f.svc.Get(t.Context()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Get after delete: %v", err)
	}
	if n := len(f.entries(ActionDelete)); n != 1 {
		t.Errorf("%d delete entries", n)
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edit  func(*Input)
		field string
		code  string
	}{
		{"host missing", func(i *Input) { i.Host = " " }, "host", CodeRequired},
		{"host too long", func(i *Input) { i.Host = strings.Repeat("a.", 127) + "de" }, "host", CodeTooLong},
		{"host with port", func(i *Input) { i.Host = "smtp.example:25" }, "host", CodeInvalid},
		{"host with path", func(i *Input) { i.Host = "smtp.example/x" }, "host", CodeInvalid},
		{"host with line break", func(i *Input) { i.Host = "smtp\r\n.example" }, "host", CodeInvalid},
		{"host with zone", func(i *Input) { i.Host = "fe80::1%eth0" }, "host", CodeInvalid},
		{"port 0", func(i *Input) { i.Port = 0 }, "port", CodeInvalid},
		{"port too big", func(i *Input) { i.Port = 65536 }, "port", CodeInvalid},
		{"security missing", func(i *Input) { i.Security = "" }, "security", CodeRequired},
		{"security plain", func(i *Input) { i.Security = "none" }, "security", CodeInvalid},
		{"username too long", func(i *Input) { i.Username = strings.Repeat("u", 255) }, "username", CodeTooLong},
		{"username line break", func(i *Input) { i.Username = "a\nb" }, "username", CodeInvalidChars},
		{"sender missing", func(i *Input) { i.SenderAddress = "" }, "sender_address", CodeRequired},
		{"sender with name", func(i *Input) { i.SenderAddress = "Vorstand <v@verein.example>" }, "sender_address", CodeInvalidChars},
		{"sender line break", func(i *Input) { i.SenderAddress = "v@verein.example\r\nBcc: x@y.z" }, "sender_address", CodeInvalidChars},
		{"sender no domain", func(i *Input) { i.SenderAddress = "vorstand" }, "sender_address", CodeInvalid},
		{"sender umlaut", func(i *Input) { i.SenderAddress = "müller@verein.example" }, "sender_address", CodeInvalidChars},
		{"sender too long", func(i *Input) { i.SenderAddress = strings.Repeat("a", 250) + "@example.org" }, "sender_address", CodeTooLong},
		{"name too long", func(i *Input) { i.SenderName = strings.Repeat("ü", 101) }, "sender_name", CodeTooLong},
		{"name control", func(i *Input) { i.SenderName = "Vor\nstand" }, "sender_name", CodeInvalidChars},
		{"password empty", func(i *Input) { i.Password = ptr("") }, "password", CodeRequired},
		{"password too long", func(i *Input) { i.Password = ptr(strings.Repeat("p", 1025)) }, "password", CodeTooLong},
		{"password NUL", func(i *Input) { i.Password = ptr("a\x00b") }, "password", CodeInvalidChars},
		{"password without login", func(i *Input) { i.Username = "" }, "password", CodeInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := validInput()
			tc.edit(&in)
			_, err := validate(in)
			var verr *ValidationError
			if !errors.As(err, &verr) || verr.Fields[tc.field] != tc.code || len(verr.Fields) != 1 {
				t.Fatalf("err = %v (%v), want %s=%s", err, verr, tc.field, tc.code)
			}
			if strings.Contains(err.Error(), testPassword) {
				t.Error("error carries the password")
			}
		})
	}
	for _, host := range []string{"SMTP.Verein.Example", "192.0.2.10", "2001:db8::25", "localhost"} {
		in := validInput()
		in.Host = host
		if _, err := validate(in); err != nil {
			t.Errorf("host %q: %v", host, err)
		}
	}
	in := validInput()
	in.Host = " SMTP.Verein.Example "
	out, _ := validate(in)
	if out.Host != "smtp.verein.example" {
		t.Errorf("host = %q", out.Host)
	}
}

func TestTestLimiter(t *testing.T) {
	now := time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC)
	l := newTestLimiter(func() time.Time { return now })
	for i := range testPerAccountPerHour {
		if ok, _ := l.allow("a"); !ok {
			t.Fatalf("test %d refused", i+1)
		}
	}
	ok, wait := l.allow("a")
	if ok || wait <= 0 || wait > time.Hour {
		t.Fatalf("sixth: ok=%v wait=%v", ok, wait)
	}
	// 20 overall: three more accounts with five each fill it.
	for _, acc := range []string{"b", "c", "d"} {
		for range testPerAccountPerHour {
			if ok, _ := l.allow(acc); !ok {
				t.Fatalf("%s refused early", acc)
			}
		}
	}
	if ok, _ := l.allow("e"); ok {
		t.Fatal("21st test mail allowed")
	}
	now = now.Add(time.Hour)
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("not refilled after an hour")
	}
}

func TestNewNeedsKey(t *testing.T) {
	f := newFixture(t)
	if _, err := New(f.svc.st, f.log, Options{Key: []byte("short")}); err == nil {
		t.Error("short key accepted")
	}
	if _, err := New(nil, f.log, Options{Key: testKey(1)}); err == nil {
		t.Error("nil store accepted")
	}
}
