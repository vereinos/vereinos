import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SOURCE_LANGUAGES } from '@/i18n';
import { downloadUrl, exportBase, getExport, MY_DATA_PATH, parseExport } from '@/lib/data-export';
import { goTo } from '@/lib/reload';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, settingsButton, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

vi.mock('@/lib/reload', () => ({ reloadPage: vi.fn(), goTo: vi.fn() }));

const API = '/api/v1/data-export';

function job(over: Record<string, unknown> = {}) {
  return { status: 'queued', done: 0, total: 3, created_at: '2026-11-04T10:00:00Z', finished_at: null, expires_at: null, no_account: false, parts: [], ...over };
}

const READY = job({
  status: 'ready',
  done: 3,
  finished_at: '2026-11-04T10:00:05Z',
  expires_at: '2026-11-05T10:00:05Z',
  parts: [
    { part: 'core', status: 'ok' },
    { part: 'module', module: 'imkerei', status: 'ok' },
    { part: 'module', module: 'chat', status: 'error', error: 'unavailable' },
  ],
});

/** No report: the core answers 200 null. */
const none = () => jsonResponse(null);
/** No report from an older core (during an update): 404 not_found. */
const oldNone = () => jsonResponse({ error: 'not_found' }, 404);

/** An API that answers the GETs one after the other (the last repeats). */
function exportApi(gets: (() => Response)[], extra: Record<string, (init?: RequestInit) => Response> = {}) {
  let i = 0;
  return {
    [`GET ${API}`]: () => gets[Math.min(i++, gets.length - 1)]!(),
    ...extra,
  };
}

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}" in ${container.textContent}`);
  return b as HTMLElement;
}

const main = (c: HTMLElement) => c.querySelector('main')!;

async function tick() {
  await act(async () => {
    vi.advanceTimersByTime(2000);
  });
  await flush();
  await flush();
}

afterEach(() => {
  vi.useRealTimers();
});

describe('my data page', () => {
  it('starts the report, follows its progress and offers the download until the expiry', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const mock = stubApi({
      routes: exportApi(
        [none, () => jsonResponse(job({ status: 'running', done: 2 })), () => jsonResponse(READY)],
        { [`POST ${API}`]: () => jsonResponse(job(), 202) },
      ),
    });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Meine Daten');
    expect(main(app.container).textContent).toContain('24 Stunden');

    await click(button(app.container, 'Auskunft anfordern'));
    await flush();
    expect(calls(mock)).toContain(`POST ${API}`);
    expect(main(app.container).textContent).toContain('Wartet auf einen freien Platz');
    expect(main(app.container).textContent).toContain('Auskunft angefordert');

    await tick();
    expect(main(app.container).textContent).toContain('2 von 3 Teilen gesammelt');
    const progress = app.container.querySelector('progress');
    expect(progress?.getAttribute('value')).toBe('2');
    expect(progress?.getAttribute('max')).toBe('3');
    expect(progress?.getAttribute('aria-label')).toBe('Fortschritt der Auskunft');

    await tick();
    const link = app.container.querySelector<HTMLAnchorElement>('main a[download]');
    expect(link?.getAttribute('href')).toBe(`${API}/download`);
    expect(link?.textContent).toMatch(/^Herunterladen \(bis .*2026.*\)$/);
    expect(main(app.container).textContent).toContain('Die Auskunft ist fertig.');
    // The part with an error is named; the complete ones are not.
    const problems = main(app.container).querySelector('ul')?.textContent ?? '';
    expect(problems).toContain('chat: Fehler im Modul');
    expect(problems).not.toContain('imkerei');
    expect(main(app.container).textContent).toContain('Bei 1 Teil gab es ein Problem');

    // No more polling once it is ready.
    const before = calls(mock).filter((c) => c === `GET ${API}`).length;
    await tick();
    expect(calls(mock).filter((c) => c === `GET ${API}`).length).toBe(before);
  });

  it('deletes the report', async () => {
    let deleted = false;
    stubApi({
      routes: exportApi([() => jsonResponse(READY)], {
        [`DELETE ${API}`]: () => {
          deleted = true;
          return new Response(null, { status: 204 });
        },
      }),
    });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    await click(button(app.container, 'Jetzt löschen'));
    await flush();
    expect(deleted).toBe(true);
    expect(main(app.container).textContent).toContain('Die Auskunft ist gelöscht.');
    expect(app.container.querySelector('main a[download]')).toBeNull();
    button(app.container, 'Auskunft anfordern');
  });

  it('shows a failed report with "Request again"', async () => {
    let posts = 0;
    stubApi({
      routes: exportApi([() => jsonResponse(job({ status: 'failed', finished_at: '2026-11-04T10:00:05Z' }))], {
        [`POST ${API}`]: () => {
          posts++;
          return jsonResponse(job(), 202);
        },
      }),
    });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(app.container.querySelector('main [role="alert"]')?.textContent).toContain('konnte nicht erstellt werden');
    await click(button(app.container, 'Erneut anfordern'));
    await flush();
    expect(posts).toBe(1);
    expect(main(app.container).textContent).toContain('Wartet auf einen freien Platz');
  });

  it('says so when a report exists already and when loading fails', async () => {
    const gets = [none, none];
    stubApi({ routes: exportApi(gets, { [`POST ${API}`]: () => jsonResponse({ error: 'exists' }, 409) }) });
    let app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    await click(button(app.container, 'Auskunft anfordern'));
    await flush();
    expect(main(app.container).textContent).toContain('Du hast für diese Person schon eine Auskunft angefordert; sie wird unten angezeigt.');

    app.root.unmount();
    stubApi({ routes: { [`GET ${API}`]: () => jsonResponse({ error: 'internal' }, 500) } });
    app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(app.container.querySelector('main [role="alert"]')?.textContent).toBe('Der Stand der Auskunft ließ sich nicht laden.');
    button(app.container, 'Erneut versuchen');
  });

  it.each([
    ['de', 'Die nächste kannst du ab ', 'Auskunft anfordern'],
    ['en', 'You can request the next one from ', 'Request report'],
  ] as const)('says from when the next report can be requested after 429 (%s)', async (language, text, request) => {
    stubApi({
      routes: exportApi([none], {
        [`POST ${API}`]: () =>
          new Response(JSON.stringify({ error: 'rate_limited' }), {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '3600' },
          }),
      }),
    });
    const app = await renderApp({ path: MY_DATA_PATH, settings: { scheme: 'system', language } });
    await flush();
    const before = Date.now();
    await click(button(app.container, request));
    await flush();
    const error = main(app.container).querySelector('[aria-live="assertive"]')?.textContent ?? '';
    const format = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' });
    // The minute may turn while the test runs.
    const times = [0, 60_000].map((d) => format.format(new Date(before + 3600_000 + d)));
    expect(error).toContain(text);
    expect(times.some((t) => error.includes(t))).toBe(true);
    expect(error).not.toMatch(/dataExport\./);
    app.root.unmount();
  });

  it('names a section of the core that has a problem', async () => {
    stubApi({ routes: exportApi([() => jsonResponse({ ...READY, parts: [{ part: 'core', status: 'error' }] })]) });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    expect(main(app.container).querySelector('ul')?.textContent).toBe('Kern: ein Bereich ließ sich nicht lesen');
  });

  it('is linked from the account menu next to security', async () => {
    stubApi({ routes: exportApi([none]) });
    const app = await renderApp({ path: '/' });
    await flush();
    await click(settingsButton(app.container));
    const links = [...app.container.querySelectorAll('[role="dialog"] a')].map((a) => a.getAttribute('href'));
    expect(links).toContain(MY_DATA_PATH);
    expect(links.indexOf(MY_DATA_PATH)).toBe(links.indexOf('/konto/sicherheit') + 1);
  });

  it.each([
    ['200 null', none],
    ['404 not_found of an older core', oldNone],
  ])('shows the empty state with the request button for %s', async (_, answer) => {
    stubApi({ routes: exportApi([answer]) });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    button(main(app.container), 'Auskunft anfordern');
    expect(main(app.container).querySelector('[role="alert"]')).toBeNull();
    expect(main(app.container).textContent).not.toContain('Auskunft angefordert');
    app.root.unmount();
  });

  it.each([
    ['200 null', none],
    ['404 not_found of an older core', oldNone],
  ])('getExport gives null for %s', async (_, answer) => {
    stubApi({ routes: { [`GET ${API}`]: answer, [`GET ${API}/members/m-1`]: answer } });
    expect(await getExport()).toBeNull();
    expect(await getExport({ member: 'm-1' })).toBeNull();
  });

  it('exportBase gives the paths of the own report, a member and an account', () => {
    expect(exportBase()).toBe(API);
    expect(exportBase({ member: 'm 1' })).toBe(`${API}/members/m%201`);
    expect(exportBase({ account: 'a/1?x' })).toBe(`${API}/accounts/a%2F1%3Fx`);
    expect(downloadUrl({ account: 'a-1' })).toBe(`${API}/accounts/a-1/download`);
  });

  it('names the part of a module about the member apart from the one about the account', async () => {
    const parts = [
      { part: 'core', status: 'ok' },
      { part: 'module', module: 'beitraege', status: 'unreachable' },
      { part: 'module', module: 'beitraege', subject_kind: 'member', status: 'error', error: 'subject_kind' },
    ];
    stubApi({ routes: exportApi([() => jsonResponse({ ...READY, parts })]) });
    const app = await renderApp({ path: MY_DATA_PATH });
    await flush();
    const items = [...main(app.container).querySelectorAll('ul li')].map((li) => li.textContent);
    expect(items).toEqual(['beitraege: nicht erreichbar', 'beitraege (Daten zum Mitglied): Fehler im Modul']);
    expect(parseExport({ ...READY, parts }).parts.map((p) => p.member)).toEqual([false, false, true]);
    app.root.unmount();
  });

  it('reads the API defensively', () => {
    expect(() => parseExport({ status: 'odd' })).toThrow();
    const p = parseExport({ ...READY, parts: [...READY.parts, { part: 'module', module: 'x', status: 'nonsense' }] });
    expect(p.parts).toHaveLength(3);
    expect(p.expiresAt?.toISOString()).toBe('2026-11-05T10:00:05.000Z');
  });

  it('has every text in German and English', async () => {
    for (const language of SOURCE_LANGUAGES) {
      stubApi({ routes: exportApi([() => jsonResponse(READY)]) });
      const app = await renderApp({ path: MY_DATA_PATH, settings: { scheme: 'system', language } });
      await flush();
      expect(main(app.container).textContent).not.toMatch(/dataExport\./);
      app.root.unmount();
    }
  });
});

describe('data access report on the member page', () => {
  const MEMBER = { id: 'm-1', given_name: 'Anna', family_name: 'Imkerin', joined_on: '2020-01-01', left_on: null, status: 'active', created_at: '2020-01-01T00:00:00Z', updated_at: '2020-01-01T00:00:00Z' };
  const MEMBER_API = `${API}/members/m-1`;

  it('shows the section with core.privacy.manage and uses the member API', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.privacy.manage'),
      routes: {
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [`GET ${MEMBER_API}`]: () => jsonResponse(READY),
      },
    });
    const app = await renderApp({ path: '/verwaltung/mitglieder/m-1' });
    await flush();
    await flush();
    const section = app.container.querySelector('[data-export-section]');
    expect(section?.querySelector('h2')?.textContent).toBe('Datenauskunft');
    expect(section?.querySelector('a[download]')?.getAttribute('href')).toBe(`${MEMBER_API}/download`);
    expect(calls(mock)).toContain(`GET ${MEMBER_API}`);
  });

  /** Routes for the confirmation with a passkey; fresh() tells whether it happened. */
  function reauth() {
    let confirmed = false;
    return {
      fresh: () => confirmed,
      routes: {
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          confirmed = true;
          return jsonResponse({});
        },
      },
    };
  }
  const openDialog = () => document.querySelector('dialog[open]') as HTMLDialogElement;

  it('asks for a fresh confirmation before it starts the report', async () => {
    stubWebAuthn();
    const r = reauth();
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.privacy.manage'),
      routes: {
        ...r.routes,
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [`GET ${MEMBER_API}`]: none,
        [`POST ${MEMBER_API}`]: () => (r.fresh() ? jsonResponse(job(), 202) : jsonResponse({ error: 'reauth_required' }, 403)),
      },
    });
    const app = await renderApp({ path: '/verwaltung/mitglieder/m-1' });
    await flush();
    await flush();
    await click(button(app.container.querySelector('[data-export-section]')!, 'Auskunft anfordern'));
    await flush();
    const dialog = openDialog();
    expect(dialog.querySelector('h2')?.textContent).toBe('Bitte bestätigen');
    await click(button(dialog, 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === `POST ${MEMBER_API}`)).toHaveLength(2);
    expect(app.container.querySelector('[data-export-section]')?.textContent).toContain('Wartet auf einen freien Platz');
  });

  it('asks for a fresh confirmation before the download and does nothing when cancelled', async () => {
    stubWebAuthn();
    vi.mocked(goTo).mockClear();
    const r = reauth();
    const mock = stubApi({
      rights: rightsOnly('core.members.read', 'core.privacy.manage'),
      routes: {
        ...r.routes,
        'GET /api/v1/members/m-1': () => jsonResponse(MEMBER),
        [`GET ${MEMBER_API}`]: () => jsonResponse(READY),
        [`GET ${MEMBER_API}/download/check`]: () =>
          r.fresh() ? new Response(null, { status: 204 }) : jsonResponse({ error: 'reauth_required' }, 403),
      },
    });
    const app = await renderApp({ path: '/verwaltung/mitglieder/m-1' });
    await flush();
    await flush();
    const section = app.container.querySelector('[data-export-section]')!;
    const link = section.querySelector('a[download]') as HTMLElement;

    await click(link);
    await flush();
    await click(button(openDialog(), 'Abbrechen'));
    await flush();
    expect(goTo).not.toHaveBeenCalled();
    expect(section.querySelector('[aria-live="assertive"]')?.textContent).toBe('');

    await click(link);
    await flush();
    await click(button(openDialog(), 'Mit Passkey bestätigen'));
    await flush();
    await flush();
    expect(calls(mock).filter((c) => c === `GET ${MEMBER_API}/download/check`)).toHaveLength(3);
    expect(goTo).toHaveBeenCalledWith(`${MEMBER_API}/download`);
  });

  it('has no section without the right', async () => {
    const mock = stubApi({
      rights: rightsOnly('core.members.read'),
      routes: { 'GET /api/v1/members/m-1': () => jsonResponse(MEMBER) },
    });
    const app = await renderApp({ path: '/verwaltung/mitglieder/m-1' });
    await flush();
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBeTruthy();
    expect(app.container.querySelector('[data-export-section]')).toBeNull();
    expect(calls(mock).some((c) => c.includes(API))).toBe(false);
  });
});
