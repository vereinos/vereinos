package syshealth

import (
	"context"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/notify"
)

// Source is the sender of the notifications of this package.
const Source = "core.system"

// Path is the page of the web UI the notifications link to.
const Path = "/verwaltung/system"

// AdminRole receives the notifications.
const AdminRole = "admin"

// Notifier sends a notification (*notify.Service).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) error
}

// kinds are the kinds of notification by check.
var kinds = map[string]string{
	CheckBackup:        "system.backup",
	CheckBackupOffsite: "system.backup",
	CheckTLS:           "system.tls",
	CheckDisk:          "system.disk",
	CheckModules:       "system.module",
	CheckCoreUpdate:    "system.update",
}

// notifyLangs are the languages of title and text.
var notifyLangs = []string{"de", "en"}

// Key is the idempotency key of a notification about c in the ISO week
// of now: a state reports at most once a week, a new level at once.
func Key(c Check, now time.Time) string {
	y, w := now.ISOWeek()
	return fmt.Sprintf("system.%s.%s.%04d-W%02d", c.key(), c.Level, y, w)
}

// notify sends one notification for every check that is warn or error.
// Titles and texts carry check, level and module ID only.
func (s *Service) notify(ctx context.Context, checks []Check, now time.Time) {
	if s.opts.Notifier == nil {
		return
	}
	for _, c := range checks {
		if c.Level != Warn && c.Level != Error {
			continue
		}
		importance := notify.Normal
		if c.Level == Error {
			importance = notify.High
		}
		title, text := texts(c)
		err := s.opts.Notifier.Send(ctx, notify.Notification{
			To:     notify.Recipient{Role: AdminRole},
			Source: Source, Kind: kinds[c.ID], Importance: importance,
			Title: title, Text: text, URL: Path, Key: Key(c, now),
		})
		if err != nil {
			s.log.WarnContext(ctx, "syshealth: a notification to the administrators failed", "check", c.ID, "err", err)
		}
	}
}

func texts(c Check) (title, text map[string]string) {
	title, text = map[string]string{}, map[string]string{}
	for _, lang := range notifyLangs {
		vars := map[string]string{"check": i18n.T(lang, "system.check."+c.ID, nil), "module": c.Detail["module"]}
		title[lang] = i18n.T(lang, "system.notify.title."+string(c.Level), vars)
		text[lang] = i18n.T(lang, "system.notify.text."+c.Code, vars)
	}
	return title, text
}
