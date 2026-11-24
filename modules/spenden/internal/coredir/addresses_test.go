package coredir

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/fakecore"
)

// TestAddresses: 250 members are three requests of at most 100, each
// once; ok gives the address, unavailable none (AK 2).
func TestAddresses(t *testing.T) {
	ctx := context.Background()
	c, core, _ := newClient(t)
	members := make([]string, 250)
	for i := range members {
		members[i] = pseudo(fmt.Sprintf("m%03d", i))
	}
	de := "DE"
	core.SetAddress(members[7], &fakecore.Address{Street: "Lindenallee 7", PostalCode: "09112", City: "Chemnitz", Country: &de})
	core.SetAddress(members[201], &fakecore.Address{Street: "Weg 1", PostalCode: "09111", City: "Chemnitz"})
	res, err := c.Addresses(ctx, append(members, members[3]))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Requests) != 3 || res.Requests[0] != 100 || res.Requests[1] != 100 || res.Requests[2] != 50 {
		t.Fatalf("requests %v", res.Requests)
	}
	if got := core.AddressRequests(); len(got) != 3 || len(got[2]) != 50 {
		t.Fatalf("core saw %d requests", len(got))
	}
	if len(res.Found) != 2 || res.Found[members[7]].Street != "Lindenallee 7" || *res.Found[members[7]].Country != "DE" ||
		res.Found[members[201]].Country != nil {
		t.Fatalf("found %+v", res.Found)
	}
	// Nothing is cached: the same members ask again.
	if _, err := c.Addresses(ctx, members[:1]); err != nil || len(core.AddressRequests()) != 4 {
		t.Fatalf("second: %v", err)
	}
	if res, err := c.Addresses(ctx, nil); err != nil || len(res.Requests) != 0 {
		t.Fatalf("none: %+v %v", res, err)
	}
}

// TestAddressesFail: 403 is ErrForbidden, any other failure
// ErrUnavailable; what was answered before stays.
func TestAddressesFail(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusForbidden, ErrForbidden},
		{http.StatusInternalServerError, ErrUnavailable},
		{http.StatusUnauthorized, ErrUnavailable},
	} {
		c, core, _ := newClient(t)
		core.SetAddressStatus(tc.status)
		res, err := c.Addresses(ctx, []string{pseudo("a")})
		if !errors.Is(err, tc.want) || len(res.Found) != 0 || len(res.Requests) != 0 {
			t.Errorf("%d: %+v %v", tc.status, res, err)
		}
	}
	c := New(Config{CoreURL: "http://127.0.0.1:1", ClientID: "spenden", ClientSecret: "secret", Client: &http.Client{Timeout: time.Second}})
	if _, err := c.Addresses(ctx, []string{pseudo("a")}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no core: %v", err)
	}
}

// TestDecodeAddresses: an answer outside vos-address.v1 is not used.
func TestDecodeAddresses(t *testing.T) {
	a, b := pseudo("a"), pseudo("b")
	ok := `{"member":"` + a + `","status":"ok","address":{"street":"S 1","postal_code":"1","city":"C","country":null}}`
	none := `{"member":"` + b + `","status":"unavailable","address":null}`
	for _, tc := range []struct {
		name string
		body string
		ok   bool
	}{
		{"valid", `{"address_enabled":true,"addresses":[` + ok + `,` + none + `]}`, true},
		{"order", `{"address_enabled":true,"addresses":[` + none + `,` + ok + `]}`, false},
		{"missing entry", `{"address_enabled":true,"addresses":[` + ok + `]}`, false},
		{"unknown field", `{"address_enabled":true,"extra":1,"addresses":[` + ok + `,` + none + `]}`, false},
		{"no address_enabled", `{"addresses":[` + ok + `,` + none + `]}`, false},
		{"ok without address", `{"address_enabled":true,"addresses":[{"member":"` + a + `","status":"ok","address":null},` + none + `]}`, false},
		{"empty street", `{"address_enabled":true,"addresses":[{"member":"` + a + `","status":"ok","address":{"street":"","postal_code":"1","city":"C","country":null}},` + none + `]}`, false},
		{"lower country", `{"address_enabled":true,"addresses":[{"member":"` + a + `","status":"ok","address":{"street":"S","postal_code":"1","city":"C","country":"de"}},` + none + `]}`, false},
		{"other status", `{"address_enabled":true,"addresses":[{"member":"` + a + `","status":"gone","address":null},` + none + `]}`, false},
		{"text after", `{"address_enabled":true,"addresses":[` + ok + `,` + none + `]} {}`, false},
	} {
		_, err := decodeAddresses([]byte(tc.body), []string{a, b})
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// TestAddressesTooLarge: an answer over the bound is refused.
func TestAddressesTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, maxAddressBody+1))
	}))
	t.Cleanup(srv.Close)
	c := New(Config{CoreURL: srv.URL, Client: &http.Client{Timeout: time.Second}})
	if _, err := c.Addresses(context.Background(), []string{pseudo("a")}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}
