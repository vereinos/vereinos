import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import './nav-index';
import { MESSAGES } from './i18n';
import { currentPage, groupEntries, groupName, INSET_BOTTOM, INSET_LEFT, NAVIGATE_EVENT, type VosNav } from './nav';
import { NAV_ICONS } from './nav-icons';
import { NAV_STYLES } from './nav-styles';
import { printHostRules } from './test-print';
import { TARGET_SIZE } from './sizes';

const ORIGIN = window.location.origin;

/** Window width for matchMedia('(min-width: …px)'), with listeners for changes. */
function setWidth(width: number) {
  const listeners = new Set<() => void>();
  const state = { width };
  vi.stubGlobal('matchMedia', (query: string) => {
    const m = /min-width:\s*(\d+)px/.exec(query);
    return {
      get matches() {
        return m ? state.width >= Number(m[1]) : false;
      },
      media: query,
      addEventListener: (_: string, l: () => void) => listeners.add(l),
      removeEventListener: (_: string, l: () => void) => listeners.delete(l),
    };
  });
  return {
    listeners,
    resize(w: number) {
      state.width = w;
      listeners.forEach((l) => l());
    },
  };
}

/** Lets the MutationObserver of the element run. */
async function settle() {
  for (let i = 0; i < 3; i++) await new Promise((r) => setTimeout(r, 0));
}

type Link = { href?: string; text: string; icon?: string; current?: boolean };

const LINKS: Link[] = [
  { href: '/', text: 'Übersicht', icon: 'home', current: true },
  { href: '/staende', text: 'Stände', icon: 'map' },
  { href: '/planung', text: 'Planung', icon: 'calendar' },
  { href: '/auswertung', text: 'Auswertung', icon: 'chart' },
  { href: '/einstellungen', text: 'Einstellungen', icon: 'settings' },
  { href: '/hilfe', text: 'Hilfe', icon: 'info' },
];

function child(l: Link): HTMLAnchorElement {
  const a = document.createElement('a');
  if (l.href !== undefined) a.setAttribute('href', l.href);
  if (l.icon) a.setAttribute('icon', l.icon);
  if (l.current) a.setAttribute('aria-current', 'page');
  a.textContent = l.text;
  return a;
}

function mount(links: Link[], attrs: Record<string, string> = {}): VosNav {
  const nav = document.createElement('vos-nav') as VosNav;
  for (const [k, v] of Object.entries(attrs)) nav.setAttribute(k, v);
  nav.append(...links.map(child));
  document.body.append(nav);
  return nav;
}

const $ = (nav: VosNav, sel: string) => nav.shadowRoot!.querySelector<HTMLElement>(sel);
const $$ = (nav: VosNav, sel: string) => [...nav.shadowRoot!.querySelectorAll<HTMLElement>(sel)];
const active = (nav: VosNav) => nav.shadowRoot!.activeElement;
const items = (nav: VosNav) => $$(nav, '.nav .item:not(.more)');
const labels = (list: HTMLElement[]) => list.map((n) => n.querySelector('.label')?.textContent);
const inset = (name: string) => document.documentElement.style.getPropertyValue(name);

function key(target: EventTarget, k: string, init: KeyboardEventInit = {}) {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, composed: true, cancelable: true, ...init });
  target.dispatchEvent(e);
  return e;
}

/** Clicks n; returns whether the default (following the link) was prevented. */
function click(n: HTMLElement, init: MouseEventInit = {}): boolean {
  const e = new MouseEvent('click', { bubbles: true, composed: true, cancelable: true, button: 0, ...init });
  n.dispatchEvent(e);
  return e.defaultPrevented;
}

beforeEach(() => {
  document.documentElement.lang = 'de';
  setWidth(1024);
  // jsdom cannot navigate; stop it after the element had its say.
  document.addEventListener('click', stopNavigation);
});

function stopNavigation(e: Event) {
  if (!e.defaultPrevented) (e as MouseEvent & { followed?: boolean }).followed = true;
  e.preventDefault();
}

afterEach(() => {
  document.removeEventListener('click', stopNavigation);
  document.body.innerHTML = '';
  document.documentElement.removeAttribute('lang');
  document.documentElement.removeAttribute('style');
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('entries', () => {
  it('reads text, href, icon and aria-current of the child links', () => {
    const nav = mount(LINKS.slice(0, 3));
    const list = items(nav);
    expect(labels(list)).toEqual(['Übersicht', 'Stände', 'Planung']);
    expect(list.map((a) => a.getAttribute('href'))).toEqual([`${ORIGIN}/`, `${ORIGIN}/staende`, `${ORIGIN}/planung`]);
    expect(list[0]!.getAttribute('aria-current')).toBe('page');
    expect(list[1]!.hasAttribute('aria-current')).toBe(false);
    expect(list[0]!.querySelector('path')?.getAttribute('d')).toBe(NAV_ICONS.home);
    expect(list[1]!.querySelector('path')?.getAttribute('d')).toBe(NAV_ICONS.map);
    expect($(nav, 'nav')!.getAttribute('aria-label')).toBe('Navigation der App');
  });

  it('trims the label and shows the first letter for an unknown or missing icon', () => {
    const nav = mount([
      { href: '/a', text: '  \n bienen   und\tvölker ', icon: 'rocket' },
      { href: '/b', text: 'Ämter' },
    ]);
    const list = items(nav);
    expect(labels(list)).toEqual(['bienen und völker', 'Ämter']);
    expect(list.map((a) => a.querySelector('.letter')?.textContent)).toEqual(['B', 'Ä']);
    expect(list[0]!.querySelector('svg')).toBeNull();
  });

  it('ignores other children', () => {
    const nav = mount(LINKS.slice(0, 2));
    nav.prepend(document.createElement('span'), Object.assign(document.createElement('button'), { textContent: 'Knopf' }));
    const div = document.createElement('div');
    div.append(child({ href: '/innen', text: 'Innen' }));
    nav.append(div);
    return settle().then(() => expect(labels(items(nav))).toEqual(['Übersicht', 'Stände']));
  });

  it('draws again when a child is added or removed', async () => {
    const nav = mount(LINKS.slice(0, 2));
    nav.append(child({ href: '/neu', text: 'Neu', icon: 'add' }));
    await settle();
    expect(labels(items(nav))).toEqual(['Übersicht', 'Stände', 'Neu']);
    nav.querySelector('a')!.remove();
    await settle();
    expect(labels(items(nav))).toEqual(['Stände', 'Neu']);
  });

  it('draws again when aria-current, href, icon or the text change', async () => {
    const nav = mount(LINKS.slice(0, 2));
    const [first, second] = [...nav.querySelectorAll('a')];
    first!.removeAttribute('aria-current');
    second!.setAttribute('aria-current', 'page');
    await settle();
    expect(items(nav).map((a) => a.getAttribute('aria-current'))).toEqual([null, 'page']);
    second!.setAttribute('href', '/orte');
    second!.setAttribute('icon', 'list');
    second!.firstChild!.textContent = 'Orte';
    await settle();
    const b = items(nav)[1]!;
    expect(b.getAttribute('href')).toBe(`${ORIGIN}/orte`);
    expect(b.querySelector('path')?.getAttribute('d')).toBe(NAV_ICONS.list);
    expect(b.querySelector('.label')?.textContent).toBe('Orte');
  });

  it('draws again for attributes of a child, not of a grandchild', async () => {
    const nav = mount(LINKS.slice(0, 2));
    const a = nav.querySelector('a')!;
    const span = document.createElement('span');
    span.textContent = ' Start';
    a.append(span);
    await settle();
    const before = items(nav)[0];
    expect(before?.querySelector('.label')?.textContent).toBe('Übersicht Start');
    span.setAttribute('title', 'Start');
    span.setAttribute('aria-current', 'page');
    span.setAttribute('href', '/x');
    await settle();
    expect(items(nav)[0]).toBe(before);
    a.setAttribute('icon', 'list');
    await settle();
    expect(items(nav)[0]).not.toBe(before);
    expect(items(nav)[0]?.querySelector('path')?.getAttribute('d')).toBe(NAV_ICONS.list);
  });

  it('takes its name from the label attribute and its language from lang', () => {
    expect($(mount(LINKS.slice(0, 1), { label: 'Imkerei' }), 'nav')!.getAttribute('aria-label')).toBe('Imkerei');
    const en = mount(LINKS, { lang: 'en' });
    expect($(en, 'nav')!.getAttribute('aria-label')).toBe('App navigation');
    expect($(en, '.more .label')!.textContent).toBe('More');
  });
});

describe('symbols', () => {
  const doc = Object.values(import.meta.glob('../../../sdk/nav.md', { query: '?raw', import: 'default', eager: true }))[0] as string;

  it('has "drop" for feed types next to "inventory"', () => {
    expect(Object.keys(NAV_ICONS)).toEqual(expect.arrayContaining(['inventory', 'drop']));
    const nav = mount([{ href: '/feed-types', text: 'Futtersorten', icon: 'drop' }]);
    expect($(nav, '.nav .item path')?.getAttribute('d')).toBe(NAV_ICONS.drop);
  });

  it('sdk/nav.md names exactly the set of the element', () => {
    const list = /## Symbole\n\n[^\n]*\n\n(.*)\n/.exec(doc)?.[1] ?? '';
    expect([...list.matchAll(/`([a-z]+)`/g)].map((m) => m[1])).toEqual(Object.keys(NAV_ICONS));
  });
});

describe('safety', () => {
  it.each([
    ['javascript:', 'javascript:alert(1)'],
    ['JavaScript with spaces', '  JaVaScRiPt:alert(1)'],
    ['data:', 'data:text/html,<script>alert(1)</script>'],
    ['another origin', 'https://evil.example/'],
    ['protocol-relative other origin', '//evil.example/x'],
    ['mailto:', 'mailto:a@example.org'],
    ['empty', ''],
    ['no href', undefined],
  ])('drops a child with %s', (_, href) => {
    const nav = mount([{ href, text: 'Böse' }, { href: '/gut', text: 'Gut' }]);
    expect(labels(items(nav))).toEqual(['Gut']);
    expect(nav.shadowRoot!.innerHTML).not.toContain('Böse');
  });

  it('shows markup in a label as text and creates no element from it', () => {
    const nav = mount([{ href: '/x', text: '<img src=x onerror=alert(1)>' }]);
    expect(items(nav)[0]!.querySelector('.label')?.textContent).toBe('<img src=x onerror=alert(1)>');
    expect(nav.shadowRoot!.querySelector('img')).toBeNull();
  });

  it('copies no markup of the children into the shadow root', () => {
    const nav = document.createElement('vos-nav') as VosNav;
    const a = child({ href: '/x', text: '' });
    a.innerHTML = '<b onclick="alert(1)">Fett</b><img src="x">';
    a.setAttribute('onclick', 'alert(2)');
    a.setAttribute('target', '_blank');
    nav.append(a);
    document.body.append(nav);
    const item = items(nav)[0]!;
    expect(item.querySelector('.label')?.textContent).toBe('Fett');
    expect(nav.shadowRoot!.querySelector('b, img, [onclick], [target]')).toBeNull();
  });

  it('renders nothing without valid entries', () => {
    const nav = mount([{ href: 'javascript:void 0', text: 'X' }]);
    expect($(nav, 'nav')).toBeNull();
    expect(nav.shadowRoot!.textContent?.trim() || '').not.toMatch(/Navigation|Mehr/);
  });
});

describe('more', () => {
  it('shows up to five destinations without "More"', () => {
    const nav = mount(LINKS.slice(0, 5));
    expect(items(nav)).toHaveLength(5);
    expect($(nav, '.more')).toBeNull();
    expect($(nav, '.panel')).toBeNull();
  });

  it('shows four destinations and "More" with the rest from six on', () => {
    const nav = mount(LINKS);
    expect(labels(items(nav))).toEqual(['Übersicht', 'Stände', 'Planung', 'Auswertung']);
    const more = $(nav, '.more')!;
    expect(more.tagName).toBe('BUTTON');
    expect(more.getAttribute('aria-expanded')).toBe('false');
    expect(more.querySelector('.label')?.textContent).toBe('Mehr');
    expect(labels($$(nav, '.panel .row'))).toEqual(['Einstellungen', 'Hilfe']);
    expect($(nav, '.panel')!.hidden).toBe(true);
    expect(more.hasAttribute('data-active')).toBe(false);
  });

  it('marks "More" when the current page is in it', () => {
    const nav = mount(LINKS.map((l) => ({ ...l, current: l.text === 'Hilfe' })));
    expect($(nav, '.more')!.dataset.active).toBe('true');
    expect($$(nav, '.panel .row')[1]!.getAttribute('aria-current')).toBe('page');
    expect(items(nav).some((a) => a.hasAttribute('aria-current'))).toBe(false);
    expect(NAV_STYLES).toMatch(/\.more\[data-active='true'\] \.indicator \{[^}]*background:/);
  });

  it.each(['Enter', ' '])('opens with %j, moves with the arrow keys and closes with Escape', (k) => {
    const nav = mount([...LINKS, { href: '/mehr', text: 'Noch mehr' }]);
    const more = $(nav, '.more')!;
    expect(key(more, k).defaultPrevented).toBe(true);
    const panel = $(nav, '.panel')!;
    expect(panel.hidden).toBe(false);
    expect($(nav, '.more')!.getAttribute('aria-expanded')).toBe('true');
    expect($(nav, '.more')!.getAttribute('aria-controls')).toBe(panel.id);
    expect(panel.getAttribute('role')).toBe('dialog');
    expect(panel.getAttribute('aria-labelledby')).toBe($(nav, '.panel-title')!.id);
    const rows = $$(nav, '.row');
    expect(active(nav)).toBe(rows[0]);
    key(rows[0]!, 'ArrowDown');
    expect(active(nav)).toBe(rows[1]);
    key(rows[1]!, 'End');
    expect(active(nav)).toBe(rows[2]);
    key(rows[2]!, 'ArrowDown');
    expect(active(nav)).toBe(rows[2]);
    key(rows[2]!, 'ArrowUp');
    expect(active(nav)).toBe(rows[1]);
    key(rows[1]!, 'Home');
    expect(active(nav)).toBe(rows[0]);
    key(document, 'Escape');
    expect($(nav, '.panel')!.hidden).toBe(true);
    expect(active(nav)).toBe($(nav, '.more'));
    expect($(nav, '.more')!.getAttribute('aria-expanded')).toBe('false');
  });

  it('opens on click, closes with "Close" and by a pointer outside', () => {
    const nav = mount(LINKS);
    $(nav, '.more')!.click();
    expect($(nav, '.panel')!.hidden).toBe(false);
    $(nav, '.close')!.click();
    expect($(nav, '.panel')!.hidden).toBe(true);
    expect(active(nav)).toBe($(nav, '.more'));
    $(nav, '.more')!.click();
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true, composed: true }));
    expect($(nav, '.panel')!.hidden).toBe(true);
  });

  it('is a panel beside the rail on the desktop, not modal', () => {
    const nav = mount(LINKS);
    $(nav, '.more')!.click();
    const panel = $(nav, '.panel')!;
    expect(panel.dataset.layout).toBe('panel');
    expect(panel.hasAttribute('aria-modal')).toBe(false);
    expect($(nav, '.scrim')!.hidden).toBe(true);
    expect(key($$(nav, '.row')[0]!, 'Tab').defaultPrevented).toBe(false);
  });

  it('is a modal sheet on the phone and keeps Tab inside', () => {
    setWidth(360);
    const nav = mount(LINKS);
    key($(nav, '.more')!, 'Enter');
    const panel = $(nav, '.panel')!;
    expect(panel.dataset.layout).toBe('sheet');
    expect(panel.getAttribute('aria-modal')).toBe('true');
    expect($(nav, '.scrim')!.hidden).toBe(false);
    const [first, second] = $$(nav, '.row');
    const close = $(nav, '.close')!;
    expect(active(nav)).toBe(first);
    expect(key(first!, 'Tab').defaultPrevented).toBe(true);
    expect(active(nav)).toBe(second);
    key(second!, 'Tab');
    expect(active(nav)).toBe(close);
    key(close, 'Tab');
    expect(active(nav)).toBe(first);
    key(first!, 'Tab', { shiftKey: true });
    expect(active(nav)).toBe(close);
    expect(NAV_STYLES).toMatch(/\.panel\[data-layout='sheet'\] \{[^}]*bottom: 0;[^}]*env\(safe-area-inset-bottom/);
  });

  it('stays open and keeps the focus when the children change', async () => {
    const nav = mount(LINKS);
    key($(nav, '.more')!, 'Enter');
    key($$(nav, '.row')[0]!, 'ArrowDown');
    nav.querySelectorAll('a')[1]!.textContent = 'Orte';
    await settle();
    expect($(nav, '.panel')!.hidden).toBe(false);
    expect((active(nav) as HTMLElement).textContent).toContain('Hilfe');
  });

  it('listens on the document only while its own "More" is open', () => {
    const listeners = new Set<string>();
    const add = document.addEventListener.bind(document);
    const remove = document.removeEventListener.bind(document);
    const tracked = (type: string) => type === 'keydown' || type === 'pointerdown';
    vi.spyOn(document, 'addEventListener').mockImplementation((type, l, o) => {
      if (tracked(type)) listeners.add(type);
      add(type, l, o);
    });
    vi.spyOn(document, 'removeEventListener').mockImplementation((type, l, o) => {
      if (tracked(type)) listeners.delete(type);
      remove(type, l, o);
    });
    const first = mount(LINKS);
    const second = mount(LINKS);
    expect(listeners.size).toBe(0);
    $(first, '.more')!.click();
    expect([...listeners].sort()).toEqual(['keydown', 'pointerdown']);
    key(document.body, 'Escape');
    expect($(first, '.panel')!.hidden).toBe(true);
    expect($(second, '.panel')!.hidden).toBe(true);
    expect(listeners.size).toBe(0);
    $(second, '.more')!.click();
    expect(listeners.size).toBe(2);
    key(document.body, 'Escape');
    expect($(second, '.panel')!.hidden).toBe(true);
    expect($(first, '.panel')!.hidden).toBe(true);
    expect(listeners.size).toBe(0);
    $(first, '.more')!.click();
    first.remove();
    expect(listeners.size).toBe(0);
    expect(vi.mocked(document.addEventListener).mock.calls.filter(([t]) => tracked(t))).toHaveLength(6);
    expect(vi.mocked(document.removeEventListener).mock.calls.filter(([t]) => tracked(t))).toHaveLength(6);
  });

  it('closes when the entries no longer overflow', async () => {
    const nav = mount(LINKS);
    $(nav, '.more')!.click();
    nav.lastElementChild!.remove();
    await settle();
    expect($(nav, '.more')).toBeNull();
    expect($(nav, '.panel')).toBeNull();
  });
});

describe('navigation', () => {
  it('fires vos-nav-navigate with the absolute href; the browser follows the link', () => {
    const nav = mount(LINKS.slice(0, 2));
    const seen: { href: string; composed: boolean; cancelable: boolean }[] = [];
    document.addEventListener(NAVIGATE_EVENT, (e) => {
      const ev = e as CustomEvent<{ href: string }>;
      seen.push({ href: ev.detail.href, composed: ev.composed, cancelable: ev.cancelable });
    });
    const followed = vi.fn();
    document.addEventListener('click', (e) => followed((e as MouseEvent & { followed?: boolean }).followed));
    expect(click(items(nav)[1]!)).toBe(true); // stopped by stopNavigation only
    expect(seen).toEqual([{ href: `${ORIGIN}/staende`, composed: true, cancelable: true }]);
    expect(followed).toHaveBeenCalledWith(true);
  });

  it('leaves the navigation to the page when it cancels the event', () => {
    const nav = mount(LINKS);
    nav.addEventListener(NAVIGATE_EVENT, (e) => e.preventDefault());
    let followed: boolean | undefined;
    document.addEventListener('click', (e) => (followed = (e as MouseEvent & { followed?: boolean }).followed));
    click(items(nav)[0]!);
    expect(followed).toBeUndefined();
    // Also from the "More" panel, which then closes.
    $(nav, '.more')!.click();
    click($$(nav, '.row')[0]!);
    expect(followed).toBeUndefined();
    expect($(nav, '.panel')!.hidden).toBe(true);
  });

  it.each([
    ['Ctrl', { ctrlKey: true }],
    ['Cmd', { metaKey: true }],
    ['Shift', { shiftKey: true }],
    ['Alt', { altKey: true }],
    ['the middle button', { button: 1 }],
  ])('does not fire it for a click with %s', (_, init) => {
    const nav = mount(LINKS.slice(0, 2));
    const fired = vi.fn();
    nav.addEventListener(NAVIGATE_EVENT, fired);
    click(items(nav)[0]!, init);
    expect(fired).not.toHaveBeenCalled();
  });
});

describe('menu group', () => {
  const FOREIGN = 'http://gruppentest-test2345.localhost:8399/group/';
  const GROUPS = [
    { id: 'andere', name: { de: 'Andere' }, url: `${ORIGIN}/x`, pages: [{ module: 'x', label: { de: 'X' }, url: `${ORIGIN}/x` }] },
    {
      id: 'finanzen',
      name: { de: 'Finanzen', en: 'Finances' },
      url: `${ORIGIN}/kasse`,
      pages: [
        { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: `${ORIGIN}/kasse` },
        { module: 'gruppentest', label: { de: 'Gruppentest', en: 'Group test' }, icon: 'people', url: FOREIGN },
      ],
    },
  ];
  const OWN: Link[] = [
    { href: '/kasse', text: 'Kasse', current: true },
    { href: '/einstellungen', text: 'Einstellungen', icon: 'settings' },
  ];

  function announce(groups: unknown) {
    document.dispatchEvent(new CustomEvent('vos-topbar-groups', { bubbles: true, composed: true, detail: { groups } }));
  }

  it('shows the pages of the group before its own children; a twin child gives way and hands on aria-current', async () => {
    const nav = mount(OWN, { group: 'finanzen' });
    announce(GROUPS);
    await settle();
    expect(labels(items(nav))).toEqual(['Kassenbuch', 'Gruppentest', 'Einstellungen']);
    expect(items(nav).map((a) => a.getAttribute('href'))).toEqual([`${ORIGIN}/kasse`, FOREIGN, `${ORIGIN}/einstellungen`]);
    expect(items(nav)[0]!.getAttribute('aria-current')).toBe('page');
    expect(items(nav).filter((a) => a.hasAttribute('aria-current'))).toHaveLength(1);
    expect(items(nav)[1]!.querySelector('svg path')?.getAttribute('d')).toBe(NAV_ICONS.people);
  });

  it('follows the language for the labels of the group', async () => {
    const nav = mount(OWN, { group: 'finanzen', lang: 'en' });
    announce(GROUPS);
    await settle();
    expect(labels(items(nav))).toEqual(['Cash book', 'Group test', 'Einstellungen']);
  });

  it('reads the groups of a bar that loaded before the menu was upgraded', async () => {
    const bar = document.createElement('vos-topbar');
    Object.defineProperty(bar, 'groups', { value: GROUPS });
    document.body.append(bar);
    const nav = mount(OWN, { group: 'finanzen' });
    await settle();
    expect(labels(items(nav))).toEqual(['Kassenbuch', 'Gruppentest', 'Einstellungen']);
    expect(items(nav)[0]!.getAttribute('aria-current')).toBe('page');
  });

  it('acts as before without the attribute, without the event and for an unknown group', async () => {
    const plain = mount([...OWN, { href: FOREIGN, text: 'Fremd' }]);
    const waiting = mount(OWN, { group: 'finanzen' });
    const unknown = mount(OWN, { group: 'verein' });
    await settle();
    expect(labels(items(waiting))).toEqual(['Kasse', 'Einstellungen']);
    announce(GROUPS);
    await settle();
    // Without group, links to other hosts are still dropped.
    expect(labels(items(plain))).toEqual(['Kasse', 'Einstellungen']);
    expect(labels(items(unknown))).toEqual(['Kasse', 'Einstellungen']);
    expect(labels(items(waiting))).toEqual(['Kassenbuch', 'Gruppentest', 'Einstellungen']);
  });

  it('follows a later load of the bar and a change of the attribute', async () => {
    const nav = mount(OWN, { group: 'finanzen' });
    announce(GROUPS);
    await settle();
    announce([]);
    await settle();
    expect(labels(items(nav))).toEqual(['Kasse', 'Einstellungen']);
    announce(GROUPS);
    nav.removeAttribute('group');
    await settle();
    expect(labels(items(nav))).toEqual(['Kasse', 'Einstellungen']);
    nav.setAttribute('group', 'finanzen');
    await settle();
    expect(labels(items(nav))).toEqual(['Kassenbuch', 'Gruppentest', 'Einstellungen']);
  });

  it('puts group pages under "More" like any entry', async () => {
    const nav = mount(LINKS.slice(1, 5), { group: 'finanzen' });
    announce(GROUPS);
    await settle();
    expect(labels(items(nav))).toEqual(['Kassenbuch', 'Gruppentest', 'Stände', 'Planung']);
    expect($(nav, '.more')).not.toBeNull();
  });

  it('fires no vos-nav-navigate for a page on another host, but does for its own host', async () => {
    const nav = mount(OWN, { group: 'finanzen' });
    announce(GROUPS);
    await settle();
    const fired = vi.fn();
    nav.addEventListener(NAVIGATE_EVENT, fired);
    click(items(nav)[1]!);
    expect(fired).not.toHaveBeenCalled();
    click(items(nav)[0]!);
    expect(fired).toHaveBeenCalledTimes(1);
    expect((fired.mock.calls[0]![0] as CustomEvent).detail).toEqual({ href: `${ORIGIN}/kasse` });
  });

  it('leaves out pages that do not fit: http on an https page, other schemes, no label', () => {
    const https = { protocol: 'https:', origin: 'https://finanzen.verein.example' };
    const groups = [
      {
        id: 'finanzen',
        pages: [
          { label: { de: 'Sicher' }, url: 'https://beitraege.verein.example/' },
          { label: { de: 'Unsicher' }, url: 'http://beitraege.verein.example/' },
          { label: { de: 'Skript' }, url: 'javascript:alert(1)' },
          { label: { de: 'Relativ' }, url: '/relativ' },
          { label: { de: '  ' }, url: 'https://beitraege.verein.example/leer' },
          { label: 'Text', url: 'https://beitraege.verein.example/text' },
          { label: { de: 'Doppelt' }, url: 'https://beitraege.verein.example/' },
          { label: { de: 'Eigen', en: 'Own' }, icon: 'rocket', url: 'https://finanzen.verein.example/a' },
        ],
      },
    ];
    expect(groupEntries(groups, 'finanzen', 'de', https)).toEqual([
      { href: 'https://beitraege.verein.example/', label: 'Sicher', icon: undefined, current: false, foreign: true },
      { href: 'https://finanzen.verein.example/a', label: 'Eigen', icon: undefined, current: false, foreign: false },
    ]);
    // On an http page (the test core) http is allowed.
    expect(groupEntries(groups, 'finanzen', 'de', { protocol: 'http:', origin: 'http://x.localhost' }).map((e) => e.label)).toContain('Unsicher');
    for (const bad of [undefined, null, 'x', {}, [null], [{ id: 'finanzen', pages: 'x' }]]) {
      expect(groupEntries(bad, 'finanzen', 'de', https)).toEqual([]);
    }
  });

  it('marks the group page of the address itself when no child is current', async () => {
    const path = window.location.pathname;
    try {
      window.history.replaceState(null, '', '/kasse/jahr/2026');
      const nav = mount([{ href: '/einstellungen', text: 'Einstellungen' }], { group: 'finanzen' });
      announce(GROUPS);
      await settle();
      expect(items(nav).map((a) => a.getAttribute('aria-current'))).toEqual(['page', null, null]);
      // A current child of the module wins, even off the group pages.
      const own = mount([{ href: '/einstellungen', text: 'Einstellungen', current: true }], { group: 'finanzen' });
      announce(GROUPS);
      await settle();
      expect(items(own).map((a) => a.getAttribute('aria-current'))).toEqual([null, null, 'page']);
    } finally {
      window.history.replaceState(null, '', path);
    }
  });

  it('finds the group page of an address: same origin, longest path, whole segments', () => {
    const page = (href: string) => ({ href, label: href, icon: undefined, current: false });
    const pages = [page('https://a.example/'), page('https://a.example/jahr'), page('https://b.example/jahr/x'), page('https://a.example/jahr/')];
    const at = (origin: string, pathname: string) => currentPage(pages, { origin, pathname });
    expect(at('https://a.example', '/')).toBe(0);
    expect(at('https://a.example', '/jahrbuch')).toBe(0);
    expect(at('https://a.example', '/jahr')).toBe(1);
    expect(at('https://a.example', '/jahr/2026')).toBe(3);
    expect(at('https://b.example', '/jahr/x/y')).toBe(2);
    expect(at('https://b.example', '/jahr')).toBe(-1);
    expect(at('https://c.example', '/')).toBe(-1);
  });

  it('names the menu after the group and shows the name in the rail only', async () => {
    const nav = mount(OWN, { group: 'finanzen', label: 'Kasse' });
    await settle();
    expect($(nav, 'nav')!.getAttribute('aria-label')).toBe('Kasse');
    expect($(nav, '.group-title')).toBeNull();
    announce(GROUPS);
    await settle();
    expect($(nav, 'nav')!.getAttribute('aria-label')).toBe('Finanzen');
    const title = $(nav, '.nav > .group-title')!;
    expect(title.textContent).toBe('Finanzen');
    expect(title.getAttribute('aria-hidden')).toBe('true');
    expect(title.nextElementSibling?.classList.contains('items')).toBe(true);
    nav.setAttribute('lang', 'en');
    await settle();
    expect($(nav, '.group-title')!.textContent).toBe('Finances');
    // The bar at 360 px keeps all its room for the entries.
    setWidth(360);
    nav.remove();
    document.body.append(nav);
    await settle();
    expect($(nav, 'nav')!.dataset.layout).toBe('bar');
    expect($(nav, '.group-title')).toBeNull();
    expect($(nav, 'nav')!.getAttribute('aria-label')).toBe('Finances');
    expect(groupName(GROUPS, 'verein', 'de')).toBe('');
    expect(groupName([{ id: 'finanzen', name: { de: '  ' } }], 'finanzen', 'de')).toBe('');
  });

  it('builds the links of the group without markup', async () => {
    const nav = mount([], { group: 'finanzen' });
    announce([{ id: 'finanzen', pages: [{ label: { de: '<img src=x onerror=alert(1)>' }, url: `${ORIGIN}/x` }] }]);
    await settle();
    expect(nav.shadowRoot!.querySelector('img')).toBeNull();
    expect(labels(items(nav))).toEqual(['<img src=x onerror=alert(1)>']);
  });
});

describe('layout', () => {
  it('keeps display against page resets and still hides with hidden', () => {
    expect(/:host \{([^}]*)\}/.exec(NAV_STYLES)?.[1]).toContain('display: block !important;');
    // jsdom ignores :host, so this checks the rule: being more specific than
    // :host, it wins although both are !important.
    expect(NAV_STYLES).toContain(':host([hidden]) { display: none !important; }');
  });

  it('hides itself on paper', () => {
    const nav = mount(LINKS.slice(0, 3));
    expect(printHostRules(nav.shadowRoot!)).toEqual(['display: none !important;']);
  });

  it('is a rail from 600 px on and sets the left inset', () => {
    setWidth(600);
    const nav = mount(LINKS.slice(0, 3));
    expect($(nav, 'nav')!.dataset.layout).toBe('rail');
    expect(inset(INSET_LEFT)).toBe('80px');
    expect(inset(INSET_BOTTOM)).toBe('0px');
  });

  it('is a bar below 600 px and sets the bottom inset with the safe area', () => {
    setWidth(599);
    const nav = mount(LINKS.slice(0, 3));
    expect($(nav, 'nav')!.dataset.layout).toBe('bar');
    expect(inset(INSET_LEFT)).toBe('0px');
    expect(inset(INSET_BOTTOM)).toMatch(/^calc\(80px \+ env\(safe-area-inset-bottom/);
  });

  it('switches between bar and rail when the window size changes', () => {
    const win = setWidth(1024);
    const nav = mount(LINKS);
    win.resize(360);
    expect($(nav, 'nav')!.dataset.layout).toBe('bar');
    expect(inset(INSET_LEFT)).toBe('0px');
    win.resize(800);
    expect($(nav, 'nav')!.dataset.layout).toBe('rail');
    expect(inset(INSET_LEFT)).toBe('80px');
    nav.remove();
    expect(win.listeners.size).toBe(0);
  });

  it('removes both variables when it leaves the page', () => {
    const nav = mount(LINKS);
    nav.remove();
    expect(inset(INSET_LEFT)).toBe('');
    expect(inset(INSET_BOTTOM)).toBe('');
  });

  it.each([1024, 360])('reserves no space without valid entries (%i px)', (w) => {
    setWidth(w);
    mount([{ href: 'https://evil.example/', text: 'X' }]);
    expect(inset(INSET_LEFT)).toBe('0px');
    expect(inset(INSET_BOTTOM)).toBe('0px');
  });

  it('gives every target at least 48 px and sits below the top bar', () => {
    expect(TARGET_SIZE).toBeGreaterThanOrEqual(48);
    const item = /\n\.item \{([^}]*)\}/.exec(NAV_STYLES)?.[1] ?? '';
    expect(item).toContain(`min-width: ${TARGET_SIZE}px`);
    expect(item).toMatch(/min-height: (\d+)px/);
    expect(Number(/min-height: (\d+)px/.exec(item)?.[1])).toBeGreaterThanOrEqual(TARGET_SIZE);
    expect(NAV_STYLES).toMatch(/\.close \{[^}]*min-width: 48px;[^}]*min-height: 48px/);
    expect(NAV_STYLES).toMatch(/\.nav\[data-layout='rail'\] \{[^}]*top: 64px;[^}]*width: 80px/);
    expect(NAV_STYLES).toMatch(/\.nav\[data-layout='bar'\] \{[^}]*bottom: 0;[^}]*env\(safe-area-inset-bottom/);
    // Below the top bar (z-index 40) and its panels.
    expect(Number(/\.nav \{[^}]*z-index: (\d+)/.exec(NAV_STYLES)?.[1])).toBeLessThan(40);
  });
});

describe('texts', () => {
  it.each(['de', 'en'] as const)('shows only its own texts from i18n (%s)', (lang) => {
    const nav = mount(LINKS, { lang });
    $(nav, '.more')!.click();
    const own = new Set(['navLabel', 'navMore', 'navClose'].map((k) => MESSAGES[lang][k as keyof (typeof MESSAGES)['de']]));
    const fromPage = new Set(LINKS.map((l) => l.text));
    const texts: string[] = [];
    const walk = (n: Node) => {
      if (n instanceof Element && (n.tagName === 'STYLE' || n.getAttribute('aria-hidden') === 'true')) return;
      if (n.nodeType === Node.TEXT_NODE && n.textContent?.trim()) texts.push(n.textContent.trim());
      n.childNodes.forEach(walk);
    };
    walk(nav.shadowRoot!);
    for (const t of texts) expect(own.has(t) || fromPage.has(t), t).toBe(true);
    expect(own.has($(nav, 'nav')!.getAttribute('aria-label')!)).toBe(true);
  });
});
