package clubimport

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/desk"
)

// DeskSourceKey is the key of the desk source of the wizard.
const DeskSourceKey = "core.import"

// DeskSource reminds on the desk (open assistants) of a wizard the account
// left with "Later", while it holds Right.
func (s *Service) DeskSource(rights Rights) desk.Source { return deskSource{s: s, rights: rights} }

type deskSource struct {
	s      *Service
	rights Rights
}

func (deskSource) Key() string           { return DeskSourceKey }
func (deskSource) Section() desk.Section { return desk.SectionWizards }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	ok, err := d.rights.HasRight(ctx, req.AccountID, Right)
	if err != nil || !ok {
		return nil, err
	}
	w, err := d.s.Wizard(ctx, req.AccountID)
	if err != nil || w == nil {
		return nil, err
	}
	return []desk.Item{{
		ID:    "import",
		Title: desk.Text{Key: "import.title"},
		Text:  &desk.Text{Key: "import.text"},
		URL:   PagePath,
		Step:  &desk.Progress{Done: w.Step, Total: WizardSteps},
	}}, nil
}
