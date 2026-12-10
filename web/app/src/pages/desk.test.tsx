import { describe, expect, it } from 'vitest';
import { HELP_PATH } from '@/lib/help';
import { mergeTiles, parseDesk, safeHref } from '@/lib/desk';
import { deskBody } from '@/test/desk';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';

const DESK = '/api/v1/desk';
const TILES = '/api/v1/desk/tiles';
const TOPBAR = '/api/v1/topbar';

const module = (id: string, de: string) => ({ id, name: { de, en: de }, url: `https://${id}.verein.example/` });

function topbar(modules: unknown[], selfService: unknown[] = []) {
  return { account: { displayName: 'Erika' }, coreUrl: 'https://verein.example', modules, selfService, counters: {} };
}

/** A desk API that keeps the tiles like the core, and a top bar with modules. */
function deskApi({
  desk = {} as Record<string, unknown>,
  modules = [] as unknown[],
  tiles = [] as { id: string; hidden: boolean }[],
  failPut = false,
  selfService = [] as unknown[],
} = {}) {
  const state = { tiles: [...tiles], puts: [] as unknown[] };
  const routes = {
    [`GET ${DESK}`]: () => jsonResponse(deskBody({ ...desk, tiles: state.tiles })),
    [`PUT ${TILES}`]: (init?: RequestInit) => {
      const body = JSON.parse(String(init?.body)) as { tiles: { id: string; hidden: boolean }[] };
      state.puts.push(body);
      if (failPut) return jsonResponse({ error: 'internal' }, 500);
      state.tiles = body.tiles;
      return jsonResponse({ tiles: state.tiles });
    },
    [`GET ${TOPBAR}`]: () => jsonResponse(topbar(modules, selfService)),
  };
  return { state, routes };
}

const section = (container: ParentNode, id: string) => container.querySelector<HTMLElement>(`section[aria-labelledby="desk-${id}-title"]`);

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button, a')].find((e) => e.textContent?.trim() === text || e.getAttribute('aria-label') === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b as HTMLElement;
}

const tileNames = (container: ParentNode) =>
  [...(section(container, 'tiles')?.querySelectorAll('li a span:first-child') ?? [])].map((e) => e.textContent);

const dialog = () => document.querySelector('dialog[open]') as HTMLElement | null;

describe('desk', () => {
  it('asks for the desk in the time zone of the browser', async () => {
    const api = deskApi();
    const fetchMock = stubApi({ routes: api.routes });
    await renderApp();
    await flush();
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    expect(calls(fetchMock)).toContain(`GET ${DESK}?tz=${encodeURIComponent(tz)}`);
    expect(calls(fetchMock)).toContain(`GET ${TOPBAR}`);
  });

  it('shows the sections in order, each with an h2, and the core status last', async () => {
    const api = deskApi({ desk: { active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: [wizard('imkerei', 'Imkerei einrichten', 'https://imkerei.verein.example/start')] } } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    const headings = [...app.container.querySelectorAll('main h2')].map((h) => h.textContent);
    expect(headings).toEqual(['Offene Assistenten', 'Heute', 'Neu', 'Kacheln', 'Zustand des Kerns']);
  });

  it('says "comes soon" without a source and "nothing due" with an empty one', async () => {
    stubApi({ routes: deskApi().routes });
    const app = await renderApp();
    await flush();
    expect(section(app.container, 'today')?.textContent).toContain('Diese Ansicht kommt bald: Termine und Aufgaben erscheinen hier, sobald es sie gibt.');
    expect(section(app.container, 'new')?.textContent).toContain('kommt bald');
    // No open assistant: no section.
    expect(section(app.container, 'wizards')).toBeNull();

    stubApi({ routes: deskApi({ desk: { active: ['today', 'new'] } }).routes });
    const active = await renderApp();
    await flush();
    expect(section(active.container, 'today')?.textContent).toContain('Heute steht nichts an.');
    expect(section(active.container, 'new')?.textContent).toContain('Gerade steht nichts an.');
    expect(active.text()).not.toContain('kommt bald');
  });

  it('shows a calm hint in the section whose source failed', async () => {
    stubApi({ routes: deskApi({ desk: { active: ['today', 'new'], unavailable: ['kalender'], unavailableSections: ['today'] } }).routes });
    const app = await renderApp();
    await flush();
    const hint = 'Ein Teil der Inhalte fehlt gerade.';
    expect(section(app.container, 'today')?.textContent).toContain(hint);
    expect(section(app.container, 'new')?.textContent).not.toContain(hint);
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('lists entries with time, link and text, as text only', async () => {
    const entry = {
      source: 'kalender',
      id: 'probe',
      title: { byLang: { de: '<b>Probe</b>', en: 'Rehearsal' } },
      text: { byLang: { de: 'Im Vereinsheim' } },
      url: 'https://kalender.verein.example/probe',
      at: '2026-10-25T18:00:00Z',
    };
    const evil = { source: 'kalender', id: 'evil', title: { byLang: { de: 'Böse' } }, url: 'javascript:alert(1)' };
    stubApi({ routes: deskApi({ desk: { active: ['today'], sections: { today: [entry, evil], new: [], tiles: [], wizards: [] } } }).routes });
    const app = await renderApp();
    await flush();
    const today = section(app.container, 'today')!;
    const link = today.querySelector('a')!;
    expect(link.textContent).toBe('<b>Probe</b>');
    expect(today.querySelector('b')).toBeNull();
    expect(link.getAttribute('href')).toBe('https://kalender.verein.example/probe');
    expect(today.textContent).toContain('Im Vereinsheim');
    expect(today.querySelector('time')?.getAttribute('dateTime')).toBe('2026-10-25T18:00:00.000Z');
    expect(today.textContent).not.toContain('Böse');
  });

  it('a wizard of a module has only "Continue"', async () => {
    const api = deskApi({ desk: { active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: [wizard('imkerei', 'Imkerei einrichten', 'https://imkerei.verein.example/start')] } } });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector('article[data-source="imkerei"]')!;
    expect(card.querySelector('h3')?.textContent).toBe('Imkerei einrichten');
    expect([...card.querySelectorAll('a, button')].map((b) => b.textContent)).toEqual(['Weiter']);
    expect(card.querySelector('a')?.getAttribute('href')).toBe('https://imkerei.verein.example/start');
    expect(card.textContent).toContain('1 von 3 Schritten erledigt');
  });

  it('a setup wizard of a module (core.modsetup) has "Continue" to the module and no "Not now"', async () => {
    const item = {
      source: 'core.modsetup',
      id: 'beitraege',
      title: { byLang: { de: 'Beiträge einrichten', en: 'Set up Fees' } },
      url: 'https://beitraege.verein.example/einrichten',
      step: { done: 1, total: 3 },
    };
    stubApi({ routes: deskApi({ desk: { active: ['wizards'], sections: { today: [], new: [], tiles: [], wizards: [item] } } }).routes });
    const app = await renderApp();
    await flush();
    const card = app.container.querySelector('article[data-source="core.modsetup"]')!;
    expect(card.querySelector('h3')?.textContent).toBe('Beiträge einrichten');
    expect([...card.querySelectorAll('a, button')].map((b) => b.textContent)).toEqual(['Weiter']);
    expect(card.querySelector('a')?.getAttribute('href')).toBe('https://beitraege.verein.example/einrichten');
    expect(card.textContent).not.toContain('Jetzt nicht');
  });

  it('offers to reload when the desk cannot be loaded', async () => {
    let fail = true;
    const api = deskApi();
    stubApi({ routes: { ...api.routes, [`GET ${DESK}`]: () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse(deskBody())) } });
    const app = await renderApp();
    await flush();
    expect(app.text()).toContain('Der Schreibtisch lässt sich gerade nicht laden.');
    expect(app.text()).toContain('Der Kern läuft');
    fail = false;
    await click(button(app.container, 'Schreibtisch neu laden'));
    await flush();
    expect(section(app.container, 'today')).toBeTruthy();
  });
});

function wizard(source: string, title: string, url: string) {
  return { source, id: 'start', title: { byLang: { de: title } }, url, step: { done: 1, total: 3 } };
}

describe('desk tiles', () => {
  it('without modules shows an empty state with a link to the help', async () => {
    stubApi({ routes: deskApi().routes });
    const app = await renderApp();
    await flush();
    const tiles = section(app.container, 'tiles')!;
    expect(tiles.textContent).toContain('Noch keine Module. Installierte Module erscheinen hier als Kacheln.');
    expect(tiles.querySelector('a')?.getAttribute('href')).toBe(HELP_PATH);
    expect(tiles.textContent).not.toContain('Kacheln anpassen');
  });

  it('says so when the modules cannot be loaded', async () => {
    const api = deskApi();
    stubApi({ routes: { ...api.routes, [`GET ${TOPBAR}`]: () => Promise.reject(new TypeError('offline')) } });
    const app = await renderApp();
    await flush();
    expect(section(app.container, 'tiles')?.textContent).toContain('Die Kacheln lassen sich gerade nicht laden.');
    expect(section(app.container, 'today')).toBeTruthy();
  });

  it('shows the modules in the stored order, without hidden ones, new ones at the end', async () => {
    const api = deskApi({
      modules: [module('brett', 'Brett'), module('imkerei', 'Imkerei'), module('kasse', 'Kasse')],
      tiles: [
        { id: 'kasse', hidden: false },
        { id: 'weg', hidden: false },
        { id: 'brett', hidden: true },
      ],
      desk: {
        active: ['tiles'],
        sections: { today: [], new: [], wizards: [], tiles: [{ source: 'kasse', id: 'kasse', title: { byLang: { de: 'Kasse' } }, url: '/', count: 3 }] },
      },
    });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(tileNames(app.container)).toEqual(['Kasse', 'Imkerei']);
    const kasse = section(app.container, 'tiles')!.querySelector('a')!;
    expect(kasse.getAttribute('href')).toBe('https://kasse.verein.example/');
    expect(kasse.textContent).toContain('3 offen');
  });

  it('hides and moves tiles with buttons, saves, and keeps it after a reload', async () => {
    const api = deskApi({ modules: [module('brett', 'Brett'), module('imkerei', 'Imkerei'), module('kasse', 'Kasse')] });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(tileNames(app.container)).toEqual(['Brett', 'Imkerei', 'Kasse']);

    await click(button(app.container, 'Kacheln anpassen'));
    const d = dialog()!;
    expect(d.querySelector('h2')?.textContent).toBe('Kacheln anpassen');
    // Hide "Brett", move "Kasse" up twice.
    const show = d.querySelector<HTMLInputElement>('input[aria-label="„Brett“ anzeigen"]')!;
    expect(show.getAttribute('role')).toBe('switch');
    await click(show);
    const up = button(d, '„Kasse“ nach oben');
    await click(up);
    expect(document.activeElement).toBe(button(d, '„Kasse“ nach oben'));
    expect(d.textContent).toContain('„Kasse“ steht jetzt an Stelle 2 von 3.');
    await click(button(d, '„Kasse“ nach oben'));
    // At the top "up" does nothing, but keeps the focus.
    await click(button(d, '„Kasse“ nach oben'));
    expect(button(d, '„Kasse“ nach oben').getAttribute('aria-disabled')).toBe('true');
    // Every control is a native button or input, reachable with the keyboard.
    for (const el of d.querySelectorAll('button, input')) expect((el as HTMLElement).tabIndex).toBeGreaterThanOrEqual(0);
    await click(button(d, 'Speichern'));
    await flush();

    expect(api.state.puts).toEqual([
      {
        tiles: [
          { id: 'kasse', hidden: false },
          { id: 'brett', hidden: true },
          { id: 'imkerei', hidden: false },
        ],
      },
    ]);
    expect(dialog()).toBeNull();
    expect(tileNames(app.container)).toEqual(['Kasse', 'Imkerei']);

    const again = await renderApp();
    await flush();
    expect(tileNames(again.container)).toEqual(['Kasse', 'Imkerei']);
  });

  it('"Cancel" discards the changes', async () => {
    const api = deskApi({ modules: [module('brett', 'Brett'), module('imkerei', 'Imkerei')] });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    await click(button(app.container, 'Kacheln anpassen'));
    await click(button(dialog()!, '„Imkerei“ nach oben'));
    await click(dialog()!.querySelector<HTMLInputElement>('input[aria-label="„Brett“ anzeigen"]'));
    await click(button(dialog()!, 'Abbrechen'));
    expect(dialog()).toBeNull();
    expect(api.state.puts).toEqual([]);
    expect(tileNames(app.container)).toEqual(['Brett', 'Imkerei']);
    // Opened again, the dialog starts from the stored state.
    await click(button(app.container, 'Kacheln anpassen'));
    expect([...dialog()!.querySelectorAll('li > span:not([role="tooltip"])')].map((s) => s.textContent)).toEqual(['Brett', 'Imkerei']);
  });

  it('keeps the dialog open with a message when saving fails', async () => {
    const api = deskApi({ modules: [module('brett', 'Brett')], failPut: true });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    await click(button(app.container, 'Kacheln anpassen'));
    await click(button(dialog()!, 'Speichern'));
    await flush();
    expect(dialog()?.textContent).toContain('Die Kacheln ließen sich nicht speichern.');
  });

  it('says how to get tiles back when all are hidden', async () => {
    stubApi({ routes: deskApi({ modules: [module('brett', 'Brett')], tiles: [{ id: 'brett', hidden: true }] }).routes });
    const app = await renderApp({ settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(section(app.container, 'tiles')?.textContent).toContain('All tiles are hidden.');
  });
});

describe('desk tile "For me"', () => {
  const page = (module: string, de: string, en: string, path = '/mine') => ({ module, name: { de, en }, url: `https://${module}.verein.example${path}` });
  const DONATIONS = page('spenden', 'Meine Spenden', 'My donations');
  const FEES = page('beitraege', 'Meine Beiträge', 'My fees', '/');
  const tileIds = (container: ParentNode) => [...(section(container, 'tiles')?.querySelectorAll<HTMLElement>('li[data-tile]') ?? [])].map((li) => li.dataset.tile);
  const own = (container: ParentNode) => section(container, 'tiles')?.querySelector<HTMLElement>('li[data-tile="core.selfservice"]') ?? null;

  it.each([
    ['de', 'Für mich', 'Meine Spenden'],
    ['en', 'For me', 'My donations'],
  ] as const)('shows a row with a link for each page, the name without a link (%s)', async (language, name, first) => {
    stubApi({ routes: deskApi({ modules: [module('imkerei', 'Imkerei')], selfService: [DONATIONS, FEES] }).routes });
    const app = await renderApp({ settings: { scheme: 'system', language } });
    await flush();
    expect(tileIds(app.container)).toEqual(['imkerei', 'core.selfservice']);
    const tile = own(app.container)!;
    expect(tile.textContent).toContain(name);
    const links = [...tile.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([
      [first, DONATIONS.url],
      [language === 'de' ? 'Meine Beiträge' : 'My fees', FEES.url],
    ]);
    expect(tile.querySelector('p')).toBeNull();
  });

  it('shows at most five rows', async () => {
    const many = Array.from({ length: 7 }, (_, i) => page(`m${i}x`, `Seite ${i}`, `Page ${i}`));
    stubApi({ routes: deskApi({ selfService: many }).routes });
    const app = await renderApp();
    await flush();
    expect(own(app.container)!.querySelectorAll('ul li a')).toHaveLength(5);
  });

  it('is left out without pages, and a stored ID is ignored', async () => {
    stubApi({ routes: deskApi({ modules: [module('imkerei', 'Imkerei')], tiles: [{ id: 'core.selfservice', hidden: false }] }).routes });
    const app = await renderApp();
    await flush();
    expect(tileIds(app.container)).toEqual(['imkerei']);
    expect(section(app.container, 'tiles')?.textContent).not.toContain('Für mich');
  });

  it('as the only tile, there is no empty state "no modules"', async () => {
    stubApi({ routes: deskApi({ selfService: [DONATIONS] }).routes });
    const app = await renderApp();
    await flush();
    expect(tileIds(app.container)).toEqual(['core.selfservice']);
    expect(section(app.container, 'tiles')?.textContent).not.toContain('Noch keine Module');
    expect(section(app.container, 'tiles')?.textContent).toContain('Kacheln anpassen');
  });

  it('can be hidden and moved, and PUT stores its ID', async () => {
    const api = deskApi({ modules: [module('imkerei', 'Imkerei'), module('kasse', 'Kasse')], selfService: [DONATIONS] });
    stubApi({ routes: api.routes });
    const app = await renderApp();
    await flush();
    expect(tileIds(app.container)).toEqual(['imkerei', 'kasse', 'core.selfservice']);

    await click(button(app.container, 'Kacheln anpassen'));
    await click(button(dialog()!, '„Für mich“ nach oben'));
    await click(button(dialog()!, '„Für mich“ nach oben'));
    await click(button(dialog()!, 'Speichern'));
    await flush();
    expect(api.state.puts).toEqual([
      {
        tiles: [
          { id: 'core.selfservice', hidden: false },
          { id: 'imkerei', hidden: false },
          { id: 'kasse', hidden: false },
        ],
      },
    ]);
    expect(tileIds(app.container)).toEqual(['core.selfservice', 'imkerei', 'kasse']);

    await click(button(app.container, 'Kacheln anpassen'));
    await click(dialog()!.querySelector<HTMLInputElement>('input[aria-label="„Für mich“ anzeigen"]'));
    await click(button(dialog()!, 'Speichern'));
    await flush();
    expect(api.state.puts[1]).toEqual({
      tiles: [
        { id: 'core.selfservice', hidden: true },
        { id: 'imkerei', hidden: false },
        { id: 'kasse', hidden: false },
      ],
    });
    expect(tileIds(app.container)).toEqual(['imkerei', 'kasse']);
  });
});

describe('desk data', () => {
  it.each([
    ['/verwaltung/verein/einrichten', '/verwaltung/verein/einrichten'],
    ['https://a.example/x', 'https://a.example/x'],
    ['//evil.example', undefined],
    ['/\\evil.example', undefined],
    ['javascript:alert(1)', undefined],
    ['data:text/html,x', undefined],
    ['', undefined],
    [42, undefined],
  ])('safeHref(%j) = %j', (raw, want) => {
    expect(safeHref(raw)).toBe(want);
  });

  it('parses only what fits', () => {
    const d = parseDesk({
      sections: {
        today: [{ source: 's', id: 'a', title: { key: 'k' }, url: '/x', count: -1, step: { done: 5, total: 4 } }, { id: 'no-source' }],
        bogus: [{}],
      },
      active: ['today', 'bogus'],
      tiles: [{ id: 'ok', hidden: true }, { id: 'Not OK' }, 'x'],
    });
    expect(d.sections.today).toEqual([{ source: 's', id: 'a', title: { key: 'k' }, url: '/x' }]);
    expect(d.active).toEqual(['today']);
    expect(d.tiles).toEqual([{ id: 'ok', hidden: true }]);
    expect(() => parseDesk(null)).toThrow();
  });

  it('merges modules and stored tiles', () => {
    const tiles = mergeTiles(
      [module('a', 'A'), module('b', 'B')],
      [
        { id: 'b', hidden: true },
        { id: 'b', hidden: false },
        { id: 'gone', hidden: false },
      ],
      [],
      'de',
    );
    expect(tiles.map((t) => [t.id, t.hidden])).toEqual([
      ['b', true],
      ['a', false],
    ]);
  });
});
