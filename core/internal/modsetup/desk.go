package modsetup

import (
	"context"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// DeskKey is the key of the desk source of the setup wizards.
const DeskKey = "core.modsetup"

// titleKey is the text of the card in the locales of the core, with
// {{module}} for the name of the module.
const titleKey = "desk.moduleSetup.title"

// URL returns where the wizard of a module opens: provides.setup.path
// below the address of the module, base as the ingress serves it. The
// path was checked with the manifest, so it stays on that host.
func URL(base string, s manifest.Setup) string {
	return strings.TrimSuffix(base, "/") + s.Path
}

// DeskSource returns the desk source DeskKey: a card among the open
// assistants for each module whose wizard is open or postponed, for
// accounts with its provides.setup.right. It lists the modules and reads
// only the cache, never a module. urls
// returns the addresses of the module surfaces by module ID; a module
// without one gets no card.
func (c *Cache) DeskSource(rights access.RightChecker, urls func() map[string]string) desk.Source {
	return deskSource{c: c, rights: rights, urls: urls}
}

type deskSource struct {
	c      *Cache
	rights access.RightChecker
	urls   func() map[string]string
}

func (deskSource) Key() string           { return DeskKey }
func (deskSource) Section() desk.Section { return desk.SectionWizards }

func (s deskSource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	mods, err := s.c.list(ctx)
	if err != nil {
		return nil, err
	}
	urls := s.urls()
	var items []desk.Item
	for _, m := range mods {
		st := s.c.Status(m.ID)
		base := urls[m.ID]
		if (st.State != StateOpen && st.State != StateLater) || base == "" {
			continue
		}
		// A failed check counts as without the right, as in the module
		// overview: only this card is missing. The log names no account.
		ok, err := s.rights.HasRight(ctx, req.AccountID, access.Right(m.Setup.Right))
		if err != nil {
			s.c.log.WarnContext(ctx, "modsetup: checking the right of a setup wizard failed", "module", m.ID)
			continue
		}
		if !ok {
			continue
		}
		it := desk.Item{ID: m.ID, Title: desk.Text{ByLang: Title(m)}, URL: URL(base, m.Setup)}
		if st.Steps != nil {
			it.Step = &desk.Progress{Done: st.Steps.Done, Total: st.Steps.Total}
		}
		items = append(items, it)
	}
	return items, nil
}

// Title is the title of the card of m in every language the core has the
// text in, with the name of the module from its manifest in that
// language, else in English, else its ID.
func Title(m Module) map[string]string {
	out := map[string]string{}
	for _, lang := range i18n.Codes {
		if !i18n.Has(lang, titleKey) {
			continue
		}
		name := m.Name[lang]
		if name == "" {
			name = m.Name["en"]
		}
		if name == "" {
			name = m.ID
		}
		out[lang] = i18n.T(lang, titleKey, map[string]string{"module": name})
	}
	return out
}
