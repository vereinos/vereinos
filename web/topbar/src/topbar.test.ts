import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import './index';
import { MESSAGES } from './i18n';
import { BAR_HEIGHT, STYLES, TARGET_SIZE } from './styles';
import { printHostRules } from './test-print';
import { GROUPS_EVENT, LANGUAGE_EVENT, PROFILE_EVENT, REFRESH_MS, type VosTopbar } from './topbar';

const CORE = 'https://verein.example';

const DATA = {
  account: { displayName: 'Erika Mustermann' },
  coreUrl: CORE,
  modules: [
    { id: 'kasse', name: { de: 'Kasse', en: 'Cash desk' }, url: 'https://kasse-abcdefgh.verein.example/' },
    { id: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' }, url: 'https://imkerei-k7m2qx9a.verein.example/' },
  ],
  counters: {},
};

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

function stubFetch(answer: () => Response | Promise<Response>) {
  const mock = vi.fn(async (_input: RequestInfo | URL, _init?: RequestInit) => answer());
  vi.stubGlobal('fetch', mock);
  return mock;
}

/** Window width for matchMedia('(min-width: …px)'). */
function setWidth(width: number) {
  vi.stubGlobal('matchMedia', (query: string) => {
    const m = /min-width:\s*(\d+)px/.exec(query);
    return { matches: m ? width >= Number(m[1]) : false, media: query, addEventListener() {}, removeEventListener() {} };
  });
}

async function settle() {
  for (let i = 0; i < 5; i++) await new Promise((r) => setTimeout(r, 0));
}

async function mount(attrs: Record<string, string> = { core: CORE, current: 'imkerei' }): Promise<VosTopbar> {
  const bar = document.createElement('vos-topbar') as VosTopbar;
  for (const [k, v] of Object.entries(attrs)) bar.setAttribute(k, v);
  document.body.append(bar);
  await settle();
  return bar;
}

const $ = <T extends Element = HTMLElement>(bar: VosTopbar, sel: string) => bar.shadowRoot!.querySelector<T & HTMLElement>(sel);
const $$ = (bar: VosTopbar, sel: string) => [...bar.shadowRoot!.querySelectorAll<HTMLElement>(sel)];
const active = (bar: VosTopbar) => bar.shadowRoot!.activeElement;

function key(target: EventTarget, k: string, type: 'keydown' | 'keyup' = 'keydown') {
  const e = new KeyboardEvent(type, { key: k, bubbles: true, composed: true, cancelable: true });
  target.dispatchEvent(e);
  return e;
}

/** Text of the bar people see or hear: outside hidden elements, styles and aria-hidden parts. */
/** The accessible name of a control: aria-label, else its hidden text (.vh). */
function nameOf(n: Element): string | null {
  return n.getAttribute('aria-label') ?? n.querySelector('.vh')?.textContent ?? null;
}

function visibleTexts(bar: VosTopbar): string[] {
  const out: string[] = [];
  const walk = (n: Node) => {
    if (n instanceof Element && ((n as HTMLElement).hidden || n.tagName === 'STYLE' || n.classList.contains('vh') || n.getAttribute('aria-hidden') === 'true')) return;
    if (n.nodeType === Node.TEXT_NODE && n.textContent?.trim()) out.push(n.textContent.trim());
    n.childNodes.forEach(walk);
  };
  walk(bar.shadowRoot!);
  return out;
}

beforeEach(() => {
  document.documentElement.lang = 'de';
  setWidth(1024);
});

afterEach(() => {
  document.body.innerHTML = '';
  document.documentElement.removeAttribute('lang');
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe('data', () => {
  it('fetches the core API with the cookie of the core, without a token', async () => {
    const mock = stubFetch(() => json(DATA));
    await mount();
    expect(mock).toHaveBeenCalledTimes(1);
    const [url, init] = mock.mock.calls[0]!;
    expect(url).toBe(`${CORE}/api/v1/topbar`);
    expect(init).toMatchObject({ credentials: 'include' });
    expect(new Headers(init?.headers).has('Authorization')).toBe(false);
  });

  it('uses its own origin without a core attribute', async () => {
    const mock = stubFetch(() => json(DATA));
    await mount({});
    expect(mock.mock.calls[0]![0]).toBe('/api/v1/topbar');
  });

  it('shows the app name of the current module and the initials', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    expect($(bar, '.app-name')?.textContent).toBe('Imkerei');
    expect(nameOf($(bar, '.profile-btn')!)).toBe('EM – Profil von Erika Mustermann');
    expect($(bar, '.avatar')?.textContent).toBe('EM');
  });

  it.each([
    ['de', 'Profil von Erika Mustermann'],
    ['en', 'Profile of Erika Mustermann'],
  ] as const)('starts the name of the profile button with its initials (%s, WCAG 2.5.3)', async (lang, rest) => {
    stubFetch(() => json(DATA));
    const bar = await mount({ core: CORE, current: 'imkerei', lang });
    const button = $(bar, '.profile-btn')!;
    // No aria-label beside one visible letter, so axe can decide (label-content-name-mismatch).
    expect(button.hasAttribute('aria-label')).toBe(false);
    const label = nameOf(button)!;
    const shown = $(bar, '.avatar')!.textContent!;
    expect(shown).toBe('EM');
    expect(label.startsWith(shown)).toBe(true);
    expect(label).toContain(rest);
    expect(button.getAttribute('title')).toBe(label);
    // The initials stay visible but out of the accessibility tree.
    expect($(bar, '.avatar')!.getAttribute('aria-hidden')).toBe('true');
  });
});

describe('counters', () => {
  it('hides bell, chat and inbox without a counter', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    expect($$(bar, '.counter')).toHaveLength(0);
    expect(bar.shadowRoot!.innerHTML).not.toMatch(/Benachrichtigungen|Postfach|Chat/);
  });

  it('shows a counter with badge and an accessible name', async () => {
    stubFetch(() =>
      json({
        ...DATA,
        counters: {
          notifications: { unread: 3, url: `${CORE}/benachrichtigungen` },
          inbox: { unread: 120, url: `${CORE}/postfach` },
          chat: { unread: 0, url: `${CORE}/chat` },
          desk: { unread: 5, url: `${CORE}/schreibtisch` },
        },
      }),
    );
    const bar = await mount();
    const bell = $(bar, '[data-counter="notifications"]')!;
    expect(bell.getAttribute('aria-label')).toBe('3 ungelesene Benachrichtigungen');
    expect(bell.getAttribute('href')).toBe(`${CORE}/benachrichtigungen`);
    expect(bell.querySelector('.badge')?.textContent).toBe('3');
    const inbox = $(bar, '[data-counter="inbox"]')!;
    expect(inbox.querySelector('.badge')?.textContent).toBe('99+');
    expect(inbox.getAttribute('aria-label')).toBe('120 ungelesene Nachrichten im Postfach');
    const chat = $(bar, '[data-counter="chat"]')!;
    expect(chat.querySelector('.badge')).toBeNull();
    expect(chat.getAttribute('aria-label')).toBe('Chat');
    // Unknown keys are ignored.
    expect($$(bar, '.counter')).toHaveLength(3);
  });

  it('uses the singular for one item and English with lang="en"', async () => {
    stubFetch(() => json({ ...DATA, counters: { notifications: { unread: 1, url: `${CORE}/n` } } }));
    const de = await mount();
    expect($(de, '.counter')?.getAttribute('aria-label')).toBe('1 ungelesene Benachrichtigung');
    const en = await mount({ core: CORE, lang: 'en' });
    expect($(en, '.counter')?.getAttribute('aria-label')).toBe('1 unread notification');
  });

  it('drops counters with an unsafe URL', async () => {
    stubFetch(() => json({ ...DATA, counters: { notifications: { unread: 2, url: 'javascript:alert(1)' } } }));
    const bar = await mount();
    expect($$(bar, '.counter')).toHaveLength(0);
  });
});

describe('app grid', () => {
  it('has a labelled button and a dialog with a title', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    const button = $(bar, '.grid-btn')!;
    const panel = $(bar, '[role="dialog"].apps')!;
    expect(button.getAttribute('aria-label')).toBe('Apps');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    // aria-haspopup alone: axe cannot check aria-controls beside it.
    expect(button.hasAttribute('aria-controls')).toBe(false);
    expect(panel.hidden).toBe(true);
    const title = bar.shadowRoot!.getElementById(panel.getAttribute('aria-labelledby')!);
    expect(title?.textContent).toBe('Apps');
  });

  it.each(['Enter', ' '])('opens with %j, focuses the first tile, moves with arrows, closes with Escape', async (k) => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    $(bar, '.grid-btn')!.focus();
    const e = key($(bar, '.grid-btn')!, k);
    expect(e.defaultPrevented).toBe(true);
    if (k === ' ') expect(key($(bar, '.grid-btn')!, k, 'keyup').defaultPrevented).toBe(true);

    expect($(bar, '.grid-btn')!.getAttribute('aria-expanded')).toBe('true');
    expect($(bar, '.apps')!.hidden).toBe(false);
    expect($(bar, '.grid-btn')!.hasAttribute('aria-controls')).toBe(false);
    const tiles = $$(bar, '.tile');
    expect(tiles.map((t) => t.textContent)).toEqual(['VVerein', 'IImkerei', 'KKasse']);
    expect(active(bar)).toBe(tiles[0]);

    key(tiles[0]!, 'ArrowRight');
    expect(active(bar)).toBe(tiles[1]);
    key(tiles[1]!, 'ArrowRight');
    key(tiles[2]!, 'ArrowRight');
    expect(active(bar)).toBe(tiles[2]);
    key(tiles[2]!, 'ArrowLeft');
    expect(active(bar)).toBe(tiles[1]);
    key(tiles[1]!, 'Home');
    expect(active(bar)).toBe(tiles[0]);
    key(tiles[0]!, 'End');
    expect(active(bar)).toBe(tiles[2]);

    key(document, 'Escape');
    expect($(bar, '.apps')!.hidden).toBe(true);
    expect($(bar, '.grid-btn')!.getAttribute('aria-expanded')).toBe('false');
    expect(active(bar)).toBe($(bar, '.grid-btn'));
  });

  it('moves by a row with up and down', async () => {
    const modules = ['a', 'b', 'c', 'd'].map((id) => ({ id, name: { de: id.toUpperCase() }, url: `https://${id}-abcdefgh.verein.example/` }));
    stubFetch(() => json({ ...DATA, modules }));
    const bar = await mount();
    key($(bar, '.grid-btn')!, 'Enter');
    const tiles = $$(bar, '.tile');
    key(tiles[0]!, 'ArrowDown');
    expect(active(bar)).toBe(tiles[3]);
    key(tiles[3]!, 'ArrowUp');
    expect(active(bar)).toBe(tiles[0]);
  });

  it('marks the current module, links the core and sorts by name in the language', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount({ core: `${CORE}/`, current: 'imkerei', lang: 'en' });
    $(bar, '.grid-btn')!.click();
    const tiles = $$(bar, '.tile');
    expect(tiles.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Club', 'Beekeeping', 'Cash desk']);
    expect(tiles[0]!.getAttribute('href')).toBe(`${CORE}/`);
    expect(tiles[1]!.getAttribute('aria-current')).toBe('page');
    expect(tiles.filter((t) => t.hasAttribute('aria-current'))).toHaveLength(1);
    expect(tiles[2]!.getAttribute('href')).toBe('https://kasse-abcdefgh.verein.example/');
  });

  it('marks the club tile in the core and says when there are no other apps', async () => {
    stubFetch(() => json({ ...DATA, modules: [] }));
    const bar = await mount({});
    $(bar, '.grid-btn')!.click();
    expect($(bar, '.tile')?.getAttribute('aria-current')).toBe('page');
    expect($(bar, '.app-name')?.textContent).toBe('Verein');
    expect($(bar, '.empty')?.textContent).toBe('Noch keine weiteren Apps');
  });

  it('closes on a pointer outside', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, composed: true }));
    expect($(bar, '.apps')!.hidden).toBe(true);
  });

  it('opens as a bottom sheet below 600px and as a panel from 600px', async () => {
    stubFetch(() => json(DATA));
    setWidth(599);
    const narrow = await mount();
    $(narrow, '.grid-btn')!.click();
    expect($(narrow, '.apps')!.dataset.layout).toBe('sheet');
    expect($(narrow, '.scrim')!.hidden).toBe(false);

    setWidth(600);
    const wide = await mount();
    $(wide, '.grid-btn')!.click();
    expect($(wide, '.apps')!.dataset.layout).toBe('panel');
    expect($(wide, '.scrim')!.hidden).toBe(true);
  });

  it('gives every target at least 48px', () => {
    expect(TARGET_SIZE).toBeGreaterThanOrEqual(48);
    const rule = /\.icon-btn, \.profile-btn, \.tile, \.menu-link, \.sign-in, \.reload \{([^}]*)\}/.exec(STYLES)?.[1] ?? '';
    expect(rule).toContain(`min-width: ${TARGET_SIZE}px`);
    expect(rule).toContain(`min-height: ${TARGET_SIZE}px`);
    expect(STYLES).toMatch(/\.apps\[data-layout='sheet'\] \{[^}]*bottom: 0/);
    // Full width above the rail of <vos-nav>, despite the body padding and page resets.
    expect(STYLES).toMatch(/:host \{[^}]*margin-left: calc\(-1 \* var\(--vos-nav-inset-left, 0px\)\) !important;/);
  });

  it('keeps its place against page resets and still hides with hidden', () => {
    const host = /:host \{([^}]*)\}/.exec(STYLES)?.[1] ?? '';
    for (const decl of ['display: block', 'position: sticky', 'top: 0', 'z-index: 40', `height: ${BAR_HEIGHT}px`]) {
      expect(host).toContain(`${decl} !important;`);
    }
    // More specific than :host, so it wins although both are !important.
    expect(STYLES).toContain(':host([hidden]) { display: none !important; }');
  });

  it('hides itself on paper', async () => {
    const bar = await mount();
    expect(printHostRules(bar.shadowRoot!)).toEqual(['display: none !important;']);
  });
});

describe('menu groups', () => {
  const FINANZEN = 'https://finanzen-abcdefgh.verein.example/';
  const BEITRAEGE = 'https://beitraege-abcdefgh.verein.example/';
  const GROUPED = {
    ...DATA,
    modules: [
      ...DATA.modules,
      { id: 'finanzen', name: { de: 'Finanzen', en: 'Finances' }, url: FINANZEN },
      { id: 'beitraege', name: { de: 'Beiträge', en: 'Fees' }, url: BEITRAEGE },
    ],
    groups: [
      {
        id: 'finanzen',
        name: { de: 'Finanzen', en: 'Finances' },
        url: FINANZEN,
        pages: [
          { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: FINANZEN },
          { module: 'beitraege', label: { de: 'Beiträge', en: 'Fees' }, url: BEITRAEGE },
        ],
      },
    ],
  };
  const names = (bar: VosTopbar) => $$(bar, '.tile').map((t) => t.querySelector('.tile-name')?.textContent);

  function collect(): CustomEvent[] {
    const seen: CustomEvent[] = [];
    const listener = (e: Event) => seen.push(e as CustomEvent);
    document.addEventListener(GROUPS_EVENT, listener);
    onTestFinished(() => document.removeEventListener(GROUPS_EVENT, listener));
    return seen;
  }

  it('shows the group as one tile in place of its modules, sorted by its name', async () => {
    stubFetch(() => json(GROUPED));
    const bar = await mount({ core: CORE, current: 'imkerei' });
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Verein', 'Finanzen', 'Imkerei', 'Kasse']);
    const tile = $$(bar, '.tile')[1]!;
    expect(tile.getAttribute('href')).toBe(FINANZEN);
    expect(tile.querySelector('.tile-icon')?.textContent).toBe('F');
    expect(tile.hasAttribute('aria-current')).toBe(false);
    expect(bar.shadowRoot!.querySelector(`a[href="${BEITRAEGE}"]`)).toBeNull();
  });

  it('names the group in the language of the bar', async () => {
    stubFetch(() => json(GROUPED));
    const bar = await mount({ core: CORE, current: 'imkerei', lang: 'en' });
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Club', 'Beekeeping', 'Cash desk', 'Finances']);
  });

  it('marks the group tile when the current module belongs to it', async () => {
    stubFetch(() => json(GROUPED));
    const bar = await mount({ core: CORE, current: 'beitraege' });
    $(bar, '.grid-btn')!.click();
    const marked = $$(bar, '.tile').filter((t) => t.hasAttribute('aria-current'));
    expect(marked.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Finanzen']);
    expect(marked[0]!.getAttribute('aria-current')).toBe('page');
    // The app name stays that of the module.
    expect($(bar, '.app-name')?.textContent).toBe('Beiträge');
  });

  it('fires vos-topbar-groups once per load and keeps the groups in a property', async () => {
    stubFetch(() => json(GROUPED));
    const seen = collect();
    const bar = await mount();
    expect(seen).toHaveLength(1);
    const e = seen[0]!;
    expect(e.bubbles && e.composed).toBe(true);
    expect(e.cancelable).toBe(false);
    expect(e.detail.groups).toEqual(GROUPED.groups);
    expect(bar.groups).toEqual(GROUPED.groups);
    await bar.load();
    expect(seen).toHaveLength(2);
  });

  it('keeps the own tile of a module that is the only one of its group the account sees', async () => {
    const group = GROUPED.groups[0]!;
    const alone = { ...GROUPED, groups: [{ ...group, url: BEITRAEGE, pages: group.pages.filter((p) => p.module === 'beitraege') }] };
    stubFetch(() => json(alone));
    const bar = await mount({ core: CORE, current: 'beitraege' });
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Verein', 'Beiträge', 'Finanzen', 'Imkerei', 'Kasse']);
    const marked = $$(bar, '.tile').filter((t) => t.hasAttribute('aria-current'));
    expect(marked.map((t) => t.getAttribute('href'))).toEqual([BEITRAEGE]);
    // The menu of the module still gets the group.
    expect(bar.groups).toEqual(alone.groups);
  });

  it('warns developers once when a module of a group has no <vos-nav group>', async () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    stubFetch(() => json(GROUPED));
    const bar = await mount({ core: CORE, current: 'beitraege' });
    await bar.load();
    expect(warn).toHaveBeenCalledTimes(1);
    const text = String(warn.mock.calls[0]![0]);
    expect(text).toContain('<vos-nav group="finanzen">');
    expect(text).not.toContain(DATA.account.displayName);
    warn.mockClear();
    const nav = document.createElement('vos-nav');
    nav.setAttribute('group', 'finanzen');
    document.body.append(nav);
    await mount({ core: CORE, current: 'beitraege' });
    await mount({ core: CORE, current: 'imkerei' });
    expect(warn).not.toHaveBeenCalled();
  });

  it('fires the event with no groups too, but not without a session', async () => {
    const seen = collect();
    let answer = () => json(DATA);
    stubFetch(() => answer());
    const bar = await mount();
    expect(seen.map((e) => e.detail.groups)).toEqual([[]]);
    expect(bar.groups).toEqual([]);
    answer = () => json({ error: 'unauthenticated' }, 401);
    await bar.load();
    expect(seen).toHaveLength(1);
    expect(bar.groups).toEqual([]);
  });
});

describe('for me', () => {
  const SPENDEN = 'https://spenden-abcdefgh.verein.example/mine';
  const OWN = {
    ...DATA,
    account: { displayName: 'Ida Apfel' },
    modules: [],
    selfService: [
      { module: 'spenden', name: { de: 'Meine Spenden', en: 'My donations' }, url: SPENDEN },
      { module: 'beitraege', name: { de: 'Meine Beiträge', en: 'My fees' }, url: 'https://beitraege-abcdefgh.verein.example/' },
    ],
  };
  const section = (bar: VosTopbar) => {
    const list = bar.shadowRoot!.querySelector<HTMLElement>('ul[aria-labelledby]');
    const title = list ? bar.shadowRoot!.getElementById(list.getAttribute('aria-labelledby')!) : null;
    return { list, title };
  };

  it.each([
    ['de', 'Für mich', ['Meine Spenden', 'Meine Beiträge']],
    ['en', 'For me', ['My donations', 'My fees']],
  ] as const)('shows the pages for members below the apps (%s)', async (lang, heading, names) => {
    stubFetch(() => json(OWN));
    const bar = await mount({ core: CORE, current: 'imkerei', lang });
    $(bar, '.grid-btn')!.click();
    const { list, title } = section(bar);
    expect(title?.tagName).toBe('H3');
    expect(title?.textContent).toBe(heading);
    const tiles = [...list!.querySelectorAll<HTMLAnchorElement>('a.tile')];
    expect(tiles.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(names);
    expect(tiles.map((t) => t.querySelector('.tile-icon')?.textContent)).toEqual(names.map((n) => n[0]));
    expect(tiles[0]!.getAttribute('href')).toBe(SPENDEN);
    // Below the apps: after the tile of the club, in the order of the core.
    const all = $$(bar, '.tile');
    expect(all[0]!.querySelector('.tile-name')?.textContent).toBe(lang === 'de' ? 'Verein' : 'Club');
    expect(all.slice(1)).toEqual(tiles);
    // With pages for members the grid is not empty.
    expect($(bar, '.empty')).toBeNull();
  });

  it('has no heading without pages', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(section(bar).list).toBeNull();
    expect(bar.shadowRoot!.innerHTML).not.toContain('Für mich');
  });

  it('marks the page of the current module only while the module has no tile', async () => {
    stubFetch(() => json(OWN));
    const bar = await mount({ core: CORE, current: 'spenden' });
    $(bar, '.grid-btn')!.click();
    expect($$(bar, '.tile[aria-current]').map((t) => t.getAttribute('href'))).toEqual([SPENDEN]);
    bar.remove();
    stubFetch(() => json({ ...OWN, modules: [{ id: 'spenden', name: { de: 'Spenden' }, url: 'https://spenden-abcdefgh.verein.example/' }] }));
    const other = await mount({ core: CORE, current: 'spenden' });
    $(other, '.grid-btn')!.click();
    expect($$(other, '.tile[aria-current]').map((t) => t.getAttribute('href'))).toEqual(['https://spenden-abcdefgh.verein.example/']);
  });

  it('sets names as text, never as HTML', async () => {
    stubFetch(() => json({ ...OWN, selfService: [{ module: 'spenden', name: { de: '<img src=x onerror=alert(1)>' }, url: SPENDEN }] }));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(bar.shadowRoot!.querySelector('img')).toBeNull();
    expect(section(bar).list?.textContent).toContain('<img src=x onerror=alert(1)>');
  });

  it('shows nothing to a guest, even if sent', async () => {
    stubFetch(() => json({ ...OWN, account: { displayName: 'Tom', guest: true } }));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(section(bar).list).toBeNull();
  });

  it('has the texts in German and English', () => {
    expect(MESSAGES.de.forMe).toBe('Für mich');
    expect(MESSAGES.en.forMe).toBe('For me');
  });
});

describe('administration', () => {
  const ADMIN = { ...DATA, admin: { url: `${CORE}/verwaltung` } };
  const names = (bar: VosTopbar) => $$(bar, '.tile').map((t) => t.querySelector('.tile-name')?.textContent);

  it('has no tile without admin in the data', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Verein', 'Imkerei', 'Kasse']);
    expect(bar.shadowRoot!.innerHTML).not.toContain('Verwaltung');
  });

  it('shows the tile second, right after the club', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Verein', 'Verwaltung', 'Imkerei', 'Kasse']);
    expect($$(bar, '.tile')[1]!.getAttribute('href')).toBe(`${CORE}/verwaltung`);
    // In a module the module stays marked.
    expect($$(bar, '.tile').filter((t) => t.hasAttribute('aria-current')).map((t) => t.textContent)).toEqual(['IImkerei']);
  });

  it('marks the tile and names the app with area="verwaltung"', async () => {
    stubFetch(() => json({ ...ADMIN, modules: [] }));
    const bar = await mount({ area: 'verwaltung' });
    expect($(bar, '.app-name')?.textContent).toBe('Verwaltung');
    $(bar, '.grid-btn')!.click();
    const tiles = $$(bar, '.tile');
    expect(tiles[0]!.hasAttribute('aria-current')).toBe(false);
    expect(tiles[1]!.getAttribute('aria-current')).toBe('page');
    // The tile counts as an app: no "no other apps yet".
    expect($(bar, '.empty')).toBeNull();
  });

  it('marks the tile "Verwaltung" by more than colour, and only it', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount({ area: 'verwaltung' });
    $(bar, '.grid-btn')!.click();
    const marked = $$(bar, '.tile').filter((t) => t.getAttribute('aria-current') === 'page');
    expect(marked.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Verwaltung']);
    expect(marked[0]!.getAttribute('href')).toBe(`${CORE}/verwaltung`);
    // Bold name and filled symbol besides the colours, so it shows without colour too.
    expect(STYLES).toMatch(/\.tile\[aria-current='page'\] \{[^}]*font-weight: 700/);
    expect(STYLES).toMatch(/\.tile\[aria-current='page'\] \.tile-icon \{[^}]*background:/);
  });

  it('ignores area in a module: the module stays marked', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount({ core: CORE, current: 'imkerei', area: 'verwaltung' });
    expect($(bar, '.app-name')?.textContent).toBe('Imkerei');
    $(bar, '.grid-btn')!.click();
    const marked = $$(bar, '.tile').filter((t) => t.hasAttribute('aria-current'));
    expect(marked.map((t) => t.querySelector('.tile-name')?.textContent)).toEqual(['Imkerei']);
  });

  it('says it in English', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount({ area: 'verwaltung', lang: 'en' });
    expect($(bar, '.app-name')?.textContent).toBe('Administration');
  });

  it('keeps the club marked without area', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount({});
    expect($(bar, '.app-name')?.textContent).toBe('Verein');
    $(bar, '.grid-btn')!.click();
    expect($$(bar, '.tile')[0]!.getAttribute('aria-current')).toBe('page');
    expect($$(bar, '.tile')[1]!.hasAttribute('aria-current')).toBe(false);
  });

  it('drops an unsafe admin URL, as for modules', async () => {
    stubFetch(() => json({ ...DATA, admin: { url: 'javascript:alert(1)' } }));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).not.toContain('Verwaltung');
    expect(bar.shadowRoot!.innerHTML).not.toContain('javascript:');
  });

  it('follows a change of the area attribute', async () => {
    stubFetch(() => json(ADMIN));
    const bar = await mount({});
    bar.setAttribute('area', 'verwaltung');
    expect($(bar, '.app-name')?.textContent).toBe('Verwaltung');
    bar.removeAttribute('area');
    expect($(bar, '.app-name')?.textContent).toBe('Verein');
  });
});

describe('profile', () => {
  it('fires a cancelable event; the core cancels it and nothing opens', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount({});
    const seen: Event[] = [];
    const cancel = (e: Event) => {
      seen.push(e);
      e.preventDefault();
    };
    document.addEventListener(PROFILE_EVENT, cancel);
    $(bar, '.profile-btn')!.click();
    document.removeEventListener(PROFILE_EVENT, cancel);
    expect(seen).toHaveLength(1);
    expect(seen[0]!.cancelable).toBe(true);
    expect($(bar, '.profile')!.hidden).toBe(true);
    expect($(bar, '.profile-btn')!.hasAttribute('aria-controls')).toBe(false);

    bar.setAttribute('profile-expanded', 'true');
    expect($(bar, '.profile-btn')!.getAttribute('aria-expanded')).toBe('true');
    expect($(bar, '.profile-btn')!.hasAttribute('aria-controls')).toBe(false);
    bar.setAttribute('profile-expanded', 'false');
    expect($(bar, '.profile-btn')!.hasAttribute('aria-controls')).toBe(false);
    bar.focusProfile();
    expect(active(bar)).toBe($(bar, '.profile-btn'));
  });

  it('shows its own menu in modules', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    expect($(bar, '.profile-btn')!.hasAttribute('aria-controls')).toBe(false);
    $(bar, '.profile-btn')!.click();
    const button = $(bar, '.profile-btn')!;
    const menu = $(bar, '.profile')!;
    expect(menu.hidden).toBe(false);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(button.hasAttribute('aria-controls')).toBe(false);
    expect(menu.getAttribute('role')).toBe('dialog');
    expect(menu.textContent).toContain('Erika Mustermann');
    const links = [...menu.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([
      ['Zugang und Sicherheit', `${CORE}/konto/sicherheit`],
      ['Zum Schreibtisch', `${CORE}/`],
    ]);
    expect(active(bar)).toBe(menu.querySelector('a'));
    expect(MESSAGES.en.toCore).toBe('Go to the desk');
    key(document, 'Escape');
    expect($(bar, '.profile')!.hidden).toBe(true);
    expect(active(bar)).toBe($(bar, '.profile-btn'));
  });
});

describe('guest', () => {
  const GUEST = {
    ...DATA,
    account: { displayName: 'Tom', guest: true },
    // What the core never sends a guest, the bar does not show either.
    admin: { url: `${CORE}/verwaltung` },
    counters: { notifications: { unread: 3, url: `${CORE}/benachrichtigungen` } },
  };
  const names = (bar: VosTopbar) => $$(bar, '.tile').map((t) => t.querySelector('.tile-name')?.textContent);

  it('shows only the modules: no club, no administration, no counters', async () => {
    stubFetch(() => json(GUEST));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Imkerei', 'Kasse']);
    expect(bar.shadowRoot!.innerHTML).not.toContain('Verwaltung');
    expect(bar.shadowRoot!.innerHTML).not.toContain(`href="${CORE}/"`);
    expect($$(bar, '.counter')).toEqual([]);
  });

  it.each([
    ['de', ['Mein Gastzugang', 'Abmelden']],
    ['en', ['My guest access', 'Sign out']],
  ] as const)('has the menu "My guest access" and "Sign out" with links into the core (%s)', async (lang, texts) => {
    stubFetch(() => json(GUEST));
    const bar = await mount({ core: CORE, current: 'imkerei', lang });
    $(bar, '.profile-btn')!.click();
    const menu = $(bar, '.profile')!;
    expect(menu.hidden).toBe(false);
    const links = [...menu.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')]);
    expect(links).toEqual([
      [texts[0], `${CORE}/gast/zugang`],
      [texts[1], `${CORE}/gast/abmelden`],
    ]);
    expect(menu.querySelectorAll('button')).toHaveLength(0);
    expect(active(bar)).toBe(menu.querySelector('a'));
  });

  it('says when there is no app', async () => {
    stubFetch(() => json({ ...GUEST, modules: [] }));
    const bar = await mount({ core: CORE });
    $(bar, '.grid-btn')!.click();
    expect($$(bar, '.tile')).toEqual([]);
    expect($(bar, '.empty')?.textContent).toBe('Noch keine weiteren Apps');
  });

  it('keeps the bar of a member as it was without guest', async () => {
    stubFetch(() => json({ ...GUEST, account: { displayName: 'Erika', guest: false } }));
    const bar = await mount();
    $(bar, '.grid-btn')!.click();
    expect(names(bar)).toEqual(['Verein', 'Verwaltung', 'Imkerei', 'Kasse']);
    expect($$(bar, '.counter')).toHaveLength(1);
    $(bar, '.profile-btn')!.click();
    expect([...$(bar, '.profile')!.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual([`${CORE}/konto/sicherheit`, `${CORE}/`]);
  });

  it('has the texts in German and English', () => {
    for (const k of ['guestAccess', 'signOut'] as const) {
      expect(MESSAGES.de[k]?.trim(), `de ${k}`).toBeTruthy();
      expect(MESSAGES.en[k]?.trim(), `en ${k}`).toBeTruthy();
    }
    expect(MESSAGES.de.guestAccess).toBe('Mein Gastzugang');
    expect(MESSAGES.en.signOut).toBe('Sign out');
  });
});

describe('without session or on errors', () => {
  it('shows only the app name and "Anmelden" on 401', async () => {
    stubFetch(() => json({ error: 'unauthenticated' }, 401));
    const bar = await mount({ core: CORE, current: 'imkerei', 'app-name': 'Imkerei' });
    expect(visibleTexts(bar)).toEqual(['Imkerei', 'Anmelden']);
    expect($(bar, '.sign-in')?.getAttribute('href')).toBe(`${CORE}/anmelden`);
    expect($(bar, '.grid-btn')).toBeNull();
    expect($(bar, '.profile-btn')).toBeNull();
  });

  it('survives network errors, bad JSON and a missing fetch without unhandled rejections', async () => {
    const unhandled = vi.fn();
    window.addEventListener('unhandledrejection', unhandled);
    for (const answer of [
      () => Promise.reject(new TypeError('Failed to fetch')),
      () => new Response('kaputt', { status: 200 }),
      () => json({ unexpected: true }),
      () => json({ error: 'x' }, 500),
    ]) {
      stubFetch(answer);
      const bar = await mount({ core: CORE, current: 'imkerei', 'app-name': 'Imkerei' });
      // No "Anmelden": only a 401 means signed out.
      expect(visibleTexts(bar)).toEqual(['Imkerei', 'Verbindung gestört', 'Neu laden']);
      expect($(bar, '.sign-in')).toBeNull();
      expect($(bar, '[role="status"]')?.textContent).toBe('Verbindung gestörtNeu laden');
    }
    vi.stubGlobal('fetch', undefined);
    const bar = await mount();
    expect($(bar, '.sign-in')).toBeNull();
    expect($(bar, '.reload')).not.toBeNull();
    window.removeEventListener('unhandledrejection', unhandled);
    expect(unhandled).not.toHaveBeenCalled();
  });

  it('loads again with "Neu laden" and then shows the bar', async () => {
    let fail = true;
    const mock = stubFetch(() => (fail ? json({ error: 'internal' }, 500) : json(DATA)));
    const bar = await mount();
    expect($(bar, '.grid-btn')).toBeNull();
    fail = false;
    $(bar, '.reload')!.click();
    await settle();
    expect(mock).toHaveBeenCalledTimes(2);
    expect($(bar, '.reload')).toBeNull();
    expect($(bar, '.grid-btn')).not.toBeNull();
    expect($(bar, '.app-name')?.textContent).toBe('Imkerei');
  });

  it('keeps a profile button with the links into the core in modules when the request fails', async () => {
    stubFetch(() => Promise.reject(new TypeError('offline')));
    const bar = await mount();
    const button = $(bar, '.profile-btn')!;
    expect(button.getAttribute('aria-label')).toBe('Profil');
    button.click();
    const links = [...$(bar, '.profile')!.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect($(bar, '.profile')!.hidden).toBe(false);
    expect(links).toEqual([`${CORE}/konto/sicherheit`, `${CORE}/`]);
  });

  it('says it in English', async () => {
    stubFetch(() => json({ error: 'x' }, 503));
    const bar = await mount({ core: CORE, lang: 'en' });
    expect(visibleTexts(bar)).toEqual(['Club', 'Connection problem', 'Reload']);
  });

  it('keeps the profile of the core (display-name) when the request fails', async () => {
    stubFetch(() => Promise.reject(new TypeError('offline')));
    const bar = await mount({ 'display-name': 'Erika' });
    expect(nameOf($(bar, '.profile-btn')!)).toBe('E – Profil von Erika');
    expect($(bar, '.sign-in')).toBeNull();
    expect($(bar, '.reload')).not.toBeNull();
  });
});

describe('loading and titles', () => {
  it('keeps the place of grid and profile button while loading', async () => {
    stubFetch(() => new Promise<Response>(() => {}));
    const bar = await mount();
    expect($$(bar, '.placeholder')).toHaveLength(2);
    expect($$(bar, '.placeholder').every((p) => p.getAttribute('aria-hidden') === 'true')).toBe(true);
    expect(STYLES).toMatch(new RegExp(`\\.placeholder \\{[^}]*width: ${TARGET_SIZE}px; height: ${TARGET_SIZE}px`));

    const core = await mount({ 'display-name': 'Erika' });
    expect($$(core, '.placeholder')).toHaveLength(1);
    expect($(core, '.profile-btn')).not.toBeNull();
  });

  it('never shows the module ID as the title', async () => {
    stubFetch(() => new Promise<Response>(() => {}));
    const loading = await mount();
    expect($(loading, '.app-name')?.textContent).toBe('');
    expect($(loading, '.app-name')?.hasAttribute('title')).toBe(false);

    stubFetch(() => json({ ...DATA, modules: [] }));
    const hidden = await mount();
    expect(visibleTexts(hidden)).not.toContain('imkerei');
    expect($(hidden, '.app-name')?.textContent).toBe('');
  });

  it('gives the app name a title, for names cut short', async () => {
    stubFetch(() => json({ ...DATA, modules: [{ ...DATA.modules[1]!, name: { de: 'Imkereiverwaltungsgemeinschaft' } }] }));
    const bar = await mount();
    expect($(bar, '.app-name')?.getAttribute('title')).toBe('Imkereiverwaltungsgemeinschaft');
  });

  it('gives icon buttons a tooltip with their name', async () => {
    stubFetch(() => json({ ...DATA, counters: { notifications: { unread: 3, url: `${CORE}/n` } } }));
    const bar = await mount();
    for (const sel of ['.grid-btn', '.counter', '.profile-btn']) {
      const n = $(bar, sel)!;
      expect(n.getAttribute('title'), sel).toBe(nameOf(n));
    }
    expect($(bar, '.grid-btn')?.getAttribute('title')).toBe('Apps');
  });

  it.each([
    ['de', 'Profil und Einstellungen'],
    ['en', 'Profile and settings'],
  ] as const)('names the profile button of the core "%s: %s" with profile-settings', async (lang, label) => {
    stubFetch(() => json(DATA));
    const bar = await mount({ lang, 'display-name': 'Erika', 'profile-settings': '' });
    const button = $(bar, '.profile-btn')!;
    expect(nameOf(button)).toBe(`EM – ${label}`);
    expect(nameOf(button)!.startsWith($(bar, '.avatar')!.textContent!)).toBe(true);
    expect(button.getAttribute('title')).toBe(nameOf(button));
  });

  it('keeps the plain name without initials (person icon, no text)', async () => {
    stubFetch(() => Promise.reject(new TypeError('offline')));
    const plain = await mount();
    expect($(plain, '.avatar')).toBeNull();
    expect($(plain, '.profile-btn')!.getAttribute('aria-label')).toBe('Profil');

    stubFetch(() => Promise.reject(new TypeError('offline')));
    const settings = await mount({ 'profile-settings': '', 'profile-expanded': 'false' });
    expect($(settings, '.profile-btn')!.getAttribute('aria-label')).toBe('Profil und Einstellungen');
  });

  it('keeps the badge "99+" on its button', () => {
    const rule = /\.badge \{([^}]*)\}/.exec(STYLES)?.[1] ?? '';
    expect(rule).toContain('inset-inline-end');
    expect(rule).not.toContain('inset-inline-start');
  });
});

describe('bottom sheet', () => {
  it('is modal and keeps the focus on its tiles with Tab', async () => {
    stubFetch(() => json(DATA));
    setWidth(360);
    const bar = await mount();
    key($(bar, '.grid-btn')!, 'Enter');
    const panel = $(bar, '.apps')!;
    expect(panel.getAttribute('aria-modal')).toBe('true');
    const tiles = $$(bar, '.tile');
    expect(active(bar)).toBe(tiles[0]);
    expect(key(tiles[0]!, 'Tab').defaultPrevented).toBe(true);
    expect(active(bar)).toBe(tiles[1]);
    key(tiles[1]!, 'Tab');
    key(tiles[2]!, 'Tab');
    expect(active(bar)).toBe(tiles[0]);
    tiles[0]!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey: true, bubbles: true, composed: true, cancelable: true }));
    expect(active(bar)).toBe(tiles[2]);
  });

  it('is not modal as a panel', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    key($(bar, '.grid-btn')!, 'Enter');
    expect($(bar, '.apps')!.hasAttribute('aria-modal')).toBe(false);
    expect(key($$(bar, '.tile')[0]!, 'Tab').defaultPrevented).toBe(false);
  });

  it('switches between panel and sheet when the window size changes', async () => {
    let wide = true;
    const listeners = new Set<() => void>();
    vi.stubGlobal('matchMedia', (query: string) => ({
      get matches() {
        return wide;
      },
      media: query,
      addEventListener: (_: string, l: () => void) => listeners.add(l),
      removeEventListener: (_: string, l: () => void) => listeners.delete(l),
    }));
    stubFetch(() => json(DATA));
    const bar = await mount();
    key($(bar, '.grid-btn')!, 'Enter');
    expect($(bar, '.apps')!.dataset.layout).toBe('panel');
    wide = false;
    listeners.forEach((l) => l());
    expect($(bar, '.apps')!.dataset.layout).toBe('sheet');
    expect($(bar, '.scrim')!.hidden).toBe(false);
    bar.remove();
    expect(listeners.size).toBe(0);
  });
});

describe('refresh', () => {
  it('loads again when the tab becomes visible, at most once a minute', async () => {
    let now = 1_000_000;
    vi.spyOn(Date, 'now').mockImplementation(() => now);
    const mock = stubFetch(() => json(DATA));
    await mount();
    expect(mock).toHaveBeenCalledTimes(1);
    const visible = () => document.dispatchEvent(new Event('visibilitychange'));
    now += REFRESH_MS - 1;
    visible();
    await settle();
    expect(mock).toHaveBeenCalledTimes(1);
    now += 1;
    visible();
    await settle();
    expect(mock).toHaveBeenCalledTimes(2);
    visible();
    await settle();
    expect(mock).toHaveBeenCalledTimes(2);
  });

  it('follows <html lang>', async () => {
    stubFetch(() => json(DATA));
    const bar = await mount();
    document.documentElement.lang = 'en';
    await settle();
    expect($(bar, '.app-name')?.textContent).toBe('Beekeeping');
  });
});

describe('texts', () => {
  it('sets translations as text, never as HTML', async () => {
    const en = MESSAGES.en;
    MESSAGES.en = { ...en, apps: '<b>Apps</b>' };
    try {
      stubFetch(() => json(DATA));
      const bar = await mount({ core: CORE, current: 'imkerei', lang: 'en' });
      $(bar, '.grid-btn')!.click();
      expect($(bar, '.panel-title')?.textContent).toBe('<b>Apps</b>');
      expect($(bar, '.grid-btn')?.getAttribute('aria-label')).toBe('<b>Apps</b>');
      expect(bar.shadowRoot!.querySelector('b')).toBeNull();
    } finally {
      MESSAGES.en = en;
    }
  });

  it('de.json and en.json have the same keys', () => {
    expect(Object.keys(MESSAGES.en).sort()).toEqual(Object.keys(MESSAGES.de).sort());
    for (const lang of ['de', 'en'] as const) {
      for (const v of Object.values(MESSAGES[lang])) expect(v.trim()).not.toBe('');
    }
  });

  it.each(['de', 'en'] as const)('shows no text without a key (%s)', async (lang) => {
    const data = { ...DATA, counters: { notifications: { unread: 3, url: `${CORE}/n` } } };
    stubFetch(() => json(data));
    const bar = await mount({ core: CORE, current: 'imkerei', lang });
    $(bar, '.grid-btn')!.click();
    const fromData = new Set([
      ...DATA.modules.flatMap((m) => Object.values(m.name)),
      DATA.account.displayName,
    ]);
    const messages = new Set(Object.values(MESSAGES[lang]));
    for (const text of visibleTexts(bar)) {
      expect(messages.has(text) || fromData.has(text), text).toBe(true);
    }
    for (const n of bar.shadowRoot!.querySelectorAll('[aria-label]')) {
      const label = n.getAttribute('aria-label')!;
      const known = [...messages].some((m) => new RegExp(`^${m.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\{\w+\}\}/g, '.+')}$`).test(label));
      expect(known, label).toBe(true);
    }
  });
});

describe('account language', () => {
  function listen() {
    const events: CustomEvent[] = [];
    const listener = (e: Event) => events.push(e as CustomEvent);
    document.addEventListener(LANGUAGE_EVENT, listener);
    onTestFinished(() => document.removeEventListener(LANGUAGE_EVENT, listener));
    return events;
  }

  it('fires once when the account language differs from the page', async () => {
    const events = listen();
    stubFetch(() => json({ ...DATA, account: { displayName: 'Erika', language: 'en' } }));
    const bar = await mount();
    expect(events).toHaveLength(1);
    const e = events[0]!;
    expect(e.detail).toEqual({ language: 'en' });
    expect(e.bubbles).toBe(true);
    expect(e.composed).toBe(true);
    expect(e.cancelable).toBe(false);
    expect(e.target).toBe(bar);
    // The bar keeps following the page, not the account.
    expect($(bar, '.sign-in')).toBeNull();
    expect(visibleTexts(bar)).toContain('Imkerei');
    // A page that does not follow is not asked again at the next load.
    await bar.load();
    expect(events).toHaveLength(1);
  });

  it.each([
    ['the same language', { displayName: 'Erika', language: 'de' }, {}],
    ['the same language in the lang attribute', { displayName: 'Erika', language: 'en' }, { lang: 'en' }],
    ['no language', { displayName: 'Erika' }, {}],
    ['an unknown code', { displayName: 'Erika', language: 'xx' }, {}],
  ])('stays quiet with %s', async (_name, account, attrs) => {
    const events = listen();
    stubFetch(() => json({ ...DATA, account }));
    await mount({ core: CORE, current: 'imkerei', ...attrs });
    expect(events).toHaveLength(0);
  });

  it('stays quiet without a session', async () => {
    const events = listen();
    stubFetch(() => json({ error: 'unauthenticated' }, 401));
    await mount();
    expect(events).toHaveLength(0);
  });
});
