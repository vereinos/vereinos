package inbox

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/desk"
)

// DeskSource puts the unopened documents of the member into the section
// "new" of the desk, newest first; tapping one opens it in the inbox.
func (s *Service) DeskSource() desk.Source { return deskSource{s} }

type deskSource struct{ s *Service }

func (deskSource) Key() string           { return Source }
func (deskSource) Section() desk.Section { return desk.SectionNew }

func (d deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	docs, err := d.s.Unopened(ctx, req.AccountID, desk.MaxItemsPerSource)
	if err != nil {
		return nil, err
	}
	items := make([]desk.Item, 0, len(docs))
	for _, doc := range docs {
		at := doc.DeliveredAt
		items = append(items, desk.Item{
			ID:    doc.ID,
			Title: desk.Text{ByLang: doc.Title},
			Text:  &desk.Text{Key: "inbox.unopened"},
			URL:   PagePath + "/" + doc.ID,
			At:    &at,
		})
	}
	return items, nil
}

// ConsentSource reminds on the desk of the consent wizard (open
// assistants) after the account chose "later" and while its member has
// not agreed.
func (s *Service) ConsentSource() desk.Source { return consentSource{s} }

// ConsentSourceKey is the key of ConsentSource.
const ConsentSourceKey = "core.inbox-consent"

type consentSource struct{ s *Service }

func (consentSource) Key() string           { return ConsentSourceKey }
func (consentSource) Section() desk.Section { return desk.SectionWizards }

func (c consentSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	st, err := c.s.ConsentState(ctx, req.AccountID)
	if err != nil || !st.Member || st.Given || st.Prompt != PromptLater {
		return nil, err
	}
	return []desk.Item{{
		ID:    "consent",
		Title: desk.Text{Key: "inboxConsent.title"},
		Text:  &desk.Text{Key: "inboxConsent.text"},
		URL:   PagePath,
	}}, nil
}
