package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// snapshot reads memberships and register from the core for one run;
// errCoreUnavailable if it cannot. Members with a membership without fee
// type count as known to the core, but get no charge.
func (s *server) snapshot(ctx context.Context) (store.Snapshot, error) {
	if s.Directory == nil {
		return store.Snapshot{}, errCoreUnavailable
	}
	ms, err := s.Directory.Memberships(ctx)
	if err != nil {
		return store.Snapshot{}, fmt.Errorf("%w: %w", errCoreUnavailable, err)
	}
	reg, err := s.Directory.RegisterMembers(ctx)
	if err != nil {
		return store.Snapshot{}, fmt.Errorf("%w: %w", errCoreUnavailable, err)
	}
	out := store.Snapshot{Register: reg}
	for _, m := range ms {
		if m.FeeTypeID == nil {
			out.Register[m.Member] = true
			continue
		}
		out.Memberships = append(out.Memberships, store.Membership{Member: m.Member, DepartmentID: m.DepartmentID,
			FeeTypeID: *m.FeeTypeID, StartedOn: m.StartedOn, EndedOn: m.EndedOn})
	}
	return out, nil
}

// periodIn reads a required period.
func periodIn(p *string) error {
	if p == nil {
		return store.ErrInvalid
	}
	_, err := store.ParsePeriod(*p)
	return err
}

// previewCharges is POST /api/charge-runs/preview {period}.
func (s *server) previewCharges(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var in struct {
		Period *string `json:"period"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := periodIn(in.Period); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Store.CheckKey(store.KeyForCharges); err != nil {
		s.fail(w, r, err)
		return
	}
	snap, err := s.snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.PreviewCharges(r.Context(), *in.Period, snap)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// runCharges is POST /api/charge-runs {period, expect:{count,
// total_cents}}: it creates what the preview showed, or nothing (409
// preview_changed).
func (s *server) runCharges(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Period *string `json:"period"`
		Expect *struct {
			Count      *int   `json:"count"`
			TotalCents *int64 `json:"total_cents"`
		} `json:"expect"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := periodIn(in.Period); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Expect == nil || in.Expect.Count == nil || in.Expect.TotalCents == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if err := s.Store.CheckKey(store.KeyForCharges); err != nil {
		s.fail(w, r, err)
		return
	}
	snap, err := s.snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.RunCharges(r.Context(), *in.Period, snap, store.Expect{Count: *in.Expect.Count, TotalCents: *in.Expect.TotalCents}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "charges created", "count", out.Count)
	writeJSON(w, http.StatusOK, struct {
		Created    int   `json:"created"`
		TotalCents int64 `json:"total_cents"`
	}{out.Count, out.TotalCents})
}

// param reads the query parameter name: "" without it, false after a
// 400 when it is there twice or valid refuses it.
func param(w http.ResponseWriter, q url.Values, name string, valid func(string) bool) (string, bool) {
	values := q[name]
	switch {
	case len(values) == 0:
		return "", true
	case len(values) == 1 && valid(values[0]):
		return values[0], true
	}
	apiError(w, http.StatusBadRequest, "invalid")
	return "", false
}

func validPeriod(p string) bool {
	_, err := store.ParsePeriod(p)
	return err == nil
}

// chargeFilter reads member, period and fee_type_id.
func chargeFilter(w http.ResponseWriter, r *http.Request) (store.ChargeFilter, bool) {
	q := r.URL.Query()
	var f store.ChargeFilter
	var ok bool
	if f.Member, ok = param(w, q, "member", store.ValidMember); !ok {
		return f, false
	}
	if f.Period, ok = param(w, q, "period", validPeriod); !ok {
		return f, false
	}
	f.FeeTypeID, ok = param(w, q, "fee_type_id", store.ValidCoreID)
	return f, ok
}

func (s *server) listCharges(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	f, ok := chargeFilter(w, r)
	if !ok {
		return
	}
	out, err := s.Store.Charges(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getCharge(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.ChargeWithPayments(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// cancelCharge is POST /api/charges/{id}/cancel {}.
func (s *server) cancelCharge(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct{}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.CancelCharge(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// correctCharge is POST /api/charges/{id}/correct {amount_cents,
// due_on?}.
func (s *server) correctCharge(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		AmountCents *int64  `json:"amount_cents"`
		DueOn       *string `json:"due_on"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.AmountCents == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.CorrectCharge(r.Context(), r.PathValue("id"), *in.AmountCents, in.DueOn, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// createPayment is POST /api/payments {charge_id, amount_cents, paid_on,
// method, note?}.
func (s *server) createPayment(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ChargeID    *string `json:"charge_id"`
		AmountCents *int64  `json:"amount_cents"`
		PaidOn      *string `json:"paid_on"`
		Method      *string `json:"method"`
		Note        *string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ChargeID == nil || in.AmountCents == nil || in.PaidOn == nil || in.Method == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.CreatePayment(r.Context(), store.Payment{ChargeID: *in.ChargeID, AmountCents: *in.AmountCents, PaidOn: *in.PaidOn,
		Method: *in.Method, Note: in.Note}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// createOffset is POST /api/offsets {from_charge_id, to_charge_id,
// amount_cents}.
func (s *server) createOffset(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		From        *string `json:"from_charge_id"`
		To          *string `json:"to_charge_id"`
		AmountCents *int64  `json:"amount_cents"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.From == nil || in.To == nil || in.AmountCents == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.Offset(r.Context(), *in.From, *in.To, *in.AmountCents, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// createRefund is POST /api/refunds {charge_id, amount_cents, paid_on}.
func (s *server) createRefund(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ChargeID    *string `json:"charge_id"`
		AmountCents *int64  `json:"amount_cents"`
		PaidOn      *string `json:"paid_on"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ChargeID == nil || in.AmountCents == nil || in.PaidOn == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.Refund(r.Context(), *in.ChargeID, *in.AmountCents, *in.PaidOn, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// openItems is GET /api/open-items?state=open|credit|all&department=
// &period=&within=&fee_type_id=&member=&limit=&after=; state is open
// without it, limit 1–500 (100 without it), after the next of the page
// before. The answer is {items, next}.
func (s *server) openItems(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	f, ok := chargeFilter(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	in := store.OpenItemFilter{Member: f.Member, Period: f.Period, FeeTypeID: f.FeeTypeID}
	if in.State, ok = param(w, q, "state", func(v string) bool { return v == "open" || v == "credit" || v == "all" }); !ok {
		return
	}
	if in.DepartmentID, ok = param(w, q, "department", store.ValidCoreID); !ok {
		return
	}
	if in.Within, ok = param(w, q, "within", validPeriod); !ok {
		return
	}
	if in.After, ok = param(w, q, "after", func(v string) bool { return store.ParseOpenItemCursor(v) == nil }); !ok {
		return
	}
	limit, ok := param(w, q, "limit", validLimit)
	if !ok {
		return
	}
	if limit != "" {
		in.Limit, _ = strconv.Atoi(limit)
	}
	out, err := s.Store.OpenItems(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// validLimit is a size of a page of open items: 1 to store.MaxOpenItems,
// digits only.
func validLimit(v string) bool {
	if v == "" || len(v) > 3 || strings.Trim(v, "0123456789") != "" {
		return false
	}
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= store.MaxOpenItems
}
