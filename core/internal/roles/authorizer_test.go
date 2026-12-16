package roles

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

// fakeIdentifier takes the principal from the X-Test-Principal header;
// without it the request is unauthenticated. The principal is fresh unless
// the request carries X-Test-Stale: 1.
type fakeIdentifier struct{ err error }

func (f fakeIdentifier) Identify(r *http.Request) (access.Principal, error) {
	if f.err != nil {
		return access.Principal{}, f.err
	}
	id := r.Header.Get("X-Test-Principal")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Stale") != "1"}, nil
}

func requestAs(principal string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if principal != "" {
		r.Header.Set("X-Test-Principal", principal)
	}
	return r
}

func staleRequestAs(principal string) *http.Request {
	r := requestAs(principal)
	r.Header.Set("X-Test-Stale", "1")
	return r
}

func TestAuthorizer(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.must(f.svc.AssignAs(f.ctx, root, acct("leser"), "lesen"))
	auth := NewAuthorizer(fakeIdentifier{}, f.svc)

	tests := []struct {
		name      string
		principal string
		stale     bool
		right     access.Right
		wantErr   error
	}{
		{"no login", "", false, access.MembersRead, access.ErrUnauthenticated},
		{"without right", acct("leser"), false, access.MembersWrite, access.ErrForbidden},
		{"without right, stale", acct("leser"), true, access.MembersWrite, access.ErrForbidden},
		{"without roles", "nobody", false, access.MembersRead, access.ErrForbidden},
		{"unknown right", acct("root"), false, "core.unknown", access.ErrForbidden},
		{"with right", acct("leser"), false, access.MembersRead, nil},
		{"with right, stale", acct("leser"), true, access.MembersRead, nil},
		{"admin", acct("root"), false, rStaendeLesen, nil},
		{"admin, stale", acct("root"), true, rStaendeLesen, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := requestAs(tt.principal)
			if tt.stale {
				req = staleRequestAs(tt.principal)
			}
			p, err := auth.Authorize(req, tt.right)
			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			// The error names exactly the checked right, and only after login.
			var fe *access.ForbiddenError
			isFE := errors.As(err, &fe)
			if isFE != (tt.wantErr == access.ErrForbidden) {
				t.Fatalf("err = %#v, *access.ForbiddenError expected: %v", err, tt.wantErr == access.ErrForbidden)
			}
			if isFE && (!slices.Equal(fe.Rights, []access.Right{tt.right}) || fe.Any) {
				t.Fatalf("missing = %+v, want [%s]", fe, tt.right)
			}
			want := access.Principal{}
			if tt.wantErr == nil {
				// Fresh passes through unchanged.
				want = access.Principal{ID: tt.principal, Fresh: !tt.stale}
			}
			if p != want {
				t.Fatalf("principal = %+v, want %+v", p, want)
			}
		})
	}
}

func TestAuthorizerPassesIdentifyErrorUnchanged(t *testing.T) {
	f := newFixture(t)
	idErr := errors.New("session store down")
	auth := NewAuthorizer(fakeIdentifier{err: idErr}, f.svc)
	if _, err := auth.Authorize(requestAs(acct("root")), access.MembersRead); err != idErr {
		t.Fatalf("err = %v, want the identifier's error", err)
	}
}

func TestAuthorizerFailsClosed(t *testing.T) {
	f := newFixture(t)
	f.setup()
	auth := NewAuthorizer(fakeIdentifier{}, f.svc)
	if err := f.st.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := auth.Authorize(requestAs(acct("root")), access.MembersRead)
	if err == nil || errors.Is(err, access.ErrForbidden) || errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("err = %v, want a check failure", err)
	}
	if p != (access.Principal{}) {
		t.Fatalf("principal = %+v, want zero", p)
	}
}

func TestNewAuthorizerPanicsOnNil(t *testing.T) {
	f := newFixture(t)
	for name, fn := range map[string]func(){
		"identifier": func() { NewAuthorizer(nil, f.svc) },
		"service":    func() { NewAuthorizer(fakeIdentifier{}, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			fn()
		})
	}
}
