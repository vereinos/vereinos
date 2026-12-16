import { describe, expect, it } from 'vitest';
// The real <vos-nav> of the core (web/topbar), so the menu below merges the
// pages of the group as in the browser.
import '@vereinos/topbar/nav';
import treasury from '../../../../modules/finanzen/module.json';
import manifest from '../../../../modules/spenden/module.json';
import { MENU_GROUP } from './components/app-nav';
import { NAV_ICONS } from './lib/nav';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { flush, renderApp, until } from './test/helpers';
import { RIGHT_READ } from './types';

/** The own entries with every right of the module, for an account that is no donor. */
const OWN = ['Zuwendungen', 'Spender', 'Bestätigungen', 'Import', 'Einstellungen', 'Einrichtung'];

const nav = (root: HTMLElement) => root.querySelector('vos-nav');
const children = (root: HTMLElement) => [...root.querySelectorAll('vos-nav > a')].map((a) => a.textContent);
const shadow = (root: HTMLElement) => nav(root)?.shadowRoot ?? null;
/** The entries <vos-nav> draws in its bar or rail, and those under "Mehr". */
const drawn = (root: HTMLElement) => [...(shadow(root)?.querySelectorAll<HTMLElement>('.nav .item:not(.more)') ?? [])];
const rows = (root: HTMLElement) => [...(shadow(root)?.querySelectorAll<HTMLElement>('.panel .row') ?? [])];
const labels = (items: HTMLElement[]) => items.map((i) => i.querySelector('.label')?.textContent);
const navName = (root: HTMLElement) => shadow(root)?.querySelector('nav')?.getAttribute('aria-label');

/**
 * What the top bar announces for an account that sees the treasury and the
 * donations (sdk/topbar.md): the anchor "Kassenbuch" on its own host first,
 * then "Spenden" at "/" of this host.
 */
function announceGroups() {
  const pages = [
    { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: 'https://finanzen.verein.example/' },
    { module: 'spenden', label: { de: 'Spenden', en: 'Donations' }, icon: 'drop', url: `${window.location.origin}/` },
  ];
  const groups = [{ id: 'finanzen', name: { de: 'Finanzen', en: 'Finances' }, url: pages[0]!.url, pages }];
  document.dispatchEvent(new CustomEvent('vos-topbar-groups', { bubbles: true, composed: true, detail: { groups } }));
}

describe('menu group "Finanzen"', () => {
  it('module.json names "Spenden" as its one group page at "/", labelled as app.name, with a symbol of the menu', () => {
    const group = manifest.provides.group;
    expect(group.id).toBe(MENU_GROUP);
    expect(group.pages).toHaveLength(1);
    const [page] = group.pages;
    expect(page!.path).toBe('/');
    expect(page!.label.de).toBe(de.app.name);
    expect(page!.label.en).toBe(en.app.name);
    expect(page!.label).toEqual(manifest.name);
    expect(page!.icon).toBe('drop');
    expect(NAV_ICONS).toContain(page!.icon);
    expect(page!.order).toBe(10);
  });

  it('the role hint "kassenpruefer" reads only and has the name of the treasury', () => {
    const auditor = manifest.provides.role_hints.find((h) => h.role === 'kassenpruefer');
    const theirs = treasury.provides.role_hints.find((h) => h.role === 'kassenpruefer');
    expect(auditor?.rights).toEqual([RIGHT_READ]);
    expect(theirs).toBeDefined();
    expect(auditor?.name).toEqual(theirs!.name);
    expect(manifest.provides.role_hints.map((h) => h.role)).toEqual(['kassenwart', 'vorstand', 'spenden-lesen', 'kassenpruefer']);
  });

  it.each(['/', '/donors', '/donor', '/receipts', '/run', '/numbers', '/import', '/settings', '/setup', '/mine'])('%s: the menu names the group, its children stay', async (path) => {
    new FakeServer();
    const app = await renderApp({ path });
    await until(() => children(app.container).length > 0);
    expect(nav(app.container)!.getAttribute('group')).toBe('finanzen');
    expect(children(app.container)).toEqual(OWN);
  });

  it.each([
    ['a donor without spenden.lesen', true],
    ['an account without any access', false],
  ])('without spenden.lesen there is no menu (%s)', async (_, donor) => {
    const server = new FakeServer();
    server.rights = [];
    server.mine = donor ? { donations: [], receipts: [] } : null;
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes(donor ? 'Meine Spenden' : 'Kein Zugriff'));
    expect(nav(app.container)).toBeNull();
  });

  it('with the group of the top bar "Spenden" takes the place of the own "/" and is active there', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/' });
    await until(() => drawn(app.container).length === 4);
    expect(navName(app.container)).toBe('Spenden');
    announceGroups();
    await flush();
    await until(() => navName(app.container) === 'Finanzen');
    const items = [...drawn(app.container), ...rows(app.container)];
    expect(labels(items)).toEqual(['Kassenbuch', 'Spenden', ...OWN.slice(1)]);
    expect(items.map((i) => i.getAttribute('href'))).toEqual([
      'https://finanzen.verein.example/',
      ...['/', '/donors', '/receipts', '/import', '/settings', '/setup'].map((p) => `${window.location.origin}${p}`),
    ]);
    expect(labels(items.filter((i) => i.getAttribute('aria-current') === 'page'))).toEqual(['Spenden']);
  });

  it('on /donors "Spender" is the one active entry of the group menu', async () => {
    new FakeServer();
    const app = await renderApp({ path: '/donors' });
    await until(() => drawn(app.container).length === 4);
    announceGroups();
    await flush();
    await until(() => navName(app.container) === 'Finanzen');
    const current = shadow(app.container)!.querySelectorAll<HTMLElement>('[aria-current]');
    expect(labels([...current])).toEqual(['Spender']);
  });
});
