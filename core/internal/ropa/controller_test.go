package ropa

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func newControllerService(t *testing.T) (*ControllerService, *audit.Log) {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewControllerService(st, log)
	if err != nil {
		t.Fatal(err)
	}
	return svc, log
}

var testActor = audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}

func controllerEntries(t *testing.T, log *audit.Log) []audit.Record {
	t.Helper()
	recs, err := log.List(context.Background(), audit.Filter{Action: ActionControllerUpdate})
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestControllerFresh(t *testing.T) {
	svc, _ := newControllerService(t)
	c, err := svc.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c != (ControllerSettings{}) {
		t.Fatalf("fresh = %+v, want nothing given", c)
	}
}

// A change writes exactly one entry naming the changed fields, never
// values; saving the same values again writes none.
func TestControllerUpdateAudit(t *testing.T) {
	ctx := context.Background()
	svc, log := newControllerService(t)
	yes, no := true, false
	in := ControllerSettings{Address: "  Lindenweg 1\r\n09111 Chemnitz  ", Contact: "vorstand@example.org", DPOAppointed: &yes, DPOContact: "Dr. Daten"}
	got, err := svc.Update(ctx, testActor, in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Address != "Lindenweg 1\n09111 Chemnitz" || got.DPOContact != "Dr. Daten" || got.DPOAppointed == nil || !*got.DPOAppointed {
		t.Fatalf("stored = %+v", got)
	}
	if stored, _ := svc.Get(ctx); stored.Address != got.Address || stored.Contact != got.Contact || stored.DPOAppointed == nil || !*stored.DPOAppointed || stored.DPOContact != "Dr. Daten" {
		t.Fatalf("read back = %+v", stored)
	}
	recs := controllerEntries(t, log)
	if len(recs) != 1 {
		t.Fatalf("%d entries, want 1", len(recs))
	}
	e := recs[0]
	if e.Actor != testActor || e.Target != (audit.Target{Type: "privacy_controller", ID: "privacy_controller"}) ||
		!maps.Equal(e.Details, map[string]string{"fields": "address,contact,dpo_appointed,dpo_contact"}) {
		t.Fatalf("entry = %+v", e)
	}

	// The same values again, even with other whitespace: nothing written.
	if _, err := svc.Update(ctx, testActor, in); err != nil {
		t.Fatal(err)
	}
	if n := len(controllerEntries(t, log)); n != 1 {
		t.Fatalf("unchanged save wrote an entry: %d", n)
	}

	// No officer: the contact is dropped, both fields are named.
	got, err = svc.Update(ctx, testActor, ControllerSettings{Address: got.Address, Contact: got.Contact, DPOAppointed: &no, DPOContact: "Dr. Daten"})
	if err != nil || got.DPOContact != "" {
		t.Fatalf("no officer: %+v %v", got, err)
	}
	recs = controllerEntries(t, log)
	if len(recs) != 2 || recs[0].Details["fields"] != "dpo_appointed,dpo_contact" {
		t.Fatalf("entries = %+v", recs)
	}
	for _, r := range recs {
		for _, v := range r.Details {
			if strings.Contains(v, "Lindenweg") || strings.Contains(v, "Daten") || strings.Contains(v, "example.org") {
				t.Fatalf("value in the audit log: %+v", r)
			}
		}
	}
}

func TestControllerValidation(t *testing.T) {
	yes, no := true, false
	long := func(n int) string { return strings.Repeat("ä", n) }
	for _, c := range []struct {
		name string
		in   ControllerSettings
		want map[string]string
	}{
		{"address too long", ControllerSettings{Address: long(301)}, map[string]string{"address": CodeTooLong}},
		{"representation too long", ControllerSettings{Representation: long(301)}, map[string]string{"representation": CodeTooLong}},
		{"contact too long", ControllerSettings{Contact: long(201)}, map[string]string{"contact": CodeTooLong}},
		{"dpo contact too long", ControllerSettings{DPOAppointed: &yes, DPOContact: long(301)}, map[string]string{"dpo_contact": CodeTooLong}},
		{"control character", ControllerSettings{Address: "a\x00b", Representation: "a\tb"}, map[string]string{"address": CodeInvalidChars, "representation": CodeInvalidChars}},
		{"line break in contact", ControllerSettings{Contact: "a\nb"}, map[string]string{"contact": CodeInvalidChars}},
		{"line separator", ControllerSettings{Address: "a b"}, map[string]string{"address": CodeInvalidChars}},
		{"bidi override", ControllerSettings{Representation: "a‮b"}, map[string]string{"representation": CodeInvalidChars}},
		{"invalid utf-8", ControllerSettings{Contact: "a\xffb"}, map[string]string{"contact": CodeInvalidChars}},
		{"officer without contact", ControllerSettings{DPOAppointed: &yes, DPOContact: "  "}, map[string]string{"dpo_contact": CodeRequired}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := validateController(c.in)
			var verr *ValidationError
			if !errors.As(err, &verr) || !maps.Equal(verr.Fields, c.want) {
				t.Fatalf("err = %v, want fields %v", err, c.want)
			}
		})
	}
	for _, c := range []struct {
		name string
		in   ControllerSettings
	}{
		{"nothing", ControllerSettings{}},
		{"at the limits", ControllerSettings{Address: long(300), Representation: long(300), Contact: long(200), DPOAppointed: &yes, DPOContact: long(300)}},
		{"CRLF counted once", ControllerSettings{Address: strings.Repeat("a\r\n", 100)}},
		{"joiners", ControllerSettings{Representation: "a‍b‌c"}},
		{"long dpo contact dropped without officer", ControllerSettings{DPOAppointed: &no, DPOContact: long(400)}},
		{"dpo contact dropped while not said", ControllerSettings{DPOContact: "x\x00"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := validateController(c.in); err != nil {
				t.Fatalf("refused: %v", err)
			}
		})
	}
}

func TestControllerUpdateStoresNothingInvalid(t *testing.T) {
	ctx := context.Background()
	svc, log := newControllerService(t)
	if _, err := svc.Update(ctx, testActor, ControllerSettings{Address: "ok", Contact: strings.Repeat("x", 201)}); err == nil {
		t.Fatal("too long contact accepted")
	}
	if c, _ := svc.Get(ctx); c.Address != "" {
		t.Fatalf("partly stored: %+v", c)
	}
	if n := len(controllerEntries(t, log)); n != 0 {
		t.Fatalf("%d entries for a refused update", n)
	}
}

func TestNewControllerServiceNeedsItsParts(t *testing.T) {
	if _, err := NewControllerService(nil, nil); err == nil {
		t.Fatal("service without store and log")
	}
}
