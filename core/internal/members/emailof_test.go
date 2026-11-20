package members

import (
	"testing"
)

func TestEmailOf(t *testing.T) {
	svc, _, _ := newService(t, 10, "2026-11-19")
	ctx := t.Context()
	if _, err := svc.SetFields(ctx, testActor, []string{FieldEmail}, false, true); err != nil {
		t.Fatal(err)
	}
	with, err := svc.Create(ctx, testActor, NewMember{GivenName: "Erika", FamilyName: "Mustermann", JoinedOn: "2020-01-01",
		Optional: map[string]string{FieldEmail: "erika@Example.ORG"}})
	if err != nil {
		t.Fatal(err)
	}
	without := mustCreate(t, svc, "Max", "Muster", "2020-01-01")

	for _, tc := range []struct {
		name, id, want string
	}{
		{"set", with.ID, "erika@example.org"},
		{"empty", without.ID, ""},
		{"unknown", "aaaaaaaa-0000-4000-8000-00000000ffff", ""},
		{"malformed", "x", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.EmailOf(ctx, tc.id)
			if err != nil || got != tc.want {
				t.Fatalf("EmailOf = %q, %v; want %q", got, err, tc.want)
			}
		})
	}

	// Turning the field off erases the values; even a value left in the
	// column would not be read while the field is off.
	if _, err := svc.st.DB().Exec(`UPDATE member_field_config SET fields = '' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.EmailOf(ctx, with.ID); err != nil || got != "" {
		t.Fatalf("field off: EmailOf = %q, %v", got, err)
	}
}
