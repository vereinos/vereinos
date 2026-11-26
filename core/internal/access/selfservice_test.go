package access

import (
	"context"
	"errors"
	"testing"
)

// selfServiceViewer is a fake SelfServiceViewer: guests and members by
// account ID; an error field fails that one method.
type selfServiceViewer struct {
	guests, members map[string]bool
	errGuest        error
	errMember       error
}

func (v selfServiceViewer) Guest(_ context.Context, id string) (bool, error) {
	return v.guests[id], v.errGuest
}

func (v selfServiceViewer) HasMember(_ context.Context, id string) (bool, error) {
	return v.members[id], v.errMember
}

func TestSelfServiceVisible(t *testing.T) {
	boom := errors.New("boom")
	// rights of the accounts play no part: SelfServiceViewer cannot even
	// ask for them.
	base := selfServiceViewer{
		guests:  map[string]bool{"tom": true},
		members: map[string]bool{"ida": true, "tom": true},
	}
	withErr := func(guest, member error) selfServiceViewer {
		v := base
		v.errGuest, v.errMember = guest, member
		return v
	}
	for _, tc := range []struct {
		name, account string
		v             selfServiceViewer
		want, err     bool
	}{
		{"member without any right", "ida", base, true, false},
		{"guest with a guest right", "tom", base, false, false},
		{"account without member, also admin", "admin", base, false, false},
		{"unknown account", "nobody", base, false, false},
		{"error of Guest", "ida", withErr(boom, nil), false, true},
		{"error of HasMember", "ida", withErr(nil, boom), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelfServiceVisible(context.Background(), tc.v, tc.account)
			if got != tc.want || (err != nil) != tc.err {
				t.Errorf("SelfServiceVisible = %v, %v; want %v, error %v", got, err, tc.want, tc.err)
			}
		})
	}
}
