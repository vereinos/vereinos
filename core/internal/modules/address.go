package modules

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// ActionAddressConsented is the audit action of the consent of a person
// that a module may read the postal address of members
// (core.register.address, package addressdir). Actor the person, target
// module/<id>.
const ActionAddressConsented = "module.address_consented"

// needsAddress reports whether m asks for core.register.address.
func needsAddress(m *manifest.Manifest) bool {
	return m != nil && slices.Contains(m.Permissions, manifest.RegisterAddress)
}

// addressConsented reports whether module has a row in
// module_address_consents.
func (h *Handler) addressConsented(ctx context.Context, module string) (bool, error) {
	var one int
	err := h.opts.Store.DB().QueryRowContext(ctx, `SELECT 1 FROM module_address_consents WHERE module_id = ?`, module).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("modules: read address consent: %w", err)
	}
	return true, nil
}

// addressConsents returns the modules with a row in
// module_address_consents.
func (h *Handler) addressConsents(ctx context.Context) (map[string]bool, error) {
	rows, err := h.opts.Store.DB().QueryContext(ctx, `SELECT module_id FROM module_address_consents`)
	if err != nil {
		return nil, fmt.Errorf("modules: read address consents: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("modules: read address consents: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("modules: read address consents: %w", err)
	}
	return out, nil
}

// storeAddressConsent stores the consent of the person by for module,
// tied to job until it succeeded, and records module.address_consented.
// Without the entry the row goes again: no consent that the audit log
// does not show.
func (h *Handler) storeAddressConsent(ctx context.Context, by audit.Actor, module, job string, details map[string]string) error {
	res, err := h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_address_consents (module_id, granted_at, granted_by, job_id) VALUES (?, ?, ?, ?)
		ON CONFLICT (module_id) DO NOTHING`, module, h.opts.Now().UTC().Format(time.RFC3339), by.ID, job)
	if err != nil {
		return fmt.Errorf("modules: store address consent: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil
	}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: by, Action: ActionAddressConsented, Target: jobTarget(module, false), Details: details}); err != nil {
		h.dropAddressConsent(ctx, module)
		return fmt.Errorf("modules: record address consent: %w", err)
	}
	return nil
}

// settleAddressConsent ends the tie of a consent of module to job: it
// stays when the job succeeded and goes when it failed.
func (h *Handler) settleAddressConsent(ctx context.Context, module, job string, succeeded bool) {
	if job == "" {
		return
	}
	q := `DELETE FROM module_address_consents WHERE module_id = ? AND job_id = ?`
	if succeeded {
		q = `UPDATE module_address_consents SET job_id = NULL WHERE module_id = ? AND job_id = ?`
	}
	if _, err := h.opts.Store.DB().ExecContext(context.WithoutCancel(ctx), q, module, job); err != nil {
		h.log.ErrorContext(ctx, "modules api: settling the address consent of a job failed", "module", module, "job", job, "err", err)
	}
}

// dropAddressConsent deletes the consent of module, logging a failure.
func (h *Handler) dropAddressConsent(ctx context.Context, module string) {
	if _, err := h.opts.Store.DB().ExecContext(context.WithoutCancel(ctx), `DELETE FROM module_address_consents WHERE module_id = ?`, module); err != nil {
		h.log.ErrorContext(ctx, "modules api: deleting the address consent of a module failed", "module", module, "err", err)
	}
}
