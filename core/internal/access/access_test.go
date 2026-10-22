package access

import (
	"errors"
	"net/http/httptest"
	"testing"
)

func TestDenyAll(t *testing.T) {
	for _, right := range []Right{MembersRead, MembersWrite, "anything"} {
		t.Run(string(right), func(t *testing.T) {
			p, err := DenyAll{}.Authorize(httptest.NewRequest("GET", "/", nil), right)
			if !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("err = %v, want ErrUnauthenticated", err)
			}
			if p != (Principal{}) {
				t.Fatalf("principal = %+v, want zero", p)
			}
		})
	}
}

func TestRightNames(t *testing.T) {
	if MembersRead != "core.members.read" || MembersWrite != "core.members.write" {
		t.Fatalf("right names changed: %q, %q", MembersRead, MembersWrite)
	}
}
