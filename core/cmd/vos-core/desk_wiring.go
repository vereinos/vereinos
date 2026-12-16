package main

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/desk"
)

// AdminPath is the administration area of the web UI, the tile
// "Verwaltung" of the top bar.
const AdminPath = "/verwaltung"

// ClubWizardPath is the page of the setup wizard in the web UI.
const ClubWizardPath = AdminPath + "/verein/einrichten"

// rightChecker tells whether an account holds a right (roles.Service).
type rightChecker interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// wizardReader reads the state of the setup wizard (club.Service).
type wizardReader interface {
	Wizard(ctx context.Context) (club.Wizard, error)
}

// setupSource puts the setup wizard among the open assistants of the
// desk while it is open or postponed, for accounts that may run it
// (core.club.write). It lives here, so desk imports neither club nor roles.
type setupSource struct {
	rights rightChecker
	club   wizardReader
}

var _ desk.Source = setupSource{}

func (setupSource) Key() string           { return "core.setup" }
func (setupSource) Section() desk.Section { return desk.SectionWizards }

func (s setupSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	ok, err := s.rights.HasRight(ctx, req.AccountID, access.ClubWrite)
	if err != nil || !ok {
		return nil, err
	}
	w, err := s.club.Wizard(ctx)
	if err != nil {
		return nil, err
	}
	if w.State != club.WizardOpen && w.State != club.WizardLater {
		return nil, nil
	}
	text := "setup.text"
	switch w.Step {
	case club.LastStep:
		text = "setup.textSecurity"
	case club.LastStep - 1:
		text = "setup.textDomain"
	}
	return []desk.Item{{
		ID:    "setup",
		Title: desk.Text{Key: "setup.title"},
		Text:  &desk.Text{Key: text},
		URL:   ClubWizardPath,
		Step:  &desk.Progress{Done: w.Step, Total: club.LastStep + 1},
	}}, nil
}

// newDesk builds the desk API with the sources of the core.
func newDesk(c *core) (*desk.Handler, error) {
	h, err := desk.NewHandler(desk.Options{Identifier: c.auth, Store: c.st})
	if err != nil {
		return nil, err
	}
	h.Register(setupSource{rights: c.roles, club: c.club})
	h.Register(c.setup.DeskSource(c.roles, c.mods.urls))
	h.Register(notifySource{c.notify})
	h.Register(erasureSource{rights: c.roles, er: c.erasure})
	ex, err := newClubExport(c)
	if err != nil {
		return nil, err
	}
	h.Register(ex.DeskSource(c.roles))
	im, err := newClubImport(c)
	if err != nil {
		return nil, err
	}
	h.Register(im.DeskSource(c.roles))
	return h, nil
}
