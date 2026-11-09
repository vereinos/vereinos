import { describe, expect, it } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { CONSENT_SOURCE, INBOX_PATH, parseConsent, parseInbox } from '@/lib/inbox';
import { deskBody } from '@/test/desk';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';

const LIST = '/api/v1/inbox';
const CONSENT = '/api/v1/inbox/consent';

function doc(id: string, over: Record<string, unknown> = {}) {
  return {
    id,
    source: 'verwaltung',
    kind: 'invitation',
    title: { de: `Einladung ${id}`, en: `Invitation ${id}` },
    filename: `Einladung ${id}.pdf`,
    size: 2048,
    way: 'digital',
    deliveredAt: '2026-10-25T08:00:00Z',
    ...over,
  };
}

function consent(over: Record<string, unknown> = {}) {
  return { member: true, given: false, prompt: 'open', ...over };
}

/** An inbox API that keeps the consent like the core. */
function inboxApi({ items = [doc('a')] as unknown[], state = consent() } = {}) {
  const s = { consent: { ...state } as Record<string, unknown>, puts: [] as unknown[] };
  const routes = {
    [`GET ${LIST}`]: () => jsonResponse({ items, unopened: 1 }),
    [`GET ${CONSENT}`]: () => jsonResponse(s.consent),
    [`PUT ${CONSENT}`]: (init?: RequestInit) => {
      const body = JSON.parse(String(init?.body)) as { given?: boolean; prompt?: string };
      s.puts.push(body);
      if (body.given !== undefined) {
        s.consent = { ...s.consent, given: body.given, ...(body.given ? { since: '2026-10-25T09:00:00Z', by: 'self' } : {}) };
      }
      if (body.prompt) s.consent = { ...s.consent, prompt: body.prompt };
      return jsonResponse(s.consent);
    },
  };
  return { s, routes };
}

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const wizard = (c: ParentNode) => c.querySelector('[data-consent-wizard]');

describe('inbox page', () => {
  it('lists documents with download, unopened label and protocol', async () => {
    const api = inboxApi({
      items: [
        doc('a', { hintAt: '2026-10-25T08:01:00Z' }),
        doc('b', { openedAt: '2026-10-25T10:00:00Z', title: { de: '<b>Bescheid</b>' }, way: 'print' }),
      ],
      state: consent({ given: true, since: '2026-01-02T00:00:00Z', by: 'self' }),
    });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Postfach');
    const [a, b] = [...app.container.querySelectorAll<HTMLElement>('article[data-document]')];
    expect(a?.textContent).toContain('Neu');
    expect(a?.querySelector('h3.font-bold')?.textContent).toBe('Einladung a');
    const link = a?.querySelector('a[download]');
    expect(link?.getAttribute('href')).toBe('/api/v1/inbox/a/file');
    expect(link?.getAttribute('download')).toBe('Einladung a.pdf');
    expect(link?.textContent).toBe('Herunterladen');
    expect(a?.querySelector('details')?.textContent).toContain('Hinweis versandt:');
    expect(a?.querySelector('details')?.textContent).toContain('Geöffnet:noch nicht');
    // Opened: no label; text stays text; print says so and has no hint step.
    expect(b?.textContent).not.toContain('Neu');
    expect(b?.textContent).toContain('<b>Bescheid</b>');
    expect(b?.querySelector('h3 b')).toBeNull();
    expect(b?.textContent).toContain('auch per Post');
    expect(b?.querySelector('details')?.textContent).not.toContain('Hinweis versandt');
    // Consent given: no wizard, the state with "Widerrufen".
    expect(wizard(app.container)).toBeNull();
    expect(app.text()).toContain('Eingeschaltet seit 2. Januar 2026');
  });

  it('opens the document of /postfach/<id> with its protocol', async () => {
    stubApi({ routes: inboxApi({ items: [doc('a'), doc('b')], state: consent({ given: true }) }).routes });
    const app = await renderApp({ path: `${INBOX_PATH}/b` });
    await flush();
    const b = app.container.querySelector<HTMLElement>('article[data-document="b"]');
    expect(b?.querySelector('details')?.open).toBe(true);
    expect(document.activeElement).toBe(b);
    expect(app.container.querySelector<HTMLDetailsElement>('article[data-document="a"] details')?.open).toBe(false);
  });

  it('says when there is nothing and when loading fails', async () => {
    stubApi({ routes: inboxApi({ items: [] }).routes });
    let app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(app.text()).toContain('Noch keine Dokumente.');
    stubApi({ routes: { [`GET ${LIST}`]: () => jsonResponse({ error: 'internal' }, 500), [`GET ${CONSENT}`]: () => jsonResponse(consent()) } });
    app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Das Postfach lässt sich gerade nicht laden.');
  });

  it('the wizard explains delivery; "Einwilligen" stores the consent', async () => {
    const api = inboxApi();
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: INBOX_PATH });
    await flush();
    const w = wizard(app.container);
    expect(w?.textContent).toContain('Dokumente des Vereins gelten als zugestellt, wenn sie hier liegen und du darauf hingewiesen wurdest.');
    // How the notice comes and what follows without opening.
    expect(w?.textContent).toContain('als Benachrichtigung hier im Portal (die Glocke oben), nicht per E-Mail');
    expect(w?.textContent).toContain('in der Regel nach 7 Tagen zusätzlich per Post');
    expect([...(w?.querySelectorAll('button') ?? [])].map((b) => b.textContent)).toEqual(['Einwilligen', 'Später', 'Jetzt nicht']);
    await click(button(app.container, 'Einwilligen'));
    await flush();
    expect(api.s.puts).toEqual([{ given: true }]);
    expect(wizard(app.container)).toBeNull();
    expect(app.container.querySelector('[role="status"]')?.textContent).toContain('Danke!');
    expect(app.text()).toContain('Eingeschaltet seit');
  });

  it('"Später" and "Jetzt nicht" store the choice and say what follows', async () => {
    const api = inboxApi();
    stubApi({ routes: api.routes });
    let app = await renderApp({ path: INBOX_PATH });
    await flush();
    await click(button(app.container, 'Später'));
    await flush();
    expect(api.s.puts).toEqual([{ prompt: 'later' }]);
    expect(wizard(app.container)).toBeNull();
    expect(app.text()).toContain('Dein Schreibtisch erinnert dich daran.');
    // Undecided, not switched off.
    expect(app.text()).toContain('Noch nicht eingerichtet.');
    expect(app.text()).not.toContain('Ausgeschaltet');

    const api2 = inboxApi();
    stubApi({ routes: api2.routes });
    app = await renderApp({ path: INBOX_PATH });
    await flush();
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(api2.s.puts).toEqual([{ prompt: 'dismissed' }]);
    expect(app.text()).toContain('im Menü unter „Digitale Zustellung“');
    // It can be started again on the page.
    await click(button(app.container, 'Digitale Zustellung einrichten'));
    expect(wizard(app.container)).not.toBeNull();
  });

  it('a dismissed wizard stays away, the menu entry starts it again', async () => {
    stubApi({ routes: inboxApi({ state: consent({ prompt: 'dismissed' }) }).routes });
    let app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(wizard(app.container)).toBeNull();
    expect(app.text()).toContain('Ausgeschaltet. Wichtige Dokumente kommen per Post.');
    stubApi({ routes: inboxApi({ state: consent({ prompt: 'dismissed' }) }).routes });
    app = await renderApp({ path: `${INBOX_PATH}?einwilligung` });
    await flush();
    expect(wizard(app.container)).not.toBeNull();
  });

  it('withdrawing asks once more', async () => {
    const api = inboxApi({ state: consent({ given: true, since: '2026-01-02T00:00:00Z', by: 'admin' }) });
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(app.text()).toContain('vom Vorstand nach deinem Formular eingetragen');
    await click(button(app.container, 'Widerrufen'));
    expect(api.s.puts).toEqual([]);
    expect(app.text()).toContain('Wirklich widerrufen?');
    await click(button(app.container, 'Ja, widerrufen'));
    await flush();
    expect(api.s.puts).toEqual([{ given: false }]);
    expect(app.text()).toContain('Widerrufen. Wichtige Dokumente kommen wieder per Post.');
  });

  it('without a member there is no wizard, but an explanation', async () => {
    stubApi({ routes: inboxApi({ items: [], state: consent({ member: false }) }).routes });
    const app = await renderApp({ path: `${INBOX_PATH}?einwilligung` });
    await flush();
    expect(wizard(app.container)).toBeNull();
    const main = app.container.querySelector('main');
    expect(main?.textContent).toContain('Digitale Zustellung gibt es für Mitglieder des Vereins.');
    expect(main?.textContent).not.toContain('Digitale Zustellung einrichten');
  });

  it('a failed load of the consent says so and tries again', async () => {
    const api = inboxApi();
    let fail = true;
    const get = api.routes[`GET ${CONSENT}`];
    api.routes[`GET ${CONSENT}`] = () => (fail ? jsonResponse({ error: 'internal' }, 500) : get());
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: INBOX_PATH });
    await flush();
    expect(app.text()).toContain('Ob die digitale Zustellung eingerichtet ist, lässt sich gerade nicht laden.');
    fail = false;
    const section = app.container.querySelector('section[aria-labelledby="inbox-consent"]');
    await click(button(section ?? app.container, 'Erneut versuchen'));
    await flush();
    expect(app.text()).not.toContain('lässt sich gerade nicht laden.');
    expect(wizard(app.container)).not.toBeNull();
  });

  it('a failed choice keeps the wizard with an error', async () => {
    const api = inboxApi();
    api.routes[`PUT ${CONSENT}`] = () => jsonResponse({ error: 'internal' }, 500);
    stubApi({ routes: api.routes });
    const app = await renderApp({ path: INBOX_PATH });
    await flush();
    await click(button(app.container, 'Einwilligen'));
    await flush();
    expect(wizard(app.container)?.textContent).toContain('Das hat nicht geklappt.');
  });
});

describe('inbox on the desk', () => {
  it('the reminder card has "Jetzt nicht", which dismisses the wizard', async () => {
    const puts: unknown[] = [];
    const card = { source: CONSENT_SOURCE, id: 'consent', title: { key: 'inboxConsent.title' }, text: { key: 'inboxConsent.text' }, url: INBOX_PATH };
    const unopened = { source: 'core.inbox', id: 'd1', title: { byLang: { de: 'Einladung' } }, text: { key: 'inbox.unopened' }, url: `${INBOX_PATH}/d1`, at: '2026-10-25T08:00:00Z' };
    stubApi({
      routes: {
        'GET /api/v1/desk': () =>
          jsonResponse(deskBody({ active: ['new', 'wizards'], sections: { today: [], new: [unopened], tiles: [], wizards: [card] } })),
        [`PUT ${CONSENT}`]: (init) => {
          puts.push(JSON.parse(String(init?.body)));
          return jsonResponse(consent({ prompt: 'dismissed' }));
        },
      },
    });
    const app = await renderApp();
    await flush();
    expect(app.text()).toContain('Dokumente digital empfangen');
    expect(app.text()).toContain('Neues Dokument im Postfach');
    expect(app.container.querySelector(`a[href="${INBOX_PATH}/d1"]`)?.textContent).toBe('Einladung');
    await click(button(app.container, 'Jetzt nicht'));
    await flush();
    expect(puts).toEqual([{ prompt: 'dismissed' }]);
    expect(app.text()).not.toContain('Willige ein');
    expect(app.container.querySelector('[role="status"]')?.textContent).toContain('im Menü unter „Digitale Zustellung“');
  });

  it('the settings menu has "Digitale Zustellung"', async () => {
    const fetchMock = stubApi({ routes: inboxApi().routes });
    const app = await renderApp({ path: '/kalender' });
    await flush();
    const link = [...app.container.querySelectorAll('[role="dialog"] a')].find((a) => a.textContent === 'Digitale Zustellung');
    expect(link?.getAttribute('href')).toBe('/postfach?einwilligung');
    expect(calls(fetchMock)).not.toContain(`PUT ${CONSENT}`);
  });
});

describe('inbox parsing and texts', () => {
  it('drops entries that do not fit', () => {
    const items = parseInbox({ items: [doc('a'), { id: 'x' }, doc('b', { deliveredAt: 'nie' }), doc('c', { way: 'fax' })] });
    expect(items.map((d) => d.id)).toEqual(['a', 'c']);
    expect(items[1]?.way).toBe('digital');
    expect(() => parseInbox({})).toThrow();
  });

  it('reads the consent', () => {
    expect(parseConsent({ given: true, member: true, since: '2026-01-02T00:00:00Z', by: 'self', prompt: 'x' })).toEqual({
      member: true,
      given: true,
      since: new Date('2026-01-02T00:00:00Z'),
      by: 'self',
      prompt: 'open',
    });
    expect(() => parseConsent({ member: true })).toThrow();
  });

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
      for (const state of [consent(), consent({ given: true, since: '2026-01-02T00:00:00Z', by: 'admin' }), consent({ prompt: 'dismissed' })]) {
        stubApi({ routes: inboxApi({ items: [doc('a', { way: 'print' }), doc('b')], state }).routes });
        await renderApp({ path: `${INBOX_PATH}/a`, settings: { scheme: 'system', language }, i18nOptions });
        await flush();
      }
      expect(missing).toEqual([]);
    });
  }
});
