package clubimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/desk"
)

// DeskSourceKey is the key of the desk source of the wizard.
const DeskSourceKey = "core.import"

// DeskSource reminds on the desk (open assistants) of a wizard the account
// left with "Later": the one of the member list while it holds Right, and
// one per list of a module while it holds the right of that list. It reads
// only states of the account itself and never asks the supervisor.
func (s *Service) DeskSource(rights Rights) desk.Source { return deskSource{s: s, rights: rights} }

type deskSource struct {
	s      *Service
	rights Rights
}

func (deskSource) Key() string           { return DeskSourceKey }
func (deskSource) Section() desk.Section { return desk.SectionWizards }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	var out []desk.Item
	ok, err := d.rights.HasRight(ctx, req.AccountID, Right)
	if err != nil {
		return nil, err
	}
	if ok {
		w, err := d.s.Wizard(ctx, req.AccountID)
		if err != nil {
			return nil, err
		}
		if w != nil {
			out = append(out, desk.Item{
				ID:    "import",
				Title: desk.Text{Key: "import.title"},
				Text:  &desk.Text{Key: "import.text"},
				URL:   MembersPagePath,
				Step:  &desk.Progress{Done: w.Step, Total: WizardSteps},
			})
		}
	}
	if d.s.lists == nil {
		return out, nil
	}
	lists, err := d.s.listItems(ctx, req.AccountID)
	return append(out, lists...), err
}

func (s *Service) listItems(ctx context.Context, account string) ([]desk.Item, error) {
	// Most accounts have no state: then the manifests need not be read.
	var left bool
	if err := s.st.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_list_wizard WHERE account_id = ?)`, account).Scan(&left); err != nil {
		return nil, fmt.Errorf("clubimport: read list wizards: %w", err)
	}
	if !left {
		return nil, nil
	}
	var mine []moduleList
	err := s.st.ReadTx(ctx, func(tx *sql.Tx) error {
		allowed, err := s.allowedListsTx(ctx, tx, account)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT module_id, kind FROM import_list_wizard WHERE account_id = ? ORDER BY module_id, kind`, account)
		if err != nil {
			return fmt.Errorf("clubimport: read list wizards: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var module, kind string
			if err := rows.Scan(&module, &kind); err != nil {
				return fmt.Errorf("clubimport: read list wizards: %w", err)
			}
			if i := slices.IndexFunc(allowed, func(l moduleList) bool { return l.Module == module && l.Kind.Kind == kind }); i >= 0 {
				mine = append(mine, allowed[i])
			}
		}
		return rows.Err()
	})
	if errors.Is(err, access.ErrUnauthenticated) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []desk.Item
	for _, l := range mine {
		w, err := s.ListWizard(ctx, account, l.Module, l.Kind)
		if err != nil {
			return nil, err
		}
		if w != nil {
			out = append(out, listItem(l, w))
		}
	}
	return out, nil
}

// listItem is the card of a list. Module and list together are too long
// for an ID of the desk, so it is a hash; "Not now" finds the list in the
// URL.
func listItem(l moduleList, w *WizardState) desk.Item {
	id := sha256.Sum256([]byte(l.Module + "/" + l.Kind.Kind))
	module := func(lang string) string {
		if n := l.Name[lang]; n != "" {
			return n
		}
		return l.Module
	}
	return desk.Item{
		ID: "list-" + hex.EncodeToString(id[:8]),
		Title: desk.Text{ByLang: map[string]string{
			"de": "Liste „" + l.Kind.Name["de"] + "“ einlesen",
			"en": "Import the list “" + l.Kind.Name["en"] + "”"}},
		Text: &desk.Text{ByLang: map[string]string{
			"de": "Für „" + module("de") + "“. Mach dort weiter, wo du aufgehört hast. Die Datei wählst du dabei aus.",
			"en": "For “" + module("en") + "”. Continue where you left off. You choose the file on the way."}},
		URL:  PagePath + "?" + url.Values{"modul": {l.Module}, "liste": {l.Kind.Kind}}.Encode(),
		Step: &desk.Progress{Done: w.Step, Total: ListWizardSteps},
	}
}
