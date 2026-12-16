package guests

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/notify"
)

// Source is the sender of the notifications of this package.
const Source = "core.guests"

// Kinds of notifications to hosts (docs/konzept-gastkonten.md, section 4).
const (
	kindAccepted    = "guest.accepted"
	kindSignedIn    = "guest.signin"
	kindLinkCreated = "guest.link"
	kindPasskey     = "guest.passkey"
)

// textKeys name the texts of each kind under guests.notify in the locale
// files of the core.
var textKeys = map[string]string{
	kindAccepted:    "accepted",
	kindSignedIn:    "signin",
	kindLinkCreated: "link",
	kindPasskey:     "passkey",
}

// notifyLangs are the languages the texts come in.
var notifyLangs = []string{"de", "en"}

// texts returns title and text of kind by language. The device label is
// in the text, never in a log.
func texts(kind string, vars map[string]string, device string) (title, text map[string]string) {
	key := "guests.notify." + textKeys[kind]
	title, text = map[string]string{}, map[string]string{}
	for _, lang := range notifyLangs {
		v := make(map[string]string, len(vars)+1)
		for k, x := range vars {
			v[k] = x
		}
		v["device"] = device
		if device == "" {
			v["device"] = i18n.T(lang, "guests.notify.device_unknown", nil)
		}
		textKey := key + ".text"
		if kind == kindAccepted && vars["label"] == "" {
			textKey = key + ".text_unlabelled"
		}
		title[lang] = i18n.T(lang, key+".title", nil)
		text[lang] = i18n.T(lang, textKey, v)
	}
	return title, text
}

// send hands one notification to the member memberID. A failure is
// logged without IDs or texts and changes nothing else.
func (s *Service) send(ctx context.Context, memberID, kind string, vars map[string]string, device string) {
	if s.notify == nil {
		return
	}
	title, text := texts(kind, vars, device)
	err := s.notify.Send(context.WithoutCancel(ctx), notify.Notification{
		To:     notify.Recipient{MemberID: memberID},
		Source: Source, Kind: kind, Importance: notify.High,
		Title: title, Text: text, Key: newID(),
	})
	if err != nil {
		s.logger.WarnContext(ctx, "guests: a notification to a host failed", "kind", kind, "err", err)
	}
}

// notifyAccepted tells the host that its invitation was accepted.
func (s *Service) notifyAccepted(ctx context.Context, hostID, label, name, device string) {
	s.send(ctx, hostID, kindAccepted, map[string]string{"label": label, "name": name}, device)
}

// notifyHosts tells every host of the guest accountID about kind: a new
// sign-in link of the host linkHost (whose own host gets nothing), a
// sign-in on device with the link of linkHost, or a new passkey on device.
func (s *Service) notifyHosts(ctx context.Context, accountID, linkHost, kind, device string) {
	var name, by string
	if err := s.db.QueryRowContext(ctx, `SELECT display_name, coalesce((SELECT display_name FROM accounts WHERE member_id = ?), '')
		FROM accounts WHERE id = ?`, linkHost, accountID).Scan(&name, &by); err != nil {
		s.logger.WarnContext(ctx, "guests: reading the hosts to notify failed", "kind", kind, "err", err)
		return
	}
	rels, err := relationsWhere(ctx, s.db, `helper_account_id = ?`, accountID)
	if err != nil {
		s.logger.WarnContext(ctx, "guests: reading the hosts to notify failed", "kind", kind, "err", err)
		return
	}
	for _, r := range rels {
		if kind == kindLinkCreated && r.hostID == linkHost {
			continue
		}
		s.send(ctx, r.hostID, kind, map[string]string{"name": name, "host": by}, device)
	}
}
