package api

import (
	"context"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// notifyApproval tells notify_role that a waits, after the request was
// committed, and reports whether the core took it (202). The request has
// succeeded already: whatever fails here is logged with route and status
// only and changes nothing; the daily run sends again under the same key.
func (s *server) notifyApproval(r *http.Request, a store.Approval) bool {
	if !s.approvals.Sends() {
		return false
	}
	// The answer must not depend on the client staying until the core
	// answered.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), notify.CallTimeout)
	defer cancel()
	st, err := s.Store.Settings(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "approval notification failed", "route", r.Pattern)
		return false
	}
	status, err := s.approvals.Send(ctx, a, st.NotifyRole)
	switch {
	case err != nil:
		s.log.WarnContext(ctx, "approval notification failed", "route", r.Pattern)
		return false
	case status != http.StatusAccepted:
		s.log.WarnContext(ctx, "approval notification refused", "route", r.Pattern, "status", status)
		return false
	}
	return true
}

// newApprovalNotice is the notice of a server whose Config has none: from
// its Notifier and ModuleURL.
func newApprovalNotice(cfg Config) *approvalnotice.Notice {
	if cfg.Approvals != nil {
		return cfg.Approvals
	}
	var sender approvalnotice.Sender
	if cfg.Notifier != nil {
		sender = cfg.Notifier
	}
	return approvalnotice.New(sender, cfg.ModuleURL)
}
