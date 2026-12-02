package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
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
// always change (F8-ii-b). POST /testcore/ledger/advance appends the
// rows of linking and the guided reversal to spenden (F8-iii-b).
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
	Reverses     string         `json:"reverses,omitempty"`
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
	all, epoch := tc.spendenFeed(), ledgerEpoch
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

// The rows of a slot for linking and the guided reversal (F8-iii-b): G is
// booked and then changed by the source, R booked and then reversed by
// it, L has the amount of a booking by hand near its day (a possible
// duplicate), S that of a booking by hand 20 days after its day (found
// only by searching). Step 2 also brings a second revision of L with the
// same amount: L stays linked, and its link can no longer be removed
// (F8-ii-e).
const (
	LedgerChanged  = 'G'
	LedgerReversed = 'R'
	LedgerNear     = 'L'
	LedgerSearch   = 'S'
)

// ledgerMatchRows are the rows of step 1, in this order, with the days
// back from today.
var ledgerMatchRows = []struct {
	row  byte
	back int
}{{LedgerChanged, 2}, {LedgerReversed, 2}, {LedgerNear, 3}, {LedgerSearch, 22}}

// LedgerMatchText is the text of row (LedgerChanged …) of slot s; the
// second revision of G ends in " neu", the reversal of R in " Storno".
func LedgerMatchText(s int, row byte) string {
	return fmt.Sprintf("Spenden-Abgleich %c%c", 'A'+s, row)
}

// LedgerMatchCents is the amount of row of slot s, each its own and none
// of LedgerSlotCents; LedgerChangedCents that of the second revision of G.
func LedgerMatchCents(s int, row byte) int64 {
	return 50_000 + 1_000*int64(strings.IndexByte("GRLS", row)+1) + 10*int64(s) + 3
}

// LedgerChangedCents is the amount of the second revision of G of slot s.
func LedgerChangedCents(s int) int64 { return LedgerMatchCents(s, LedgerChanged) + 500 }

// LedgerStep is one call of POST /testcore/ledger/advance.
type LedgerStep struct {
	Slot int `json:"slot"`
	Step int `json:"step"`
}

// ledgerMatchID is the ID of row of slot s; the reversal of R is 'X'.
func ledgerMatchID(s int, row byte) string {
	return fmt.Sprintf("7e57c0de-0000-4000-8000-%012d", 100*(s+1)+strings.IndexByte("GRLSX", row)+1)
}

// LedgerFeed is the whole feed of spenden on today after the steps, in
// the order they were called: LedgerEntries, then per step 1 of a slot
// the rows G, R, L and S, per step 2 the second revision of G, the
// reversal of R and the second revision of L, each with the next seq.
func LedgerFeed(today time.Time, steps []LedgerStep) []LedgerEntry {
	out := LedgerEntries(today)
	today = today.In(berlin)
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, berlin)
	day := func(back int) string {
		d := time.Date(today.Year(), today.Month(), today.Day()-back, 0, 0, 0, 0, berlin)
		if d.Before(jan1) {
			d = jan1
		}
		return d.Format(time.DateOnly)
	}
	entry := func(s int, row byte, date string) LedgerEntry {
		return LedgerEntry{Seq: int64(len(out) + 1), ID: ledgerMatchID(s, row), Rev: 1, Kind: LedgerKind, Date: date, Direction: "IN",
			AmountCents: LedgerMatchCents(s, row), AccountHint: "BANK", AreaHint: "IDEELL", CategoryHint: "donations",
			Text: LedgerMatchText(s, row), Count: 2, DocRef: fmt.Sprintf("SP-%c%c", 'A'+s, row)}
	}
	for _, st := range steps {
		if st.Step == 1 {
			for _, r := range ledgerMatchRows {
				out = append(out, entry(st.Slot, r.row, day(r.back)))
			}
			continue
		}
		g := entry(st.Slot, LedgerChanged, day(2))
		g.Rev, g.AmountCents, g.Text = 2, LedgerChangedCents(st.Slot), LedgerMatchText(st.Slot, LedgerChanged)+" neu"
		out = append(out, g)
		r := entry(st.Slot, LedgerReversed, day(2))
		r.Seq, r.ID, r.Direction, r.Text = int64(len(out)+1), ledgerMatchID(st.Slot, 'X'), "OUT", LedgerMatchText(st.Slot, LedgerReversed)+" Storno"
		r.Reverses, r.DocRef = ledgerMatchID(st.Slot, LedgerReversed), fmt.Sprintf("SP-%c%c-S", 'A'+st.Slot, LedgerReversed)
		out = append(out, r)
		l := entry(st.Slot, LedgerNear, day(3))
		l.Seq, l.Rev, l.Text = int64(len(out)+1), 2, LedgerMatchText(st.Slot, LedgerNear)+" neu"
		out = append(out, l)
	}
	return out
}

// ledgerAdvance is POST /testcore/ledger/advance {"slot", "step"}: a step
// of a slot once, step 2 only after its step 1 (409 step_1_first); again
// it changes nothing. It answers the head of the feed of spenden. A step
// lands after every step called before it, so a fetch never passes over
// a seq. Only the test core has it; nothing in it names a person.
// Like /testcore/status it asks no client secret: the test core listens
// on 127.0.0.1 only, and the route changes nothing but the made-up feed
// in memory, which the module still reads only with its secret.
func (tc *TestCore) ledgerAdvance(w http.ResponseWriter, r *http.Request) {
	var st LedgerStep
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&st); err != nil || st.Slot < 0 || st.Slot >= LedgerSlots || (st.Step != 1 && st.Step != 2) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	switch {
	case slices.Contains(tc.ledgerSteps, st):
	case st.Step == 2 && !slices.Contains(tc.ledgerSteps, LedgerStep{Slot: st.Slot, Step: 1}):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "step_1_first"})
		return
	default:
		tc.ledgerSteps = append(tc.ledgerSteps, st)
	}
	writeJSON(w, http.StatusOK, map[string]int{"head": len(LedgerFeed(tc.now(), tc.ledgerSteps))})
}

// spendenFeed is the feed of spenden now, after the steps so far.
func (tc *TestCore) spendenFeed() []LedgerEntry {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return LedgerFeed(tc.now(), tc.ledgerSteps)
}

// The IDs of a year (vos-ledger-ids.v1) for the reconciliation of the
// treasury (F8-iv).

// EhrenamtMadeUpID is the ID ehrenamt lists for this year beyond its
// feed: the treasury fetched up to it, so it is "fehlt in der Kasse".
const EhrenamtMadeUpID = "7e57c0de-0000-4000-8000-000000000999"

// ledgerIDs is GET /api/v1/module/ledger/{module}/ids?year=&after=&limit=:
// spenden lists exactly the IDs of its feed now (after the steps of
// POST /testcore/ledger/advance) dated in year; ehrenamt lists
// its two and, in the current year, EhrenamtMadeUpID with seq 2 between
// them – the IDs ascend strictly, so the second entry of its feed moves to
// seq 3 here; the treasury matches IDs it has by (id, rev) and uses seq
// only for those it lacks. beitraege answers 503, any other source 404.
func (tc *TestCore) ledgerIDs(w http.ResponseWriter, r *http.Request) {
	if !tc.clientOK(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	type id struct {
		Seq int64  `json:"seq"`
		ID  string `json:"id"`
		Rev int    `json:"rev"`
	}
	module := r.PathValue("module")
	q := r.URL.Query()
	year, err1 := strconv.Atoi(q.Get("year"))
	after, err2 := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, err3 := strconv.Atoi(q.Get("limit"))
	var all []id
	epoch := ledgerEpoch
	switch module {
	case LedgerSpenden:
		for _, e := range tc.spendenFeed() {
			if e.Date[:4] == strconv.Itoa(year) {
				all = append(all, id{e.Seq, e.ID, e.Rev})
			}
		}
	case LedgerEhrenamt:
		epoch = ehrenamtEpoch
		for i, e := range EhrenamtEntries(tc.now()) {
			if i == 1 && year == tc.now().In(berlin).Year() {
				all = append(all, id{2, EhrenamtMadeUpID, 1})
			}
			if e.Date[:4] == strconv.Itoa(year) {
				all = append(all, id{int64(2*i + 1), e.ID, e.Rev})
			}
		}
	case LedgerBeitraege:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "module_unavailable"})
		return
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if err1 != nil || err2 != nil || err3 != nil || year < 2000 || year > 2100 || after < 0 || limit < 1 || limit > 2000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	page := []id{}
	for _, e := range all {
		if e.Seq > after && len(page) < limit {
			page = append(page, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"contract": "vos-ledger-ids.v1", "module": module, "epoch": epoch, "year": year, "ids": page})
}
