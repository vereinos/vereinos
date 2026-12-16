package calendar

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/desk"
)

// DeskSource puts the events of today into the section "today" of the
// desk: those that take place today in req.Location, at most
// desk.MaxItemsPerSource. A timed event carries its start as at, an
// all-day event none. Tapping one leads to its link, without one to the
// day in the calendar.
func (s *Service) DeskSource() desk.Source { return deskSource{s} }

type deskSource struct{ s *Service }

func (deskSource) Key() string           { return "core.calendar" }
func (deskSource) Section() desk.Section { return desk.SectionToday }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	loc := req.Location
	if loc == nil {
		loc = d.s.berlin
	}
	today := req.Now.In(loc)
	sources, err := d.s.visibleSources(ctx, req.AccountID)
	if err != nil {
		return nil, err
	}
	events, _, err := d.s.list(ctx, req.AccountID, sources, "", dayWindow(today, today.AddDate(0, 0, 1), loc), desk.MaxItemsPerSource)
	if err != nil {
		return nil, err
	}
	items := make([]desk.Item, 0, len(events))
	for _, e := range events {
		it := desk.Item{ID: e.ID, Title: desk.Text{ByLang: e.Title}, URL: e.URL}
		if e.Text != nil {
			it.Text = &desk.Text{ByLang: e.Text}
		}
		if !e.AllDay {
			at := e.Start
			it.At = &at
		}
		if it.URL == "" {
			it.URL = PagePath + "?datum=" + today.Format(dateLayout)
		}
		items = append(items, it)
	}
	return items, nil
}
