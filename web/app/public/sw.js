// Service worker of VereinOS: web push only (docs/benachrichtigungen.md#push).
// On purpose there is no fetch handler and no cache: every page and every
// answer comes from the core, as without a service worker.
'use strict';

const FALLBACK = '/benachrichtigungen';
const DEVICES = '/api/v1/notifications/push/devices';
const ICON = '/icon.svg';

/** The URL to open, absolute; only http(s), else null. */
function safeUrl(raw) {
  try {
    const u = new URL(typeof raw === 'string' && raw !== '' ? raw : FALLBACK, self.location.origin);
    return u.protocol === 'https:' || u.protocol === 'http:' ? u.href : null;
  } catch {
    return null;
  }
}

// A push carries only title, link and the ID of the notification; the
// text is read in VereinOS after signing in.
self.addEventListener('push', (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    data = {};
  }
  const title = typeof data.title === 'string' && data.title !== '' ? data.title : 'VereinOS';
  // The icon of VereinOS where the system shows an SVG (desktop); Android
  // shows the browser's own until PNG icons exist.
  const options = { icon: ICON, data: { url: safeUrl(data.url) || safeUrl(FALLBACK) } };
  if (typeof data.tag === 'string' && data.tag !== '') options.tag = data.tag;
  event.waitUntil(self.registration.showNotification(title, options));
});

// Tapping focuses an open window of VereinOS and leads it to the link, or
// opens the link.
self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = safeUrl(event.notification.data && event.notification.data.url);
  if (!url) return;
  event.waitUntil(
    (async () => {
      const own = new URL(url).origin === self.location.origin;
      const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
      const open = windows.find((c) => new URL(c.url).origin === self.location.origin);
      if (open && own) {
        const focused = await open.focus();
        if (focused && focused.url !== url && 'navigate' in focused) {
          try {
            await focused.navigate(url);
          } catch {
            // not controlled by this worker: the focused window is enough
          }
        }
        return;
      }
      await self.clients.openWindow(url);
    })(),
  );
});

// The browser renewed the subscription: the device with the old endpoint
// gets the new one. The core never creates a device here: one signed off
// meanwhile, or now of another account, answers 404 and the new
// subscription ends. Without the old endpoint, or without a session, the
// app confirms the device at its next start.
self.addEventListener('pushsubscriptionchange', (event) => {
  event.waitUntil(
    (async () => {
      const old = event.oldSubscription;
      if (!old || !old.endpoint) return;
      const sub =
        event.newSubscription ||
        (old.options && old.options.applicationServerKey
          ? await self.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: old.options.applicationServerKey })
          : null);
      if (!sub) return;
      const json = sub.toJSON();
      try {
        const res = await fetch(DEVICES, {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
          body: JSON.stringify({
            endpoint: json.endpoint,
            keys: { p256dh: json.keys && json.keys.p256dh, auth: json.keys && json.keys.auth },
            lang: (self.navigator.language || 'de').toLowerCase(),
            label: '',
            replaces: old.endpoint,
          }),
        });
        if (res.status === 404) await sub.unsubscribe();
      } catch {
        // offline: the app confirms the device at its next start
      }
    })(),
  );
});
