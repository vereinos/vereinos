package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
	_ "time/tzdata" // Europe/Berlin without the zone files of the runner image
)

// The booking suggestions of the test core for the ledger inbox of the
// treasury (modules/finanzen, F8-iii): the list of sources
// (vos-ledger-sources.v1) and the feed of a source (vos-ledger.v1), both
// behind the client secret of the module like the other back channels
// (sdk/kern-erreichen.md, "Buchungsvorschläge"). Three made-up sources:
// "spenden" answers a fixed feed, "beitraege" is listed as not reachable
// and answers every page with 503, so the treasury shows a disturbance,
// and "ehrenamt" answers two entries nobody books, so its cutoff can
// always change (F8-ii-b).
// Only the test core has these routes, never the real core. Every text
// and amount is made up and names no person.

// The modules of the made-up sources.
const (
	LedgerSpenden   = "spenden"
	LedgerBeitraege = "beitraege"
	LedgerEhrenamt  = "ehrenamt"
)

// ledgerEpoch is the epoch of the feed of spenden, ehrenamtEpoch that of
// ehrenamt; they never change.
const (
	ledgerEpoch   = "testcore-spenden-epoch-1"
	ehrenamtEpoch = "testcore-ehrenamt-epoch-1"
)

// LedgerSlots is how many projects of the browser check share the feed:
// each takes the entries of its slot (web/e2e/flows/finanzen/steps.ts).
const LedgerSlots = 4

// LedgerPerSlot is how many entries each slot has.
const LedgerPerSlot = 3

// berlin is the zone the treasury counts its days in.
var berlin = mustZone("Europe/Berlin")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic("vos-testcore: " + err.Error()) // time/tzdata is linked in
	}
	return loc
}

// ledgerName is a name in German and English.
type ledgerName struct {
	De string `json:"de"`
	En string `json:"en"`
}

// ledgerKind is a kind of entries of a source.
type ledgerKind struct {
	Kind     string     `json:"kind"`
	Name     ledgerName `json:"name"`
	Personal bool       `json:"personal"`
}

// ledgerSource is a source of vos-ledger-sources.v1.
type ledgerSource struct {
	Module    string       `json:"module"`
	Name      ledgerName   `json:"name"`
	Reachable bool         `json:"reachable"`
	Kinds     []ledgerKind `json:"kinds"`
}

// LedgerKind is the one kind of the entries of spenden.
const LedgerKind = "donations.free"

// ledgerSources are the sources, sorted by module like the core.
var ledgerSources = []ledgerSource{
	{Module: LedgerBeitraege, Name: ledgerName{"Beiträge", "Fees"}, Reachable: false,
		Kinds: []ledgerKind{{Kind: "fees.collection", Name: ledgerName{"Beitragseinzug", "Fee collection"}, Personal: true}}},
	{Module: LedgerEhrenamt, Name: ledgerName{"Ehrenamt", "Volunteering"}, Reachable: true,
		Kinds: []ledgerKind{{Kind: EhrenamtKind, Name: ledgerName{"Ehrenamtspauschalen", "Volunteer allowances"}, Personal: true}}},
	{Module: LedgerSpenden, Name: ledgerName{"Spenden", "Donations"}, Reachable: true,
		Kinds: []ledgerKind{{Kind: LedgerKind, Name: ledgerName{"Geldspenden", "Donations"}, Personal: true}}},
}

// EhrenamtKind is the one kind of the entries of ehrenamt.
const EhrenamtKind = "volunteering.allowance"

// EhrenamtEntries is the whole feed of ehrenamt on today (in
// Europe/Berlin): two payouts a few days back, never before January 1st
// of this year, so a cutoff on December 31st lies after both.
func EhrenamtEntries(today time.Time) []LedgerEntry {
	today = today.In(berlin)
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, berlin)
	out := make([]LedgerEntry, 2)
	for i := range out {
		d := time.Date(today.Year(), today.Month(), today.Day()-5*(i+1), 0, 0, 0, 0, berlin)
		if d.Before(jan1) {
			d = jan1
		}
		out[i] = LedgerEntry{Seq: int64(i + 1), ID: fmt.Sprintf("7e57c0de-0000-4000-8000-%012d", 900+i), Rev: 1, Kind: EhrenamtKind,
			Date: d.Format(time.DateOnly), Direction: "OUT", AmountCents: int64(24_000 * (i + 1)), AccountHint: "BANK", AreaHint: "IDEELL",
			CategoryHint: "volunteering", Text: fmt.Sprintf("Ehrenamtspauschale Sammelauszahlung %d", i+1), Count: 4, DocRef: fmt.Sprintf("EA-%d", i+1)}
	}
	return out
}

// LedgerEntry is an entry of vos-ledger.v1.
type LedgerEntry struct {
	Seq          int64          `json:"seq"`
	ID           string         `json:"id"`
	Rev          int            `json:"rev"`
	Kind         string         `json:"kind"`
	Date         string         `json:"date"`
	Direction    string         `json:"direction"`
	AmountCents  int64          `json:"amount_cents"`
	AccountHint  string         `json:"account_hint"`
	AreaHint     string         `json:"area_hint"`
	CategoryHint string         `json:"category_hint"`
	Text         string         `json:"text"`
	Count        int            `json:"count"`
	BankRef      map[string]any `json:"bank_ref,omitempty"`
	DocRef       string         `json:"doc_ref"`
}

// ledgerPage is a page of vos-ledger.v1.
type ledgerPage struct {
	Contract string        `json:"contract"`
	Module   string        `json:"module"`
	Epoch    string        `json:"epoch"`
	Head     int64         `json:"head"`
	Entries  []LedgerEntry `json:"entries"`
}

// LedgerSlotText is the text of entry i (from 0) of slot s: the flows
// find their rows by it.
func LedgerSlotText(s, i int) string {
	return fmt.Sprintf("Spenden-Tagessumme Sammelbox %c%d", 'A'+s, i+1)
}

// LedgerSlotCents is the amount of entry i of slot s, each its own.
func LedgerSlotCents(s, i int) int64 { return int64(10_000*(i+1) + 1_111*(s+1) + 7) }

// LedgerOldText is the text of the entry two years back, which comes in
// before any cutoff of the current year.
const LedgerOldText = "Spenden-Tagessumme Altbestand"

// LedgerEntries is the whole feed of spenden on today (in Europe/Berlin):
// seq 1 the entry two years back, then the entries of every slot, each
// at most a few days before today and never before January 1st of this
// year. The first entry of a slot carries a line_key of the bank line.
func LedgerEntries(today time.Time) []LedgerEntry {
	today = today.In(berlin)
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, berlin)
	day := func(back int) string {
		d := time.Date(today.Year(), today.Month(), today.Day()-back, 0, 0, 0, 0, berlin)
		if d.Before(jan1) {
			d = jan1
		}
		return d.Format(time.DateOnly)
	}
	entry := func(seq int64, n int, date string, cents int64, text string) LedgerEntry {
		return LedgerEntry{Seq: seq, ID: fmt.Sprintf("7e57c0de-0000-4000-8000-%012d", n), Rev: 1, Kind: LedgerKind, Date: date,
			Direction: "IN", AmountCents: cents, AccountHint: "BANK", AreaHint: "IDEELL", CategoryHint: "donations", Text: text, Count: 3,
			DocRef: fmt.Sprintf("SP-%d", n)}
	}
	old := time.Date(today.Year()-2, time.January, 15, 0, 0, 0, 0, berlin).Format(time.DateOnly)
	out := []LedgerEntry{entry(1, 99, old, 4_242, LedgerOldText)}
	for s := range LedgerSlots {
		for i := range LedgerPerSlot {
			e := entry(int64(len(out)+1), 10*(s+1)+i, day(2+i), LedgerSlotCents(s, i), LedgerSlotText(s, i))
			if i == 0 {
				e.BankRef = map[string]any{"line_key": fmt.Sprintf("tc-%c1", 'A'+s)}
			}
			out = append(out, e)
		}
	}
	return out
}

// ledgerSourcesAnswer is GET /api/v1/module/ledger.
func (tc *TestCore) ledgerSourcesAnswer(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	writeTagged(w, r, struct {
		Sources []ledgerSource `json:"sources"`
	}{ledgerSources})
}

// ledgerFeed is GET /api/v1/module/ledger/{module}?after=&limit=: the
// page of spenden or ehrenamt after after, 503 for beitraege, 404 for any
// other.
func (tc *TestCore) ledgerFeed(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	module := r.PathValue("module")
	all, epoch := LedgerEntries(tc.now()), ledgerEpoch
	switch module {
	case LedgerSpenden:
	case LedgerEhrenamt:
		all, epoch = EhrenamtEntries(tc.now()), ehrenamtEpoch
	case LedgerBeitraege:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "module_unavailable"})
		return
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	q := r.URL.Query()
	after, err1 := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, err2 := strconv.Atoi(q.Get("limit"))
	if err1 != nil || err2 != nil || after < 0 || limit < 1 || limit > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	page := ledgerPage{Contract: "vos-ledger.v1", Module: module, Epoch: epoch, Head: int64(len(all)), Entries: []LedgerEntry{}}
	for _, e := range all {
		if e.Seq > after && len(page.Entries) < limit {
			page.Entries = append(page.Entries, e)
		}
	}
	writeJSON(w, http.StatusOK, page)
}
