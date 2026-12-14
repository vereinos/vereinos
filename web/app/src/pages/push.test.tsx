import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import swSource from '../../public/sw.js?raw';
import { NOTIFICATION_SETTINGS_PATH, NOTIFICATIONS_PATH } from '@/lib/notifications';
import { browserAndSystem, clearLater, DEVICE_KEY, forgetBrave, HINT_KEY, isBrave, parseDevices, PUSH_CONSENT_VERSION, setHintChoice } from '@/lib/push';
import { calls, click, flush, jsonResponse, renderApp, settingsButton, stubApi } from '@/test/render';

const BASE = '/api/v1/notifications/push';
const LIST = '/api/v1/notifications';
const SETTINGS = '/api/v1/notifications/settings';
// 65 bytes, base64url: the shape of a P-256 key.
const KEY = 'B' + 'A'.repeat(86);
const keyBytes = () => Uint8Array.from(atob(KEY.replace(/-/g, '+').replace(/_/g, '/') + '='), (c) => c.charCodeAt(0));

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${container.textContent}`);
  return b as HTMLElement;
}

const hasButton = (container: ParentNode, text: string) =>
  [...container.querySelectorAll('button, a')].some((e) => e.textContent?.trim() === text);

const live = () => [...document.querySelectorAll('[aria-live]')].map((e) => e.textContent).join(' ');

interface FakeBrowser {
  requestPermission: ReturnType<typeof vi.fn>;
  subscribe: ReturnType<typeof vi.fn>;
  unsubscribe: ReturnType<typeof vi.fn>;
  register: ReturnType<typeof vi.fn>;
  /** Whether requestPermission ran inside a click event. */
  inClick: boolean[];
}

/** A browser with push: Notification, PushManager and a service worker. */
function fakePush({ perm = 'default' as NotificationPermission, answer = 'granted' as NotificationPermission, subscribed = false } = {}) {
  const unsubscribe = vi.fn(async () => true);
  let current: PushSubscription | null = null;
  const makeSub = () =>
    ({
      endpoint: 'https://fcm.googleapis.com/fcm/send/abc',
      options: { applicationServerKey: keyBytes().buffer },
      toJSON: () => ({ endpoint: 'https://fcm.googleapis.com/fcm/send/abc', keys: { p256dh: KEY, auth: 'AAAAAAAAAAAAAAAAAAAAAA' } }),
      getKey: () => null,
      unsubscribe: async () => {
        current = null;
        return unsubscribe();
      },
    }) as unknown as PushSubscription;
  if (subscribed) current = makeSub();
  const subscribe = vi.fn(async () => {
    current = makeSub();
    return current;
  });
  const pushManager = { getSubscription: async () => current, subscribe };
  const reg = { pushManager };
  const register = vi.fn(async () => reg);
  const fake: FakeBrowser = { requestPermission: vi.fn(), subscribe, unsubscribe, register, inClick: [] };
  const N = { permission: perm } as { permission: NotificationPermission; requestPermission?: () => Promise<NotificationPermission> };
  fake.requestPermission.mockImplementation(async () => {
    fake.inClick.push(window.event?.type === 'click');
    N.permission = answer;
    return answer;
  });
  N.requestPermission = fake.requestPermission as unknown as () => Promise<NotificationPermission>;
  vi.stubGlobal('Notification', N);
  vi.stubGlobal('PushManager', function PushManager() {});
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: { register, ready: Promise.resolve(reg), getRegistration: async () => reg },
  });
  return fake;
}

afterEach(() => {
  Reflect.deleteProperty(navigator, 'serviceWorker');
  Reflect.deleteProperty(navigator, 'brave');
  forgetBrave();
});

/** Brave: navigator.brave.isBrave() answers true. */
function fakeBrave() {
  const check = vi.fn(async () => true);
  Object.defineProperty(navigator, 'brave', { configurable: true, value: { isBrave: check } });
  return check;
}

const device = (id: string, label = 'Firefox auf Android', consentCurrent = true) => ({
  id,
  label,
  createdAt: '2026-10-20T08:00:00Z',
  consentAt: '2026-10-20T08:00:00Z',
  consentCurrent,
});

function listRoutes(extra: Record<string, (init?: RequestInit) => Response | Promise<Response>> = {}) {
  return {
    [`GET ${LIST}`]: () => jsonResponse({ items: [], more: false }),
    [`GET ${BASE}/key`]: () => jsonResponse({ key: KEY }),
    [`POST ${BASE}/devices`]: () => jsonResponse({ id: 'dev-1' }),
    [`PUT ${BASE}/devices/dev-1`]: () => new Response(null, { status: 204 }),
    [`GET ${BASE}/devices`]: () => jsonResponse({ devices: [] }),
    [`GET ${SETTINGS}`]: () => jsonResponse({ sources: [] }),
    ...extra,
  };
}

describe('push hint in the list', () => {
  it('"Einschalten" only opens the dialog; "Erlauben" asks the browser in its click and subscribes', async () => {
    const fake = fakePush();
    const fetchMock = stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.text()).toContain('Auf diesem Gerät Bescheid bekommen?');
    expect(app.text()).toContain('„Profil und Einstellungen → Benachrichtigungen“');
    await click(button(app.container, 'Einschalten'));
    expect(fake.requestPermission).not.toHaveBeenCalled();
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('nur der Titel');
    expect(dialog.textContent).toContain('teils in den USA');
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(fake.requestPermission).toHaveBeenCalledTimes(1);
    expect(fake.inClick).toEqual([true]);
    expect(fake.register).toHaveBeenCalledWith('/sw.js', { scope: '/' });
    expect(fake.subscribe).toHaveBeenCalledTimes(1);
    const post = fetchMock.mock.calls.find(([u, i]) => u === `${BASE}/devices` && i?.method === 'POST');
    const body = JSON.parse(String(post?.[1]?.body)) as Record<string, unknown>;
    expect(body.endpoint).toBe('https://fcm.googleapis.com/fcm/send/abc');
    expect(body.lang).toBe('de');
    expect(body.consentVersion).toBe(PUSH_CONSENT_VERSION);
    expect(window.localStorage.getItem(DEVICE_KEY)).toBe('dev-1');
    expect(app.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
    expect(live()).toContain('Mitteilungen sind auf diesem Gerät eingeschaltet.');
  });

  it('the notice on the third country stands before "Erlauben" and describes it, also for "Noch einmal versuchen"', async () => {
    fakePush({ answer: 'denied' });
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    const dialog = document.querySelector('dialog[open]')!;
    const check = (name: string) => {
      const allow = button(dialog, name);
      const id = allow.getAttribute('aria-describedby');
      expect(id).toBeTruthy();
      const notice = document.getElementById(id!)!;
      expect(dialog.contains(notice)).toBe(true);
      expect(notice.compareDocumentPosition(allow) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      for (const part of [
        'Google, Apple, Microsoft oder Mozilla',
        'teils in den USA',
        'Für Apple und Mozilla',
        'keine anderen Garantien',
        'US-Behörden',
        'Ende-zu-Ende verschlüsselt',
        `Mit „${name}“ willigst du in diese Übermittlung ein.`,
      ]) {
        expect(notice.textContent).toContain(part);
      }
      expect(dialog.textContent).toContain(`Nach „${name}“ fragt dein Browser`);
    };
    check('Erlauben');
    await click(button(dialog, 'Erlauben'));
    await flush();
    check('Noch einmal versuchen');
    expect(dialog.textContent).not.toContain('„Erlauben“');
  });

  it('after an error the consent names "Noch einmal versuchen" too', async () => {
    const fake = fakePush();
    fake.requestPermission.mockImplementation(async () => {
      throw new Error('broken');
    });
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    const dialog = document.querySelector('dialog[open]')!;
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(dialog.textContent).toContain('Die Mitteilungen ließen sich nicht einschalten.');
    expect(dialog.textContent).toContain('Mit „Noch einmal versuchen“ willigst du in diese Übermittlung ein.');
    expect(dialog.textContent).not.toContain('Mit „Erlauben“');
  });

  it('"Jetzt nicht" in the dialog closes it without asking the browser and is remembered like in the hint', async () => {
    const fake = fakePush();
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    await click(button(document.querySelector('dialog[open]')!, 'Jetzt nicht'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(fake.requestPermission).not.toHaveBeenCalled();
    expect(app.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
    expect(window.localStorage.getItem(HINT_KEY)).toBe('notNow');
    expect(live()).toContain('Profil und Einstellungen → Benachrichtigungen');
  });

  it('Escape only closes the dialog and remembers nothing', async () => {
    fakePush();
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    document.querySelector('dialog[open]')!.dispatchEvent(new Event('cancel', { cancelable: true }));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(window.localStorage.getItem(HINT_KEY)).toBeNull();
    expect(app.text()).toContain('Auf diesem Gerät Bescheid bekommen?');
  });

  it('says what happens while the browser asks', async () => {
    const fake = fakePush();
    let answer: (p: NotificationPermission) => void = () => undefined;
    fake.requestPermission.mockImplementation(() => new Promise<NotificationPermission>((r) => (answer = r)));
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    await click(button(document.querySelector('dialog[open]')!, 'Erlauben'));
    expect(live()).toContain('Dein Browser fragt jetzt nach.');
    answer('default');
    await flush();
  });

  it.each([
    ['Später', 'later'],
    ['Jetzt nicht', 'notNow'],
  ])('"%s" hides the hint and is remembered', async (label, stored) => {
    const fake = fakePush();
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, label));
    await flush();
    expect(app.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
    expect(window.localStorage.getItem(HINT_KEY)).toBe(stored);
    // It says where to find it, and the focus does not fall to body.
    expect(live()).toContain('In Ordnung.');
    expect(document.activeElement?.textContent).toContain('In Ordnung.');
    expect(fake.requestPermission).not.toHaveBeenCalled();
    const again = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(again.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
  });

  it('"Später" ends at the next sign-in, "Jetzt nicht" stays', () => {
    setHintChoice('later');
    clearLater();
    expect(window.localStorage.getItem(HINT_KEY)).toBeNull();
    setHintChoice('notNow');
    clearLater();
    expect(window.localStorage.getItem(HINT_KEY)).toBe('notNow');
  });

  it('explains how to allow it when the browser says no', async () => {
    fakePush({ answer: 'denied' });
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Einschalten'));
    await click(button(document.querySelector('dialog[open]')!, 'Erlauben'));
    await flush();
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('Website-Einstellungen des Browsers');
    // The decision fell: "Schließen", not "Jetzt nicht"; trying again stays.
    expect(hasButton(dialog, 'Jetzt nicht')).toBe(false);
    expect(hasButton(dialog, 'Noch einmal versuchen')).toBe(true);
    await click(button(dialog, 'Schließen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(window.localStorage.getItem(HINT_KEY)).toBeNull();
  });

  it('tells iPhone users in Safari how to get it', async () => {
    const ua = vi.spyOn(window.navigator, 'userAgent', 'get').mockReturnValue(
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1',
    );
    try {
      stubApi({ routes: listRoutes() });
      const app = await renderApp({ path: NOTIFICATIONS_PATH });
      await flush();
      expect(app.text()).toContain('Auf diesem Gerät Bescheid bekommen?');
      expect(app.text()).toContain('Home-Bildschirm');
      expect(hasButton(app.container, 'Einschalten')).toBe(false);
    } finally {
      ua.mockRestore();
    }
  });

  it('is not shown without PushManager, once decided in the browser or with a subscription', async () => {
    stubApi({ routes: listRoutes() });
    let app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
    fakePush({ perm: 'denied' });
    app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.text()).not.toContain('Auf diesem Gerät Bescheid bekommen?');
  });
});

describe('when turning push on fails', () => {
  async function openDialog(path = NOTIFICATIONS_PATH) {
    const app = await renderApp({ path });
    await flush();
    await click(button(app.container, path === NOTIFICATIONS_PATH ? 'Einschalten' : 'Auf diesem Gerät einschalten'));
    await flush();
    return { app, dialog: document.querySelector('dialog[open]')! };
  }
  const helpLinks = (dialog: Element) => [...dialog.querySelectorAll('a')].map((a) => a.getAttribute('href'));

  it('says the push service is blocked when subscribing fails with AbortError', async () => {
    const fake = fakePush();
    fake.subscribe.mockRejectedValue(new DOMException('Registration failed - push service error', 'AbortError'));
    const fetchMock = stubApi({ routes: listRoutes() });
    const { dialog } = await openDialog();
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(dialog.textContent).toContain('Dein Browser lässt keine Anmeldung beim Mitteilungsdienst zu');
    expect(dialog.textContent).not.toContain('brave://settings/privacy');
    expect(dialog.textContent).not.toContain('ließen sich nicht einschalten');
    expect(helpLinks(dialog)).toEqual(['/hilfe/mitteilungen#blockiert']);
    expect(hasButton(dialog, 'Noch einmal versuchen')).toBe(true);
    expect(calls(fetchMock)).not.toContain(`POST ${BASE}/devices`);
  });

  it('names the setting of Brave, asked when the dialog opens', async () => {
    const fake = fakePush();
    const check = fakeBrave();
    fake.subscribe.mockRejectedValue(new DOMException('Registration failed - push service error', 'AbortError'));
    stubApi({ routes: listRoutes() });
    const { dialog } = await openDialog();
    expect(check).toHaveBeenCalledTimes(1);
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(fake.inClick).toEqual([true]);
    // Two sentences of their own in the live region, not one put together.
    const said = [...dialog.querySelectorAll('[aria-live="assertive"] > p')].map((p) => p.textContent);
    expect(said).toHaveLength(2);
    expect(said[0]).toContain('Dein Browser lässt keine Anmeldung beim Mitteilungsdienst zu');
    expect(said[0]).not.toContain('Brave');
    expect(said[1]).toContain('In Brave: brave://settings/privacy öffnen, „Google-Dienste für Push-Nachrichten verwenden“ einschalten');
    expect(helpLinks(dialog)).toEqual(['/hilfe/mitteilungen#blockiert']);
    expect(check).toHaveBeenCalledTimes(1);
  });

  it('says the same on the device page when the service worker cannot register', async () => {
    const fake = fakePush();
    const check = fakeBrave();
    fake.register.mockRejectedValue(new DOMException('blocked', 'NotAllowedError'));
    stubApi({ routes: listRoutes() });
    await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    // The device page asks before the dialog opens.
    expect(check).toHaveBeenCalledTimes(1);
    const { dialog } = await openDialog(NOTIFICATION_SETTINGS_PATH);
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(dialog.textContent).toContain('brave://settings/privacy');
    expect(helpLinks(dialog)).toEqual(['/hilfe/mitteilungen#blockiert']);
  });

  it('keeps "denied" when the browser refuses the permission', async () => {
    fakePush({ answer: 'denied' });
    stubApi({ routes: listRoutes() });
    const { dialog } = await openDialog();
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(dialog.textContent).toContain('Website-Einstellungen des Browsers');
    expect(dialog.textContent).not.toContain('Mitteilungsdienst zu');
    expect(helpLinks(dialog)).toEqual([]);
  });

  it('says it failed when the core answers 500', async () => {
    fakePush();
    stubApi({ routes: listRoutes({ [`POST ${BASE}/devices`]: () => jsonResponse({ error: 'internal' }, 500) }) });
    const { dialog } = await openDialog();
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(dialog.textContent).toContain('Die Mitteilungen ließen sich nicht einschalten.');
    expect(dialog.textContent).not.toContain('Mitteilungsdienst zu');
  });

  it('says the browser cannot do it when PushManager is gone, without asking', async () => {
    const fake = fakePush();
    stubApi({ routes: listRoutes() });
    const { dialog } = await openDialog();
    Reflect.deleteProperty(window, 'PushManager');
    await click(button(dialog, 'Erlauben'));
    await flush();
    expect(fake.requestPermission).not.toHaveBeenCalled();
    expect(dialog.textContent).toContain('Dieser Browser kann keine Mitteilungen anzeigen.');
    expect(hasButton(dialog, 'Noch einmal versuchen')).toBe(false);
    // The only way on is the main button "Schließen".
    const close = [...dialog.querySelectorAll('button')].filter((b) => b.textContent?.trim() === 'Schließen');
    expect(close).toHaveLength(1);
    expect(close[0]?.className).toContain('bg-primary');
    expect(close[0]?.className).not.toContain('bg-transparent');
  });

  it('isBrave is false without navigator.brave or when it throws, and asks once', async () => {
    expect(await isBrave()).toBe(false);
    forgetBrave();
    Object.defineProperty(navigator, 'brave', { configurable: true, value: { isBrave: () => Promise.reject(new Error('x')) } });
    expect(await isBrave()).toBe(false);
    forgetBrave();
    const check = fakeBrave();
    expect(await isBrave()).toBe(true);
    expect(await isBrave()).toBe(true);
    expect(check).toHaveBeenCalledTimes(1);
  });
});

describe('push devices in the settings', () => {
  it('lists the devices, marks this one and signs one off with DELETE', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({
      routes: listRoutes({
        [`GET ${BASE}/devices`]: () => jsonResponse({ devices: [device('dev-1'), device('dev-2', '')] }),
        [`DELETE ${BASE}/devices/dev-1`]: () => new Response(null, { status: 204 }),
        [`DELETE ${BASE}/devices/dev-2`]: () => new Response(null, { status: 204 }),
      }),
    });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    const items = [...app.container.querySelectorAll('main li')];
    expect(items).toHaveLength(2);
    expect(items[0]?.textContent).toContain('Firefox auf Android');
    expect(items[0]?.textContent).toContain('Dieses Gerät');
    expect(items[1]?.textContent).toContain('Unbekanntes Gerät');
    expect(items[1]?.textContent).not.toContain('Dieses Gerät');
    // This device is on: no button to turn it on.
    expect(hasButton(app.container, 'Auf diesem Gerät einschalten')).toBe(false);

    await click(items[1]!.querySelector('button'));
    await flush();
    expect(calls(fetchMock)).toContain(`DELETE ${BASE}/devices/dev-2`);
    expect(fake.unsubscribe).not.toHaveBeenCalled();
    expect(live()).toContain('Unbekanntes Gerät bekommt keine Mitteilungen mehr.');

    await click(app.container.querySelector('main li button'));
    await flush();
    expect(calls(fetchMock)).toContain(`DELETE ${BASE}/devices/dev-1`);
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
    expect(app.text()).toContain('Noch bekommt kein Gerät Mitteilungen.');
    expect(hasButton(app.container, 'Auf diesem Gerät einschalten')).toBe(true);
  });

  it('shows a hint instead of the button without PushManager', async () => {
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    expect(app.text()).toContain('Dieser Browser kann keine Mitteilungen anzeigen.');
    expect(hasButton(app.container, 'Auf diesem Gerät einschalten')).toBe(false);
  });

  it('reads the permission again when the person comes back to the tab', async () => {
    fakePush({ perm: 'denied' });
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    expect(app.text()).toContain('Website-Einstellungen des Browsers');
    expect(hasButton(app.container, 'Auf diesem Gerät einschalten')).toBe(false);
    await click(button(app.container, 'Noch einmal versuchen'));
    expect(live()).toContain('Dein Browser blockiert sie noch.');
    // Allowed in the site settings, then back in the tab.
    (Notification as unknown as { permission: NotificationPermission }).permission = 'default';
    document.dispatchEvent(new Event('visibilitychange'));
    await flush();
    expect(hasButton(app.container, 'Auf diesem Gerät einschalten')).toBe(true);
  });

  it('turns push on from the settings through the same dialog', async () => {
    const fake = fakePush();
    stubApi({ routes: listRoutes() });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    await click(button(app.container, 'Auf diesem Gerät einschalten'));
    expect(fake.requestPermission).not.toHaveBeenCalled();
    await click(button(document.querySelector('dialog[open]')!, 'Erlauben'));
    await flush();
    expect(fake.inClick).toEqual([true]);
    expect(live()).toContain('Mitteilungen sind auf diesem Gerät eingeschaltet.');
    // The button is gone: the focus is on the heading of the section.
    expect(document.activeElement?.textContent).toBe('Mitteilungen auf diesen Geräten');
  });
});

describe('push and the app', () => {
  it('confirms this device at the start with PUT, never with POST', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({ routes: listRoutes() });
    await renderApp();
    await flush();
    const put = fetchMock.mock.calls.find(([u, i]) => u === `${BASE}/devices/dev-1` && i?.method === 'PUT');
    expect(JSON.parse(String(put?.[1]?.body))).toMatchObject({ endpoint: 'https://fcm.googleapis.com/fcm/send/abc', lang: 'de' });
    expect(calls(fetchMock)).not.toContain(`POST ${BASE}/devices`);
    expect(fake.unsubscribe).not.toHaveBeenCalled();
    expect(window.localStorage.getItem(DEVICE_KEY)).toBe('dev-1');
  });

  it('a device signed off on another device stays off', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({ routes: listRoutes({ [`PUT ${BASE}/devices/dev-1`]: () => jsonResponse({ error: 'not_found' }, 404) }) });
    await renderApp();
    await flush();
    expect(calls(fetchMock)).toContain(`PUT ${BASE}/devices/dev-1`);
    expect(calls(fetchMock)).not.toContain(`POST ${BASE}/devices`);
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(fake.subscribe).not.toHaveBeenCalled();
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
  });

  it('another account signed in here gets no subscription without the dialog', async () => {
    // The ID belongs to the account before; the core answers 404 for the new one.
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-of-alice');
    const fetchMock = stubApi({ routes: listRoutes() });
    await renderApp();
    await flush();
    expect(calls(fetchMock)).toContain(`PUT ${BASE}/devices/dev-of-alice`);
    expect(calls(fetchMock)).not.toContain(`POST ${BASE}/devices`);
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
  });

  it('a subscription without a stored device ends', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    const fetchMock = stubApi({ routes: listRoutes() });
    await renderApp();
    await flush();
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(calls(fetchMock).some((c) => c.includes(`${BASE}/devices`))).toBe(false);
  });

  it('subscribes anew when the key of the core changed and confirms the device', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({ routes: listRoutes({ [`GET ${BASE}/key`]: () => jsonResponse({ key: 'B' + 'Q'.repeat(86) }) }) });
    await renderApp();
    await flush();
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(fake.subscribe).toHaveBeenCalledTimes(1);
    expect(calls(fetchMock)).toContain(`PUT ${BASE}/devices/dev-1`);
    expect(window.localStorage.getItem(DEVICE_KEY)).toBe('dev-1');
  });

  it('signing out everywhere signs off every device of the account first', async () => {
    fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({
      routes: listRoutes({
        [`DELETE ${BASE}/devices`]: () => new Response(null, { status: 204 }),
        'POST /api/v1/auth/logout-all': () => jsonResponse({}),
      }),
    });
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    await click(button(container, 'Überall abmelden'));
    await flush();
    const order = calls(fetchMock);
    expect(order.indexOf(`DELETE ${BASE}/devices`)).toBeGreaterThan(-1);
    expect(order.indexOf(`DELETE ${BASE}/devices`)).toBeLessThan(order.indexOf('POST /api/v1/auth/logout-all'));
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
  });

  it('does not subscribe a device that was signed off', async () => {
    const fake = fakePush({ perm: 'granted' });
    const fetchMock = stubApi({ routes: listRoutes() });
    await renderApp();
    await flush();
    expect(fake.subscribe).not.toHaveBeenCalled();
    expect(calls(fetchMock)).not.toContain(`POST ${BASE}/devices`);
  });

  it('signing out of VereinOS deletes the subscription of this device first', async () => {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({
      routes: listRoutes({
        [`DELETE ${BASE}/devices/dev-1`]: () => jsonResponse({ error: 'not_found' }, 404),
        'POST /api/v1/auth/logout': () => jsonResponse({}),
      }),
    });
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    await click(button(container, 'Abmelden'));
    await flush();
    const order = calls(fetchMock);
    expect(order.indexOf(`DELETE ${BASE}/devices/dev-1`)).toBeGreaterThan(-1);
    expect(order.indexOf(`DELETE ${BASE}/devices/dev-1`)).toBeLessThan(order.indexOf('POST /api/v1/auth/logout'));
    expect(fake.unsubscribe).toHaveBeenCalled();
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
  });

  it('names the device after browser and system', () => {
    expect(browserAndSystem('Mozilla/5.0 (Android 14; Mobile; rv:131.0) Gecko/131.0 Firefox/131.0')).toEqual({ browser: 'Firefox', system: 'Android' });
    expect(
      browserAndSystem('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Edg/130.0'),
    ).toEqual({ browser: 'Edge', system: 'Windows' });
    expect(
      browserAndSystem('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1'),
    ).toEqual({ browser: 'Safari', system: 'iOS' });
  });

  it('reads the device list without endpoints and skips broken entries', () => {
    expect(parseDevices({ devices: [device('a'), { id: 'b' }, { id: 'c', createdAt: 'x' }, { ...device('d'), lastSuccessAt: '2026-10-25T08:00:00Z' }] })).toEqual([
      { id: 'a', label: 'Firefox auf Android', createdAt: new Date('2026-10-20T08:00:00Z'), consentCurrent: true },
      {
        id: 'd',
        label: 'Firefox auf Android',
        createdAt: new Date('2026-10-20T08:00:00Z'),
        lastSuccessAt: new Date('2026-10-25T08:00:00Z'),
        consentCurrent: true,
      },
    ]);
    expect(parseDevices({ devices: [device('e', 'X', false)] })[0]?.consentCurrent).toBe(false);
  });
});

describe('consent again after a new dialog', () => {
  const outdated = { [`PUT ${BASE}/devices/dev-1`]: () => jsonResponse({ error: 'consent_outdated' }, 409) };

  async function startOutdated(extra: Record<string, (init?: RequestInit) => Response | Promise<Response>> = {}) {
    const fake = fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({
      routes: listRoutes({ ...outdated, [`DELETE ${BASE}/devices/dev-1`]: () => new Response(null, { status: 204 }), ...extra }),
    });
    const app = await renderApp();
    await flush();
    return { fake, fetchMock, app };
  }

  it('asks at the start when the core answers 409 and keeps the subscription meanwhile', async () => {
    const { fake } = await startOutdated();
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog).not.toBeNull();
    expect(dialog.textContent).toContain('Weiterhin Mitteilungen bekommen?');
    expect(dialog.textContent).toContain('Wir haben den Hinweis zu Mitteilungen ergänzt.');
    expect(dialog.textContent).toContain('Mit „Erlauben“ willigst du in diese Übermittlung ein.');
    // The permission is given: the browser does not ask again.
    expect(dialog.textContent).not.toContain('fragt dein Browser');
    expect(fake.unsubscribe).not.toHaveBeenCalled();
    expect(window.localStorage.getItem(DEVICE_KEY)).toBe('dev-1');
  });

  it('"Erlauben" reports the device again with the current consent version', async () => {
    const { fake, fetchMock } = await startOutdated();
    await click(button(document.querySelector('dialog[open]')!, 'Erlauben'));
    await flush();
    const post = fetchMock.mock.calls.find(([u, i]) => u === `${BASE}/devices` && i?.method === 'POST');
    expect(JSON.parse(String(post?.[1]?.body))).toMatchObject({ endpoint: 'https://fcm.googleapis.com/fcm/send/abc', consentVersion: 1 });
    expect(fake.subscribe).not.toHaveBeenCalled();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(live()).toContain('Mitteilungen sind auf diesem Gerät eingeschaltet.');
  });

  it('"Jetzt nicht" signs the device off at the core and in the browser', async () => {
    const { fake, fetchMock } = await startOutdated();
    await click(button(document.querySelector('dialog[open]')!, 'Jetzt nicht'));
    await flush();
    expect(calls(fetchMock)).toContain(`DELETE ${BASE}/devices/dev-1`);
    expect(fake.unsubscribe).toHaveBeenCalledTimes(1);
    expect(window.localStorage.getItem(DEVICE_KEY)).toBeNull();
    expect(window.localStorage.getItem(HINT_KEY)).toBe('notNow');
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(live()).toContain('Mitteilungen sind auf diesem Gerät ausgeschaltet.');
    // The snackbar stays until it is closed.
    const snackbar = [...document.querySelectorAll('[aria-live]')].find((e) => e.textContent?.includes('ausgeschaltet'))!;
    await click(button(snackbar, 'Schließen'));
    expect(live()).not.toContain('ausgeschaltet');
  });

  it('closing changes nothing and calls no API', async () => {
    const { fake, fetchMock } = await startOutdated();
    const before = calls(fetchMock).length;
    act(() => {
      document.querySelector('dialog[open]')!.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(calls(fetchMock).length).toBe(before);
    expect(fake.unsubscribe).not.toHaveBeenCalled();
    expect(window.localStorage.getItem(DEVICE_KEY)).toBe('dev-1');
    expect(window.localStorage.getItem(HINT_KEY)).toBeNull();
    expect(live()).not.toContain('ausgeschaltet');
  });

  it('the list marks devices without consent; this one gets "Zustimmen"', async () => {
    fakePush({ perm: 'granted', subscribed: true });
    window.localStorage.setItem(DEVICE_KEY, 'dev-1');
    const fetchMock = stubApi({
      routes: listRoutes({
        ...outdated,
        [`GET ${BASE}/devices`]: () => jsonResponse({ devices: [device('dev-1', 'Firefox auf Android', false), device('dev-2', 'Safari', false), device('dev-3', 'Chrome')] }),
      }),
    });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    // The dialog of the start is closed: "Später".
    act(() => {
      document.querySelector('dialog[open]')?.dispatchEvent(new Event('cancel', { cancelable: true }));
    });
    await flush();
    const items = [...app.container.querySelectorAll('main li')];
    expect(items[0]?.textContent).toContain('Zustimmung nötig');
    expect(hasButton(items[0]!, 'Zustimmen')).toBe(true);
    expect(items[1]?.textContent).toContain('Zustimmung nötig');
    expect(hasButton(items[1]!, 'Zustimmen')).toBe(false);
    expect(items[1]?.textContent).toContain('Zustimmen geht nur auf dem Gerät selbst.');
    expect(items[0]?.textContent).not.toContain('Zustimmen geht nur');
    expect(items[2]?.textContent).not.toContain('Zustimmung nötig');
    await click(button(items[0]!, 'Zustimmen'));
    const dialog = document.querySelector('dialog[open]')!;
    expect(dialog.textContent).toContain('Wir haben den Hinweis zu Mitteilungen ergänzt.');
    await click(button(dialog, 'Erlauben'));
    await flush();
    const post = fetchMock.mock.calls.find(([u, i]) => u === `${BASE}/devices` && i?.method === 'POST');
    expect(JSON.parse(String(post?.[1]?.body))).toMatchObject({ consentVersion: 1 });
    expect(live()).toContain('Mitteilungen sind auf diesem Gerät eingeschaltet.');
  });
});

// The service worker itself, run against a fake self.
describe('sw.js', () => {
  type Listener = (e: Record<string, unknown>) => void;

  function loadWorker(fetchMock: ReturnType<typeof vi.fn> = vi.fn()) {
    const listeners: Record<string, Listener> = {};
    const shown: { title: string; options: Record<string, unknown> }[] = [];
    const opened: string[] = [];
    const windows: { url: string; focus: ReturnType<typeof vi.fn>; navigate: ReturnType<typeof vi.fn> }[] = [];
    const self = {
      location: { origin: 'https://verein.example' },
      navigator: { language: 'de-DE' },
      addEventListener: (type: string, fn: Listener) => {
        listeners[type] = fn;
      },
      registration: {
        showNotification: async (title: string, options: Record<string, unknown>) => {
          shown.push({ title, options });
        },
        pushManager: { subscribe: vi.fn() },
      },
      clients: {
        matchAll: async () => windows,
        openWindow: async (url: string) => {
          opened.push(url);
        },
      },
    };
    new Function('self', 'fetch', swSource)(self, fetchMock);
    return { listeners, shown, opened, windows };
  }

  async function fire(fn: Listener | undefined, event: Record<string, unknown>) {
    let wait: Promise<unknown> = Promise.resolve();
    fn?.({ ...event, waitUntil: (p: Promise<unknown>) => (wait = p) });
    await wait;
  }

  it('registers only push, notificationclick and pushsubscriptionchange: no fetch, no cache', () => {
    expect(Object.keys(loadWorker().listeners).sort()).toEqual(['notificationclick', 'push', 'pushsubscriptionchange']);
    expect(swSource).not.toMatch(/addEventListener\(\s*['"]fetch/);
    expect(swSource).not.toMatch(/\bcaches\b/);
  });

  it('shows only the title, with the notification ID as tag', async () => {
    const w = loadWorker();
    await fire(w.listeners.push, { data: { json: () => ({ title: 'Neues Dokument im Postfach', url: '/postfach/x', tag: 'n-1', text: 'nie' }) } });
    expect(w.shown).toEqual([
      { title: 'Neues Dokument im Postfach', options: { icon: '/icon-192.png', tag: 'n-1', data: { url: 'https://verein.example/postfach/x' } } },
    ]);
  });

  it('a tap focuses an open window and leads it to the link, else opens it; only http(s)', async () => {
    const w = loadWorker();
    const close = vi.fn();
    await fire(w.listeners.notificationclick, { notification: { close, data: { url: 'https://verein.example/benachrichtigungen' } } });
    expect(w.opened).toEqual(['https://verein.example/benachrichtigungen']);
    expect(close).toHaveBeenCalled();

    const win = { url: 'https://verein.example/', focus: vi.fn(), navigate: vi.fn(async () => undefined) };
    win.focus.mockResolvedValue(win);
    w.windows.push(win);
    await fire(w.listeners.notificationclick, { notification: { close, data: { url: 'https://verein.example/postfach/x' } } });
    expect(win.focus).toHaveBeenCalled();
    expect(win.navigate).toHaveBeenCalledWith('https://verein.example/postfach/x');
    expect(w.opened).toHaveLength(1);

    await fire(w.listeners.notificationclick, { notification: { close, data: { url: 'javascript:alert(1)' } } });
    expect(w.opened).toHaveLength(1);
  });

  it('a renewed subscription replaces the old endpoint; a device the core does not know ends', async () => {
    const unsubscribe = vi.fn(async () => true);
    const sub = { toJSON: () => ({ endpoint: 'https://fcm.googleapis.com/fcm/send/new', keys: { p256dh: KEY, auth: 'AAAAAAAAAAAAAAAAAAAAAA' } }), unsubscribe };
    let answer = 200;
    const fetchMock = vi.fn(async () => ({ status: answer }));
    const w = loadWorker(fetchMock);
    const old = { endpoint: 'https://fcm.googleapis.com/fcm/send/old', options: { applicationServerKey: keyBytes().buffer } };
    await fire(w.listeners.pushsubscriptionchange, { oldSubscription: old, newSubscription: sub });
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe(BASE + '/devices');
    expect(init.method).toBe('POST');
    expect(JSON.parse(String(init.body))).toMatchObject({ endpoint: 'https://fcm.googleapis.com/fcm/send/new', replaces: 'https://fcm.googleapis.com/fcm/send/old', label: '' });
    expect(unsubscribe).not.toHaveBeenCalled();

    answer = 404;
    await fire(w.listeners.pushsubscriptionchange, { oldSubscription: old, newSubscription: sub });
    expect(unsubscribe).toHaveBeenCalledTimes(1);

    // Without the old endpoint the app confirms the device at its next start.
    await fire(w.listeners.pushsubscriptionchange, { oldSubscription: null, newSubscription: sub });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});
