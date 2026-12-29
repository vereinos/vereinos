package main

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/desk"
	"vereinos.org/vereinos/core/internal/erasure"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/store"
)

// ErasuresPath is the page of the erasure protocol in the web UI
// (ERASURES_PATH), where stuck parts can be retried.
const ErasuresPath = AdminPath + "/loeschungen"

// newErasure builds the erasure queue (docs/datenschutz/loeschung.md): it
// calls /vos/erase with call tokens of the OIDC signing key, which
// oidc.New has made by now.
func newErasure(ctx context.Context, st *store.Store, log *audit.Log, provider *oidc.Provider, publicURL string, key []byte, locks *importgate.Locks, opts modcall.Options) (*erasure.Service, error) {
	signer, err := oidc.NewCallSigner(ctx, st, oidc.CallSignerOptions{PublicURL: publicURL, Key: key})
	if err != nil {
		return nil, fmt.Errorf("erasure: %w", err)
	}
	return erasure.New(erasure.Options{Store: st, Audit: log, Subjects: provider, Caller: modcall.New(signer, opts), Locks: locks})
}

// accountDeleteHook queues the erasure of an account in the transaction
// that deletes it for good (auth.Service.SetBeforeAccountDelete).
func accountDeleteHook(er *erasure.Service) func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
	return func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
		_, err := er.EnqueueTx(ctx, tx, erasure.Target{Type: erasure.TargetAccount, ID: accountID}, reason)
		return err
	}
}

// erasureSource tells the accounts that may manage accounts
// (core.accounts.manage) in the section "new" of the desk when erasures
// do not finish: a part has failed, or waits for a removed module, for
// more than an hour. It names counts and module ids, never a person, and
// links to the erasure protocol.
type erasureSource struct {
	rights rightChecker
	er     *erasure.Service
}

var _ desk.Source = erasureSource{}

func (erasureSource) Key() string           { return "core.erasure" }
func (erasureSource) Section() desk.Section { return desk.SectionNew }

// maxNamedParts is how many module ids the hint names at most, and
// maxNamesLen how many characters they may take, so the text stays
// within desk.MaxTextLen; the rest is a number.
const (
	maxNamedParts = 6
	maxNamesLen   = 72
)

func (s erasureSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	ok, err := s.rights.HasRight(ctx, req.AccountID, access.AccountsManage)
	if err != nil || !ok {
		return nil, err
	}
	stuck, err := s.er.Stuck(ctx, req.Now)
	if err != nil {
		return nil, err
	}
	return erasureItems(stuck), nil
}

// erasureItems makes one entry for failing erasures and one for erasures
// that wait for removed modules.
func erasureItems(stuck erasure.Stuck) []desk.Item {
	var items []desk.Item
	if n := stuck.Erasures; n > 0 {
		titleDE, titleEN := "Eine Löschung ist nicht abgeschlossen", "One erasure has not finished"
		if n > 1 {
			titleDE, titleEN = strconv.Itoa(n)+" Löschungen sind nicht abgeschlossen", strconv.Itoa(n)+" erasures have not finished"
		}
		items = append(items, desk.Item{
			ID:    "stuck",
			Title: desk.Text{ByLang: map[string]string{"de": titleDE, "en": titleEN}},
			Text: &desk.Text{ByLang: map[string]string{
				"de": "Seit über einer Stunde offen bei: " + partNames(stuck.Parts, "Kern", "weitere") +
					". Der Kern versucht es weiter. Prüfe unter Module, ob sie laufen. " +
					"Läuft ein Modul und die Meldung bleibt, liegt ein Fehler im Modul vor: Melde ihn dem Anbieter.",
				"en": "Open for over an hour at: " + partNames(stuck.Parts, "core", "more") +
					". The core keeps trying. Check under Modules that they are running. " +
					"If a module runs and this notice stays, it has a fault: report it to its provider.",
			}},
			URL:   ErasuresPath,
			Count: &n,
		})
	}
	if n := stuck.Waiting; n > 0 {
		titleDE, titleEN := "Eine Löschung wartet auf ein entferntes Modul", "One erasure waits for a removed module"
		if n > 1 {
			titleDE, titleEN = strconv.Itoa(n)+" Löschungen warten auf entfernte Module", strconv.Itoa(n)+" erasures wait for removed modules"
		}
		items = append(items, desk.Item{
			ID:    "waiting",
			Title: desk.Text{ByLang: map[string]string{"de": titleDE, "en": titleEN}},
			Text: &desk.Text{ByLang: map[string]string{
				"de": "Entfernt, Daten aber behalten: " + partNames(stuck.WaitingModules, "Kern", "weitere") +
					". Dort kann der Kern erst löschen, wenn das Modul wieder installiert ist. " +
					"Installiere es unter Module wieder. Brauchst du es nicht mehr, entferne es danach mit seinen Daten.",
				"en": "Removed, but data kept: " + partNames(stuck.WaitingModules, "core", "more") +
					". The core can erase there only once the module is installed again. " +
					"Install it again under Modules. If you no longer need it, then remove it with its data.",
			}},
			URL:   ErasuresPath,
			Count: &n,
		})
	}
	return items
}

// partNames lists the ids, the part core as core, at most maxNamedParts
// within maxNamesLen characters, and then the number of the others.
func partNames(parts []string, core, more string) string {
	var names []string
	length := 0
	for _, p := range parts[:min(len(parts), maxNamedParts)] {
		if p == erasure.PartCore {
			p = core
		}
		if len(names) > 0 && length+2+len(p) > maxNamesLen {
			break
		}
		names = append(names, p)
		length += 2 + len(p)
	}
	s := strings.Join(names, ", ")
	if rest := len(parts) - len(names); rest > 0 {
		s += " (+" + strconv.Itoa(rest) + " " + more + ")"
	}
	return s
}
