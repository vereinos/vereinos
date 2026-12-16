package main

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/push"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newPush builds web push (docs/benachrichtigungen.md#push): the VAPID key
// derives its protection from key, the tokens name publicURL.
func newPush(st *store.Store, key []byte, publicURL string) (*push.Service, error) {
	return push.New(context.Background(), push.Options{Store: st, Key: key, PublicURL: publicURL})
}

// forgetDevices deletes the push devices of an account whose sessions all
// ended (recovery link, logout-all), so that a lost phone shows no more
// titles on its lock screen. It runs even when the caller stopped
// waiting. auth calls it through its hooks and does not import push.
func forgetDevices(p *push.Service) func(ctx context.Context, accountID string) error {
	return func(ctx context.Context, accountID string) error {
		_, err := p.UnsubscribeAll(context.WithoutCancel(ctx), accountID)
		return err
	}
}

// wirePush returns the mount of the session API of the devices; it lies
// below the notifications and has its own handler.
func wirePush(c *core) ([]server.Option, error) {
	api, err := push.NewHandler(c.push, c.auth)
	if err != nil {
		return nil, err
	}
	return []server.Option{server.WithAPI(push.Prefix, api)}, nil
}

// pushPurgeJob deletes devices not seen for 180 days and pushes older than
// a day.
func pushPurgeJob(p *push.Service) purgeJob {
	return purgeJob{"push devices and queue", func(ctx context.Context) error { _, err := p.Purge(ctx); return err }}
}

// notify hands its notifications to push.
var _ notify.Push = (*push.Service)(nil)
