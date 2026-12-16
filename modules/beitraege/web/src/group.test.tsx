import { describe, expect, it } from 'vitest';
// The real <vos-nav> of the core (web/topbar), so the menu below merges the
// pages of the group as in the browser.
import '@vereinos/topbar/nav';
import manifest from '../../../../modules/beitraege/module.json';
import { MENU_GROUP } from './components/app-nav';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { flush, renderApp, until } from './test/helpers';
import { RIGHT_COLLECT, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from './types';

const OWN = ['Sollliste', 'Einzug', 'Mandate', 'Zahler', 'Sätze', 'Ermäßigungen'];
const OWN_SETUP = [...OWN, 'Einrichtung'];

const nav = (root: HTMLElement) => root.querySelector('vos-nav');
const children = (root: HTMLElement) => [...root.querySelectorAll('vos-nav > a')].map((a) => a.textContent);
/** The entries <vos-nav> draws in its shadow DOM: the bar or rail, then the rows under "Mehr". */
const drawn = (root: HTMLElement) => [...(nav(root)?.shadowRoot?.querySelectorAll<HTMLElement>('.nav .item:not(.more), .panel .row') ?? [])];
const labels = (items: HTMLElement[]) => items.map((i) => i.querySelector('.label')?.textContent ?? i.textContent);
const navLabel = (root: HTMLElement) => nav(root)?.shadowRoot?.querySelector('nav')?.getAttribute('aria-label');

/** What the top bar announces with the treasury on its own host and this module (sdk/topbar.md). */
function announceGroups() {
  const cash = { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: 'http://finanzen.localhost/' };
  const fees = { module: 'beitraege', label: manifest.provides.group.pages[0]!.label, icon: 'people', url: `${window.location.origin}/` };
  const groups = [{ id: 'finanzen', name: { de: 'Finanzen', en: 'Finances' }, url: cash.url, pages: [cash, fees] }];
  document.dispatchEvent(new CustomEvent('vos-topbar-groups', { bubbles: true, composed: true, detail: { groups } }));
}

const ROUTES = [
  '/',
  '/item',
  '/rates',
  '/reductions',
  '/payers',
  '/mandates',
  '/mandate',
  '/collections',
  '/collections/new',
  '/collection',
  '/audit',
  '/report',
  '/charge-run',
  '/einrichten',
];

describe('menu group "Finanzen"', () => {
  it('module.json names the fee list as its one group page "Beiträge"', () => {
    const group = manifest.provides.group;
    expect(group.id).toBe(MENU_GROUP);
    expect(group.pages).toHaveLength(1);
    const [page] = group.pages;
    expect(page!.path).toBe('/');
    expect(page!.order).toBe(10);
    expect(page!.icon).toBe('people');
    expect(page!.label).toEqual({ de: de.nav.group, en: en.nav.group });
    expect(de.nav.group).toBe('Beiträge');
    expect(en.nav.group).toBe('Fees');
  });

  it.each(ROUTES.flatMap((path) => [[path, true] as const, [path, false] as const]))('%s (setup %s): the menu names the group, its children stay', async (path, setup) => {
    const server = new FakeServer();
    server.rights = setup ? [RIGHT_READ, RIGHT_MANAGE, RIGHT_COLLECT, RIGHT_SETUP] : [RIGHT_READ];
    const app = await renderApp({ path });
    await until(() => children(app.container).length > 0);
    expect(nav(app.container)!.getAttribute('group')).toBe('finanzen');
    expect(children(app.container)).toEqual(setup ? OWN_SETUP : OWN);
  });

  it('without the address of the core there is neither bar nor menu', async () => {
    const server = new FakeServer();
    server.coreUrl = '';
    const app = await renderApp();
    await until(() => app.text().includes('Sollliste'));
    expect(nav(app.container)).toBeNull();
  });

  it.each([
    ['/', 'Beiträge'],
    ['/report', 'Beiträge'],
    ['/item', 'Beiträge'],
    ['/charge-run', 'Beiträge'],
    ['/collections', 'Einzug'],
  ])('with the group of the top bar on %s: cash book and fees first, own children without "Sollliste", "%s" active', async (path, current) => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_SETUP];
    const app = await renderApp({ path });
    await until(() => drawn(app.container).length === OWN_SETUP.length);
    expect(navLabel(app.container)).toBe('Beiträge');
    announceGroups();
    await flush();
    await until(() => navLabel(app.container) === 'Finanzen');
    const items = drawn(app.container);
    expect(labels(items)).toEqual(['Kassenbuch', 'Beiträge', ...OWN_SETUP.slice(1)]);
    expect(items[0]!.getAttribute('href')).toBe('http://finanzen.localhost/');
    expect(items[1]!.getAttribute('href')).toBe(`${window.location.origin}/`);
    expect(labels(items.filter((i) => i.getAttribute('aria-current') === 'page'))).toEqual([current]);
  });
});
