package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/notify"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// NoticeInterval is the least time between two notices to one member
// about one conversation.
const NoticeInterval = 10 * time.Minute

// NoticeKind is the kind of notification in the manifest
// (provides.notifications).
const NoticeKind = "message"

// notice tells the members of m's conversation who are not present (no
// sign of life of a device within the last 60 seconds) of the new message. The
// core gets the group's name or "direct message" and the link, never the
// text, the author or a name of a direct conversation. Sending happens in
// the background, so the answer to the author does not wait for it.
func (a *API) notice(ctx context.Context, m store.Message, members []string) {
	if a.opts.Notify == nil || m.Author == nil {
		return
	}
	var candidates []string
	for _, s := range members {
		if s != *m.Author && !a.hub.Present(s) {
			candidates = append(candidates, s)
		}
	}
	// The message is committed; the notices must not depend on the
	// author waiting for the answer.
	n, err := a.store.ClaimNotices(context.WithoutCancel(ctx), m.ConversationID, candidates, m.CreatedAt, NoticeInterval)
	if err != nil {
		slog.ErrorContext(ctx, "api: notices", "err", err)
		return
	}
	title := noticeTitle(n.Kind, n.Name)
	link := a.opts.ModuleURL + "/c/" + strconv.FormatInt(m.ConversationID, 10)
	for _, s := range n.Subjects {
		a.opts.Notify.Send(notify.Notification{Subject: s, Kind: NoticeKind, Title: title, URL: link})
	}
}

// noticeTitle names the group, but never the person of a direct
// conversation: who writes with whom would be stored in the core and pass
// the push services.
func noticeTitle(kind, name string) notify.Text {
	if kind == store.KindGroup {
		return notify.Text{"de": "Neue Nachricht in " + name, "en": "New message in " + name}
	}
	return notify.Text{"de": "Neue Direktnachricht", "en": "New direct message"}
}

// mute mutes or unmutes a conversation for the caller and tells the
// caller's other tabs.
func (a *API) mute(w http.ResponseWriter, r *http.Request, subject string) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Muted *bool `json:"muted"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Muted == nil {
		writeError(w, http.StatusBadRequest, "invalid_muted")
		return
	}
	out := struct {
		ConversationID int64 `json:"conversation_id"`
		Muted          bool  `json:"muted"`
	}{id, *in.Muted}
	err := a.hub.InOrder(func() error {
		if err := a.store.SetMuted(r.Context(), subject, id, out.Muted); err != nil {
			return err
		}
		a.hub.Publish(events.Muted, out, []string{subject})
		a.opts.Counter.Touch(subject)
		return nil
	})
	if err != nil {
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
