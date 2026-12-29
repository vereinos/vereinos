package modules

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Consent that a list of a module gets pseudonyms of members on an import
// (docs/import.md, package importgate): PUT and DELETE
// Prefix/{id}/import-consents/{kind}, only with core.modules.manage, never
// through the CLI, a move or a transport. An update does not ask for it
// and never gives it.

var shownPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// importConsentJSON is a list with a field of type member and what the
// text of its consent names.
type importConsentJSON struct {
	Kind   string            `json:"kind"`
	Name   map[string]string `json:"name"`
	Right  string            `json:"right"`
	Fields []importFieldJSON `json:"fields"`
	// ShownSHA256 is what PUT wants back.
	ShownSHA256 string `json:"shown_sha256"`
	// State is importgate.StateMissing, StateGiven or StateChanged.
	State string `json:"state"`
	// GrantedAt is when a person agreed, also in StateChanged; "" without.
	GrantedAt string `json:"granted_at"`
}

type importFieldJSON struct {
	Key  string            `json:"key"`
	Name map[string]string `json:"name"`
	Type string            `json:"type"`
}

// addImportConsents fills in the lists with members of the modules of out.
func (h *Handler) addImportConsents(ctx context.Context, out *listJSON, registered []Registered) error {
	return h.opts.Store.ReadTx(ctx, func(tx *sql.Tx) error {
		for i := range out.Modules {
			m := &out.Modules[i]
			m.ImportConsents = []importConsentJSON{}
			r := slices.IndexFunc(registered, func(r Registered) bool { return r.ID == m.ID })
			if r < 0 || registered[r].Manifest == nil {
				continue
			}
			for _, k := range registered[r].Manifest.Provides.Imports {
				if !k.HasMemberField() {
					continue
				}
				state, c, err := importgate.Read(ctx, tx, m.ID, k)
				if err != nil {
					return err
				}
				if c != nil && m.Publisher != "" && c.Publisher != m.Publisher {
					// ReconcileOrigins deletes it.
					state, c = importgate.StateMissing, nil
				}
				j := importConsentJSON{Kind: k.Kind, Name: k.Name, Right: k.Right, ShownSHA256: importgate.ShownSHA256(k), State: state}
				for _, f := range k.Fields {
					j.Fields = append(j.Fields, importFieldJSON{Key: f.Key, Name: f.Name, Type: f.Type})
				}
				if c != nil {
					j.GrantedAt = c.GrantedAt
				}
				m.ImportConsents = append(m.ImportConsents, j)
			}
		}
		return nil
	})
}

// setImportConsent answers PUT Prefix/{id}/import-consents/{kind} with
// {"publisher", "shown_sha256"}, both what the person saw: the publisher
// must be the one the supervisor binds the module to (409
// publisher_differs), the hash the one of the list as it is now (409
// list_changed). Consent and audit entry are stored together or not at
// all.
func (h *Handler) setImportConsent(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id, kind, ok := importConsentPath(w, r)
	if !ok {
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Publisher   string `json:"publisher"`
		ShownSHA256 string `json:"shown_sha256"`
	}
	if err := decodeStrict(body, &in); err != nil || !validPublisher(in.Publisher) || !shownPattern.MatchString(in.ShownSHA256) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	// Under h.updates, so that no update is taken over in between and
	// ReconcileOrigins compares the consent with an answer that is not older.
	h.updates.Lock()
	defer h.updates.Unlock()
	m, status, code := h.capabilityModule(r.Context(), id)
	if code != "" {
		writeError(w, status, code)
		return
	}
	k, ok := m.ImportKind(kind)
	if !ok || !k.HasMemberField() {
		writeError(w, http.StatusConflict, "not_requested")
		return
	}
	if importgate.ShownSHA256(k) != in.ShownSHA256 {
		writeError(w, http.StatusConflict, "list_changed")
		return
	}
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	mods, err := sup.Modules(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the installed modules", err)
		return
	}
	i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == id })
	if i < 0 {
		writeError(w, http.StatusConflict, "not_installed")
		return
	}
	if mods[i].Publisher != in.Publisher {
		writeError(w, http.StatusConflict, "publisher_differs")
		return
	}
	c := importgate.Consent{Module: id, Kind: kind, Publisher: in.Publisher, ShownSHA256: in.ShownSHA256,
		GrantedAt: h.opts.Now().UTC().Format(time.RFC3339), GrantedBy: p.ID}
	if err := h.opts.Store.Tx(r.Context(), func(tx *sql.Tx) error {
		return importgate.AllowTx(r.Context(), tx, h.opts.Audit, audit.Actor{Type: audit.ActorUser, ID: p.ID}, c)
	}); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: storing the consent for an import list failed", "module", id, "kind", kind, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteImportConsent answers DELETE Prefix/{id}/import-consents/{kind}.
// It needs nothing the person saw and no supervisor: taking the consent
// back must always work, also for a list that is gone. Without consent it
// is no error.
func (h *Handler) deleteImportConsent(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id, kind, ok := importConsentPath(w, r)
	if !ok {
		return
	}
	if err := h.revokeImportConsents(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, importgate.ReasonWithdrawn, `module_id = ? AND kind = ?`, id, kind); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: withdrawing the consent for an import list failed", "module", id, "kind", kind, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func importConsentPath(w http.ResponseWriter, r *http.Request) (id, kind string, ok bool) {
	id, kind = r.PathValue("id"), r.PathValue("kind")
	if !manifest.ValidID(id) || !manifest.ExportKeyPattern.MatchString(kind) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return "", "", false
	}
	return id, kind, true
}

func (h *Handler) revokeImportConsents(ctx context.Context, by audit.Actor, reason, where string, args ...any) error {
	ctx = context.WithoutCancel(ctx)
	return h.opts.Store.Tx(ctx, func(tx *sql.Tx) error {
		return importgate.RevokeTx(ctx, tx, h.opts.Audit, by, reason, where, args...)
	})
}

// dropForeignImportConsents removes the consents for another publisher
// than the one of the succeeded update u; for a rollback, whose publisher
// is not stored, it asks the supervisor. An error keeps the update
// waiting, and with it no consent counts (importgate.Read).
func (h *Handler) dropForeignImportConsents(ctx context.Context, u pendingUpdate) error {
	publisher := u.publisher
	if publisher == "" {
		all, err := importgate.Consents(ctx, h.opts.Store.DB())
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(all, func(c importgate.Consent) bool { return c.Module == u.module }) {
			return nil
		}
		if h.opts.Supervisor == nil {
			return errors.New("the publisher of the module is unknown without the supervisor")
		}
		mods, err := h.opts.Supervisor.Modules(ctx)
		if err != nil {
			return err
		}
		if i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == u.module }); i >= 0 {
			publisher = mods[i].Publisher
		}
	}
	return h.revokeImportConsents(ctx, audit.Actor{Type: audit.ActorUser, ID: u.accountID}, importgate.ReasonPublisherChanged,
		`module_id = ? AND publisher <> ?`, u.module, publisher)
}

// reconcileImportConsents takes back the consents of a module that now
// comes from another publisher, however it got there: replaced by hand on
// the server, or a core.db restored next to it. Without an answer of the
// supervisor it takes back nothing. ReconcileOrigins calls it.
func (h *Handler) reconcileImportConsents(ctx context.Context, modules func(context.Context) ([]Status, error)) {
	before, err := importgate.Consents(ctx, h.opts.Store.DB())
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: comparing the consents for import lists with the publishers failed", "err", err)
		return
	}
	if len(before) == 0 {
		return
	}
	mods, err := modules(ctx)
	if err != nil {
		h.originsUnread(ctx, err)
		return
	}
	h.updates.Lock()
	defer h.updates.Unlock()
	for _, c := range before {
		i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == c.Module })
		if i < 0 || mods[i].Publisher == c.Publisher {
			continue
		}
		// Only the row read before the answer: a newer one was checked
		// against a newer answer.
		if err := h.revokeImportConsents(ctx, audit.Actor{Type: audit.ActorSystem, ID: "modules"}, importgate.ReasonPublisherChanged,
			`module_id = ? AND kind = ? AND publisher = ? AND granted_at = ?`, c.Module, c.Kind, c.Publisher, c.GrantedAt); err != nil {
			h.log.ErrorContext(ctx, "modules api: taking back the consent for an import list failed", "module", c.Module, "kind", c.Kind, "err", err)
			continue
		}
		h.log.WarnContext(ctx, "modules api: took back the consent for an import list: the module comes from another publisher", "module", c.Module, "kind", c.Kind)
	}
}
