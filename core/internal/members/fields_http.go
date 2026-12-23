package members

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"vereinos.org/vereinos/core/internal/access"
)

// fieldsRightFor is rightFor for the paths of the optional fields: the
// number suggestion needs MembersWrite, the configuration ClubWrite;
// reading which fields are on goes with MembersRead (or ClubWrite, see
// fieldsListRead).
func fieldsRightFor(r *http.Request) (access.Right, bool) {
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch r.URL.Path {
	case Prefix + "/next-number":
		return access.MembersWrite, true
	case Prefix + "/fields/wizard", Prefix + "/fields/enable":
		return access.ClubWrite, true
	case Prefix + "/fields":
		if read {
			return access.MembersRead, true
		}
		return access.ClubWrite, true
	}
	return "", false
}

// fieldsListRead reports whether r reads which fields are on: allowed
// with MembersRead or ClubWrite.
func fieldsListRead(r *http.Request) bool {
	return r.URL.Path == Prefix+"/fields" && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// view is which optional fields a response shows: the turned-on ones, the
// date of birth only with access.MembersBirthdate.
type view struct {
	cfg   FieldConfig
	birth bool
}

// view reads the view of r. On failure it has written the response.
func (h *handler) view(w http.ResponseWriter, r *http.Request) (view, bool) {
	cfg, err := h.svc.Fields(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return view{}, false
	}
	v := view{cfg: cfg}
	if cfg.Has(FieldBirthDate) {
		if v.birth, err = h.mayBirthDate(r); err != nil {
			h.denied(w, r, err)
			return view{}, false
		}
	}
	return v, true
}

// mayBirthDate reports whether the principal of r holds
// access.MembersBirthdate; any other error of the authorizer is returned.
func (h *handler) mayBirthDate(r *http.Request) (bool, error) {
	_, err := h.auth.Authorize(r, access.MembersBirthdate)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, access.ErrForbidden):
		return false, nil
	}
	return false, err
}

// shows reports whether v shows the field.
func (v view) shows(field string) bool {
	return v.cfg.Has(field) && (field != FieldBirthDate || v.birth)
}

// writeMember answers m with the view of r.
func (h *handler) writeMember(w http.ResponseWriter, r *http.Request, status int, m Member) {
	v, ok := h.view(w, r)
	if !ok {
		return
	}
	writeJSON(w, status, h.toJSON(m, v))
}

// optOut is a shown optional field: null without a value.
type optOut struct{ v string }

func (o optOut) MarshalJSON() ([]byte, error) {
	if o.v == "" {
		return []byte("null"), nil
	}
	return json.Marshal(o.v)
}

// detailsJSON are the optional fields of memberJSON; a field the view does
// not show is left out.
type detailsJSON struct {
	MemberNumber *optOut `json:"member_number,omitempty"`
	Email        *optOut `json:"email,omitempty"`
	Phone        *optOut `json:"phone,omitempty"`
	Street       *optOut `json:"street,omitempty"`
	PostalCode   *optOut `json:"postal_code,omitempty"`
	City         *optOut `json:"city,omitempty"`
	Country      *optOut `json:"country,omitempty"`
	BirthDate    *optOut `json:"birth_date,omitempty"`
}

func (v view) details(d Details) detailsJSON {
	var out detailsJSON
	for f, dst := range map[string]**optOut{
		FieldMemberNumber: &out.MemberNumber, FieldEmail: &out.Email, FieldPhone: &out.Phone, FieldStreet: &out.Street,
		FieldPostalCode: &out.PostalCode, FieldCity: &out.City, FieldCountry: &out.Country, FieldBirthDate: &out.BirthDate,
	} {
		if v.shows(f) {
			*dst = &optOut{d.Get(f)}
		}
	}
	return out
}

// optIn is an optional field of a request: Set if it was given, also as
// null; null and "" erase the value.
type optIn struct {
	Set   bool
	Value string
}

func (o *optIn) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = ""
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

// detailsIn are the optional fields of a request.
type detailsIn struct {
	MemberNumber optIn `json:"member_number"`
	Email        optIn `json:"email"`
	Phone        optIn `json:"phone"`
	Street       optIn `json:"street"`
	PostalCode   optIn `json:"postal_code"`
	City         optIn `json:"city"`
	Country      optIn `json:"country"`
	BirthDate    optIn `json:"birth_date"`
}

// values returns the given fields by name, nil without any.
func (d detailsIn) values() map[string]string {
	var out map[string]string
	for f, o := range map[string]optIn{
		FieldMemberNumber: d.MemberNumber, FieldEmail: d.Email, FieldPhone: d.Phone, FieldStreet: d.Street,
		FieldPostalCode: d.PostalCode, FieldCity: d.City, FieldCountry: d.Country, FieldBirthDate: d.BirthDate,
	} {
		if o.Set {
			if out == nil {
				out = map[string]string{}
			}
			out[f] = o.Value
		}
	}
	return out
}

// mayWriteDetails refuses a date of birth without
// access.MembersBirthdate (403 forbidden naming the right). On refusal it
// has written the response.
func (h *handler) mayWriteDetails(w http.ResponseWriter, r *http.Request, d detailsIn) bool {
	if !d.BirthDate.Set {
		return true
	}
	ok, err := h.mayBirthDate(r)
	if err != nil {
		h.denied(w, r, err)
		return false
	}
	if !ok {
		access.WriteForbidden(w, access.Forbidden(access.MembersBirthdate))
	}
	return ok
}

type fieldsJSON struct {
	// Fields are the turned-on fields in the order of OptionalFields.
	Fields []string `json:"fields"`
	// BirthDate tells whether the caller may read and write the date of
	// birth (access.MembersBirthdate).
	BirthDate bool `json:"birth_date_allowed"`
}

func (h *handler) fields(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.svc.Fields(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	birth, err := h.mayBirthDate(r)
	if err != nil {
		h.denied(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, fieldsJSON{Fields: cfg.Enabled, BirthDate: birth})
}

// setFields turns on exactly the given fields. Turning one off erases its
// values and needs a freshly confirmed session; "dry_run" tells first how
// many members would lose a value.
func (h *handler) setFields(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fields []string `json:"fields"`
		DryRun bool     `json:"dry_run"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Fields == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"fields": CodeRequired})
		return
	}
	ch, err := h.svc.SetFields(r.Context(), actor(r), in.Fields, in.DryRun, principal(r).Fresh)
	if errors.Is(err, ErrReauthRequired) {
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"fields":   ch.Fields,
		"enabled":  ch.Enabled,
		"disabled": ch.Disabled,
		"affected": ch.Affected,
		"dry_run":  in.DryRun,
	})
}

// enableFields turns on the given fields and no other off, so it needs no
// fresh confirmation: nothing is erased.
func (h *handler) enableFields(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fields []string `json:"fields"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Fields) == 0 {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"fields": CodeRequired})
		return
	}
	ch, err := h.svc.EnableFields(r.Context(), actor(r), in.Fields)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": ch.Fields, "enabled": ch.Enabled})
}

func (h *handler) fieldsWizard(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.FieldsWizardState(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]FieldsWizard{"state": st})
}

func (h *handler) setFieldsWizard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State FieldsWizard `json:"state"`
	}
	if !decode(w, r, &in) {
		return
	}
	st, err := h.svc.SetFieldsWizard(r.Context(), in.State)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]FieldsWizard{"state": st})
}

func (h *handler) nextNumber(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.NextNumber(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "members api: next number failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"number": n})
}
