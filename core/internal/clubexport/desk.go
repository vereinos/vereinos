package clubexport

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/desk"
)

// DeskSourceKey is the key of the desk source of the wizard.
const DeskSourceKey = "core.export"

// DeskSource reminds on the desk (open assistants) of a wizard the account
// left with "Later", while it holds every right of the kind it chose and
// that kind exists: a state of a module kind whose module is gone is
// deleted.
func (s *Service) DeskSource(rights Rights) desk.Source { return deskSource{s: s, rights: rights} }

type deskSource struct {
	s      *Service
	rights Rights
}

func (deskSource) Key() string           { return DeskSourceKey }
func (deskSource) Section() desk.Section { return desk.SectionWizards }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	w, kind, err := d.s.wizard(ctx, req.AccountID)
	if err != nil || w == nil {
		return nil, err
	}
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
