package clubexport

import (
	"context"

	"codeberg.org/oerm/vereinos/core/internal/desk"
)

// DeskSourceKey is the key of the desk source of the wizard.
const DeskSourceKey = "core.export"

// DeskSource reminds on the desk (open assistants) of a wizard the account
// left with "Later", while it holds every right of the kind it chose.
func (s *Service) DeskSource(rights Rights) desk.Source { return deskSource{s: s, rights: rights} }

type deskSource struct {
	s      *Service
	rights Rights
}

func (deskSource) Key() string           { return DeskSourceKey }
func (deskSource) Section() desk.Section { return desk.SectionWizards }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	w, err := d.s.Wizard(ctx, req.AccountID)
	if err != nil || w == nil {
		return nil, err
	}
	kind, _ := KindOf(w.Kind) // Wizard returns valid states only
	for _, right := range kind.Rights {
		ok, err := d.rights.HasRight(ctx, req.AccountID, right)
		if err != nil || !ok {
			return nil, err
		}
	}
	return []desk.Item{{
		ID:    "export",
		Title: desk.Text{Key: "export.title"},
		Text:  &desk.Text{Key: "export.text"},
		URL:   PagePath,
		Step:  &desk.Progress{Done: w.Step, Total: WizardSteps},
	}}, nil
}
