package access

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestForbiddenIs(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"Forbidden", Forbidden(RolesRead)},
		{"ForbiddenAny", ForbiddenAny(SystemRead, ModulesManage)},
		{"wrapped", fmt.Errorf("handler: %w", Forbidden(RolesRead))},
		{"no rights", Forbidden()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !errors.Is(tt.err, ErrForbidden) {
				t.Fatalf("errors.Is(%v, ErrForbidden) = false", tt.err)
			}
			if errors.Is(tt.err, ErrUnauthenticated) {
				t.Fatalf("errors.Is(%v, ErrUnauthenticated) = true", tt.err)
			}
		})
	}
}

func TestForbiddenNormalizes(t *testing.T) {
	in := []Right{"b", "a", "a"}
	var fe *ForbiddenError
	if !errors.As(Forbidden(in...), &fe) {
		t.Fatal("not a *ForbiddenError")
	}
	if !slices.Equal(fe.Rights, []Right{"a", "b"}) || fe.Any {
		t.Fatalf("got %+v, want rights [a b] without any", fe)
	}
	if !slices.Equal(in, []Right{"b", "a", "a"}) {
		t.Fatalf("argument changed to %v", in)
	}
}

func TestWriteForbidden(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"one right", Forbidden(RolesRead), `{"error":"forbidden","rights":["core.roles.read"]}`},
		{"sorted without duplicates", Forbidden("b", "a", "a"), `{"error":"forbidden","rights":["a","b"]}`},
		{"any", ForbiddenAny(SystemRead, ModulesManage), `{"error":"forbidden","rights":["core.modules.manage","core.system.read"],"any":true}`},
		{"wrapped", fmt.Errorf("x: %w", Forbidden(RolesWrite)), `{"error":"forbidden","rights":["core.roles.write"]}`},
		{"no rights", Forbidden(), `{"error":"forbidden"}`},
		{"bare ErrForbidden", ErrForbidden, `{"error":"forbidden"}`},
		{"wrapped bare", fmt.Errorf("x: %w", ErrForbidden), `{"error":"forbidden"}`},
		{"other error", errors.New("boom"), `{"error":"forbidden"}`},
		{"nil", nil, `{"error":"forbidden"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteForbidden(rec, tt.err)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q", ct)
			}
			if got := rec.Body.String(); got != tt.want+"\n" {
				t.Fatalf("body = %s, want %s", got, tt.want)
			}
			if len(rec.Header()) != 1 {
				t.Fatalf("headers = %v, want only Content-Type", rec.Header())
			}
		})
	}
}

// rightsAuthz grants the rights it holds; unauth refuses everyone.
type rightsAuthz struct {
	held   []Right
	unauth bool
	fail   Right
}

func (a rightsAuthz) Authorize(_ *http.Request, right Right) (Principal, error) {
	switch {
	case a.unauth:
		return Principal{}, ErrUnauthenticated
	case right == a.fail:
		return Principal{}, errors.New("store down")
	case slices.Contains(a.held, right):
		return Principal{ID: "p"}, nil
	}
	return Principal{}, ErrForbidden
}

func TestAuthorizeAll(t *testing.T) {
	tests := []struct {
		name    string
		a       rightsAuthz
		rights  []Right
		want    []Right // missing rights named in the error
		wantErr error   // nil: granted, unless other
		other   bool    // another error, neither 401 nor 403
	}{
		{"all held", rightsAuthz{held: []Right{SystemRead, RolesRead}}, []Right{SystemRead, RolesRead}, nil, nil, false},
		{"second missing", rightsAuthz{held: []Right{SystemRead}}, []Right{SystemRead, RolesRead}, []Right{RolesRead}, ErrForbidden, false},
		{"first missing", rightsAuthz{held: []Right{RolesRead}}, []Right{SystemRead, RolesRead}, []Right{SystemRead}, ErrForbidden, false},
		{"both missing", rightsAuthz{}, []Right{SystemRead, RolesRead}, []Right{RolesRead, SystemRead}, ErrForbidden, false},
		{"unauthenticated", rightsAuthz{unauth: true}, []Right{SystemRead}, nil, ErrUnauthenticated, false},
		{"check failed", rightsAuthz{fail: RolesRead}, []Right{SystemRead, RolesRead}, nil, nil, true},
		{"no rights", rightsAuthz{held: []Right{SystemRead}}, nil, nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := AuthorizeAll(tt.a, httptest.NewRequest("GET", "/", nil), tt.rights...)
			if tt.other {
				if err == nil || errors.Is(err, ErrForbidden) || errors.Is(err, ErrUnauthenticated) {
					t.Fatalf("err = %v, want another error", err)
				}
				return
			}
			if tt.wantErr == nil {
				if err != nil || p.ID != "p" {
					t.Fatalf("got %+v, %v; want principal p", p, err)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if p != (Principal{}) {
				t.Fatalf("principal = %+v, want zero", p)
			}
			var fe *ForbiddenError
			if errors.As(err, &fe) != (tt.want != nil) {
				t.Fatalf("err = %v, ForbiddenError expected: %v", err, tt.want != nil)
			}
			if tt.want != nil && (!slices.Equal(fe.Rights, tt.want) || fe.Any) {
				t.Fatalf("missing = %+v, want %v", fe, tt.want)
			}
		})
	}
}

// Every 403 forbidden of the core goes through WriteForbidden, so a missing
// right is named wherever one is known. The only other writer is moduledir:
// its clients hold module permissions, not rights of a principal.
func TestNoOtherForbiddenWriter(t *testing.T) {
	allowed := map[string]bool{
		"../access/forbidden.go":    true,
		"../moduledir/moduledir.go": true,
	}
	for _, root := range []string{"..", "../../cmd/vos-core"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if bytes.Contains(src, []byte(`"forbidden"`)) && !allowed[filepath.ToSlash(path)] {
				t.Errorf(`%s writes "forbidden" itself; use access.WriteForbidden`, path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
