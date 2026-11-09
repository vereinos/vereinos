import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { NOTIFICATION_SETTINGS_PATH, NOTIFICATIONS_PATH, parsePage } from '@/lib/notifications';
import { calls, click, flush, jsonResponse, renderApp, settingsButton, stubApi } from '@/test/render';

const LIST = '/api/v1/notifications';
const SETTINGS = '/api/v1/notifications/settings';

function entry(id: string, over: Record<string, unknown> = {}) {
  return {
    id,
    source: 'imkerei',
    sourceName: { de: 'Imkerei', en: 'Beekeeping' },
    kind: 'varroa.check',
    importance: 'normal',
    title: { de: `Titel ${id}`, en: `Title ${id}` },
    createdAt: '2026-10-25T08:00:00Z',
    read: false,
    ...over,
  };
}

const items = (container: ParentNode) => [...container.querySelectorAll<HTMLElement>('main li > a, main li > button')];

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

describe('notification list', () => {
  it('shows unread and read entries, unread with a labelled dot and bold, texts only as text', async () => {
    stubApi({
      routes: {
        [`GET ${LIST}`]: () =>
          jsonResponse({
            items: [
              entry('a', { text: { de: '<b>nicht fett</b>' }, importance: 'high' }),
              entry('b', { read: true, source: 'core.setup', sourceName: undefined }),
            ],
            more: false,
          }),
      },
    });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Benachrichtigungen');
    const [unread, read] = items(app.container);
    expect(unread?.querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Ungelesen');
    expect(unread?.querySelector('.font-bold')?.textContent).toBe('Titel a');
    expect(unread?.textContent).toContain('Imkerei');
    expect(unread?.textContent).toContain('Wichtig');
    expect(unread?.textContent).toContain('<b>nicht fett</b>');
    expect(unread?.querySelector('b')).toBeNull();
    expect(read?.querySelector('[role="img"]')).toBeNull();
    expect(read?.querySelector('.font-bold')).toBeNull();
    // The core is the club.
    expect(read?.textContent).toContain('Verein');
  });

  it('says that there is nothing new without entries', async () => {
    stubApi({ routes: { [`GET ${LIST}`]: () => jsonResponse({ items: [], more: false }) } });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.text()).toContain('Gerade gibt es nichts Neues.');
  });

  it('"Mark all as read" calls read-all and shows all as read', async () => {
    const fetchMock = stubApi({
      routes: {
        [`GET ${LIST}`]: () => jsonResponse({ items: [entry('a'), entry('b')], more: false }),
        [`POST ${LIST}/read-all`]: () => new Response(null, { status: 204 }),
      },
    });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Alle als gelesen markieren'));
    await flush();
    expect(calls(fetchMock)).toContain(`POST ${LIST}/read-all`);
    expect(app.container.querySelectorAll('main [role="img"][aria-label="Ungelesen"]')).toHaveLength(0);
    expect(app.text()).toContain('Alle Benachrichtigungen sind jetzt gelesen.');
  });

  it('tapping marks read and opens a core link in the app', async () => {
    const fetchMock = stubApi({
      routes: {
        [`GET ${LIST}`]: () => jsonResponse({ items: [entry('a', { url: '/mitglieder' }), entry('b')], more: false }),
        [`POST ${LIST}/a/read`]: () => new Response(null, { status: 204 }),
        [`POST ${LIST}/b/read`]: () => new Response(null, { status: 204 }),
        'GET /api/v1/members': () => jsonResponse({ members: [] }),
      },
    });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    const [withLink, without] = items(app.container);
    expect(withLink?.getAttribute('href')).toBe('/mitglieder');
    // Without a link the entry is a button and only marks read.
    expect(without?.tagName).toBe('BUTTON');
    await click(without!);
    await flush();
    expect(calls(fetchMock)).toContain(`POST ${LIST}/b/read`);
    expect(items(app.container)[1]?.querySelector('[role="img"]')).toBeNull();

    await click(withLink!);
    await flush();
    expect(calls(fetchMock)).toContain(`POST ${LIST}/a/read`);
    expect(app.container.querySelector('h1')?.textContent).toBe('Mitglieder');
  });

  it('drops links the core would not send', () => {
    const page = parsePage({ items: [entry('a', { url: 'javascript:alert(1)' }), entry('b', { url: '//evil.example' }), { id: 'c' }], more: true });
    expect(page.items.map((n) => [n.id, n.url])).toEqual([
      ['a', undefined],
      ['b', undefined],
    ]);
    expect(page.more).toBe(true);
  });

  it('"Load more" asks for the entries before the last one', async () => {
    const fetchMock = stubApi({
      routes: {
        [`GET ${LIST}?limit=20`]: () => jsonResponse({ items: [entry('a'), entry('b')], more: true }),
        [`GET ${LIST}?limit=20&before=b`]: () => jsonResponse({ items: [entry('c')], more: false }),
      },
    });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    await click(button(app.container, 'Mehr laden'));
    await flush();
    expect(calls(fetchMock)).toContain(`GET ${LIST}?limit=20&before=b`);
    expect(items(app.container)).toHaveLength(3);
    expect(app.text()).not.toContain('Mehr laden');
  });

  it('offers to try again when the list does not load', async () => {
    let fail = true;
    stubApi({
      routes: {
        [`GET ${LIST}`]: () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ items: [entry('a')], more: false })),
      },
    });
    const app = await renderApp({ path: NOTIFICATIONS_PATH });
    await flush();
    expect(app.text()).toContain('Die Benachrichtigungen lassen sich gerade nicht laden.');
    fail = false;
    await click(button(app.container, 'Erneut versuchen'));
    await flush();
    expect(items(app.container)).toHaveLength(1);
  });
});

function settingsBody(over: { muted?: boolean; feed?: boolean } = {}) {
  return {
    sources: [
      {
        source: 'imkerei',
        name: { de: 'Imkerei', en: 'Beekeeping' },
        muted: over.muted ?? false,
        kinds: [
          { kind: 'varroa.check', name: { de: 'Varroa-Kontrolle', en: 'Varroa check' }, muted: false },
          { kind: 'feed', name: { de: 'Füttern', en: 'Feeding' }, muted: over.feed ?? false },
        ],
      },
    ],
  };
}

const switches = (container: ParentNode) => [...container.querySelectorAll<HTMLInputElement>('main input[role="switch"]')];

describe('notification settings', () => {
  it('is in the menu "Profile and settings"', async () => {
    stubApi({ routes: { [`GET ${SETTINGS}`]: () => jsonResponse(settingsBody()) } });
    const app = await renderApp();
    await flush();
    await click(settingsButton(app.container));
    const link = [...document.querySelectorAll('[role="dialog"] a')].find((a) => a.textContent === 'Benachrichtigungen');
    expect(link?.getAttribute('href')).toBe(NOTIFICATION_SETTINGS_PATH);
  });

  it('saves a switch at once: the module and each kind', async () => {
    const puts: unknown[] = [];
    stubApi({
      routes: {
        [`GET ${SETTINGS}`]: () => jsonResponse(settingsBody()),
        [`PUT ${SETTINGS}`]: (init) => {
          const body = JSON.parse(String(init?.body)) as { sources: { muted: boolean; kinds: { kind: string; muted: boolean }[] }[] };
          puts.push(body);
          const s = body.sources[0]!;
          return jsonResponse(settingsBody({ muted: s.muted, feed: s.kinds.find((k) => k.kind === 'feed')?.muted }));
        },
      },
    });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    expect(app.container.querySelector('main h2')?.textContent).toBe('Imkerei');
    let [module, varroa, feed] = switches(app.container);
    expect([module?.checked, varroa?.checked, feed?.checked]).toEqual([true, true, true]);

    await click(feed!);
    await flush();
    expect(puts.at(-1)).toEqual({
      sources: [{ source: 'imkerei', muted: false, kinds: [{ kind: 'varroa.check', muted: false }, { kind: 'feed', muted: true }] }],
    });
    [module, varroa, feed] = switches(app.container);
    expect(feed?.checked).toBe(false);
    expect(app.text()).toContain('Gespeichert.');

    await click(module!);
    await flush();
    expect((puts.at(-1) as { sources: { muted: boolean }[] }).sources[0]?.muted).toBe(true);
    [module, varroa, feed] = switches(app.container);
    expect(module?.checked).toBe(false);
    // With the module off the kinds are off and cannot be changed.
    expect(app.container.querySelector<HTMLFieldSetElement>('main fieldset')?.disabled).toBe(true);
    expect(varroa?.checked).toBe(false);
    expect(app.text()).toContain('Aus: Du bekommst von Imkerei gar nichts.');
  });

  it('puts the switch back if saving fails', async () => {
    stubApi({
      routes: {
        [`GET ${SETTINGS}`]: () => jsonResponse(settingsBody()),
        [`PUT ${SETTINGS}`]: () => jsonResponse({ error: 'internal' }, 500),
      },
    });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    await click(switches(app.container)[0]!);
    await flush();
    expect(switches(app.container)[0]?.checked).toBe(true);
    expect(app.text()).toContain('Die Einstellung ließ sich nicht speichern.');
  });

  it('says when no module sends notifications', async () => {
    stubApi({ routes: { [`GET ${SETTINGS}`]: () => jsonResponse({ sources: [] }) } });
    const app = await renderApp({ path: NOTIFICATION_SETTINGS_PATH });
    await flush();
    expect(app.text()).toContain('Noch schickt kein Modul Benachrichtigungen.');
  });
});

describe('notification translations', () => {
  for (const language of SOURCE_LANGUAGES) {
    it(`renders in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const settings = { scheme: 'system' as const, language };
      stubApi({
        routes: {
          [`GET ${LIST}`]: () => jsonResponse({ items: [entry('a', { importance: 'high' }), entry('b', { read: true, source: 'core.x' })], more: true }),
          [`GET ${SETTINGS}`]: () => jsonResponse(settingsBody({ muted: true })),
        },
      });
      const list = await renderApp({ path: NOTIFICATIONS_PATH, settings, i18nOptions });
      await flush();
      const page = await renderApp({ path: NOTIFICATION_SETTINGS_PATH, settings, i18nOptions });
      await flush();
      stubApi({ routes: { [`GET ${LIST}`]: () => jsonResponse({ items: [], more: false }) } });
      const empty = await renderApp({ path: NOTIFICATIONS_PATH, settings, i18nOptions });
      await flush();
      expect(missing).toEqual([]);
      expect(list.text()).toContain(language === 'de' ? 'Alle als gelesen markieren' : 'Mark all as read');
      expect(page.text()).toContain(language === 'de' ? 'Benachrichtigungen einstellen' : 'Notification settings');
      expect(empty.text()).toContain(language === 'de' ? 'Gerade gibt es nichts Neues.' : 'Nothing new right now.');
    });
  }
});
