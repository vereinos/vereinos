package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/erasure"
	"codeberg.org/oerm/vereinos/core/internal/modcall"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// ModulesPath is the page of the modules in the web UI (MODULES_PATH).
const ModulesPath = AdminPath + "/module"

// newErasure builds the erasure queue (docs/datenschutz/loeschung.md): it
// calls /vos/erase with call tokens of the OIDC signing key, which
// oidc.New has made by now.
func newErasure(ctx context.Context, st *store.Store, log *audit.Log, provider *oidc.Provider, publicURL string, key []byte, opts modcall.Options) (*erasure.Service, error) {
	signer, err := oidc.NewCallSigner(ctx, st, oidc.CallSignerOptions{PublicURL: publicURL, Key: key})
	if err != nil {
		return nil, fmt.Errorf("erasure: %w", err)
	}
	return erasure.New(erasure.Options{Store: st, Audit: log, Subjects: provider, Caller: modcall.New(signer, opts)})
}

// accountDeleteHook queues the erasure of an account in the transaction
// that deletes it for good (auth.Service.SetBeforeAccountDelete).
func accountDeleteHook(er *erasure.Service) func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
	return func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
		return er.EnqueueTx(ctx, tx, erasure.Target{Type: erasure.TargetAccount, ID: accountID}, reason)
	}
}

// erasureSource tells the accounts that may manage accounts
// (core.accounts.manage) in the section "new" of the desk when erasures
// hang: a part has failed and is open for more than an hour. It names
// counts and module ids, never a person.
type erasureSource struct {
	rights rightChecker
	er     *erasure.Service
}

var _ desk.Source = erasureSource{}

func (erasureSource) Key() string           { return "core.erasure" }
func (erasureSource) Section() desk.Section { return desk.SectionNew }

// maxNamedParts is how many module ids the hint names; the rest is a
// number.
const maxNamedParts = 6

func (s erasureSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	ok, err := s.rights.HasRight(ctx, req.AccountID, access.AccountsManage)
	if err != nil || !ok {
		return nil, err
	}
	stuck, err := s.er.Stuck(ctx, req.Now)
	if err != nil || stuck.Erasures == 0 {
		return nil, err
	}
	n := stuck.Erasures
	titleDE, titleEN := "Eine Löschung hängt", "One erasure is stuck"
	if n > 1 {
		titleDE, titleEN = strconv.Itoa(n)+" Löschungen hängen", strconv.Itoa(n)+" erasures are stuck"
	}
	return []desk.Item{{
		ID:    "stuck",
		Title: desk.Text{ByLang: map[string]string{"de": titleDE, "en": titleEN}},
		Text: &desk.Text{ByLang: map[string]string{
			"de": "Seit über einer Stunde ist das Löschen personenbezogener Daten nicht abgeschlossen. Betroffen: " + partNames(stuck.Parts, "Kern", "weitere") +
				". Der Kern versucht es weiter. Prüfe unter Module, ob diese Module laufen.",
			"en": "For over an hour, erasing personal data has not finished. Affected: " + partNames(stuck.Parts, "core", "more") +
				". The core keeps trying. Check under Modules that these modules are running.",
		}},
		URL:   ModulesPath,
		Count: &n,
	}}, nil
}

// partNames lists the ids, the part core as core, at most maxNamedParts
// and then the number of the others.
func partNames(parts []string, core, more string) string {
	names := make([]string, 0, min(len(parts), maxNamedParts))
	for _, p := range parts[:min(len(parts), maxNamedParts)] {
		if p == erasure.PartCore {
			p = core
		}
		names = append(names, p)
	}
	s := strings.Join(names, ", ")
	if rest := len(parts) - len(names); rest > 0 {
		s += " (+" + strconv.Itoa(rest) + " " + more + ")"
	}
	return s
}
