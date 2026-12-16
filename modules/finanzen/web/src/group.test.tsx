import { describe, expect, it } from 'vitest';
// The real <vos-nav> of the core (web/topbar), so the menu below merges the
// pages of the group as in the browser.
import '@vereinos/topbar/nav';
import manifest from '../../../../modules/finanzen/module.json';
import { MENU_GROUP } from './components/app-nav';
import { NAV_ITEMS } from './lib/nav';
import de from './locales/de.json';
import en from './locales/en.json';
import { FakeServer } from './test/fake-server';
import { flush, renderApp, until } from './test/helpers';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ, RIGHT_SETUP, RIGHT_SUB_CASH } from './types';

/** The rights of the role hint "kassenwart" in module.json. */
const TREASURER = [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE, RIGHT_SETUP];
const OWN = ['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb', 'Einrichten'];

const nav = (root: HTMLElement) => root.querySelector('vos-nav');
const children = (root: HTMLElement) => [...root.querySelectorAll('vos-nav > a')].map((a) => a.textContent);
/** The entries <vos-nav> draws in its shadow DOM. */
const drawn = (root: HTMLElement) => [...(nav(root)?.shadowRoot?.querySelectorAll<HTMLElement>('.nav .item:not(.more)') ?? [])];
const labels = (items: HTMLElement[]) => items.map((i) => i.querySelector('.label')?.textContent);

/** What the top bar announces for an account that sees only this module in the group (sdk/topbar.md). */
function announceGroups() {
  const page = { module: 'finanzen', label: { de: 'Kassenbuch', en: 'Cash book' }, icon: 'list', url: `${window.location.origin}/` };
  const groups = [{ id: 'finanzen', name: { de: 'Finanzen', en: 'Finances' }, url: page.url, pages: [page] }];
  document.dispatchEvent(new CustomEvent('vos-topbar-groups', { bubbles: true, composed: true, detail: { groups } }));
}

describe('menu group "Finanzen"', () => {
  it('module.json names the cash book as its one group page, labelled and drawn as the own "/"', () => {
    const group = manifest.provides.group;
    expect(group.id).toBe(MENU_GROUP);
    expect(group.pages).toHaveLength(1);
    const [page] = group.pages;
    expect(page!.path).toBe('/');
    expect(page!.label.de).toBe(de.nav.ledger);
    expect(page!.label.en).toBe(en.nav.ledger);
    expect(page!.icon).toBe(NAV_ITEMS.find((i) => i.to === '/')!.icon);
  });

  it.each(['/', '/book', '/count', '/overview', '/settings', '/accounts', '/categories', '/setup'])('%s: the menu names the group, its children stay', async (path) => {
    const server = new FakeServer();
    server.rights = TREASURER;
    const app = await renderApp({ path });
    await until(() => children(app.container).length > 0);
    expect(nav(app.container)!.getAttribute('group')).toBe('finanzen');
    expect(children(app.container)).toEqual(OWN);
  });

  it.each([
    ['a reader on /settings', [RIGHT_READ], '/settings'],
    ['a sub cash box on /overview', [RIGHT_SUB_CASH], '/overview'],
  ])('"Kein Zugriff" with a menu (%s) names the group too', async (_, rights, path) => {
    const server = new FakeServer();
    server.rights = rights;
    server.subCash = ['acc-cash'];
    const app = await renderApp({ path });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(nav(app.container)!.getAttribute('group')).toBe('finanzen');
  });

  it('with the group of the top bar the menu keeps its five entries; on /count "Kassenbuch" is active', async () => {
    const server = new FakeServer();
    server.rights = TREASURER;
    const app = await renderApp({ path: '/count' });
    await until(() => drawn(app.container).length === 5);
    expect(nav(app.container)!.shadowRoot!.querySelector('nav')!.getAttribute('aria-label')).toBe('Vereinskasse');
    announceGroups();
    await flush();
    await until(() => nav(app.container)!.shadowRoot!.querySelector('nav')!.getAttribute('aria-label') === 'Finanzen');
    const items = drawn(app.container);
    expect(labels(items)).toEqual(OWN);
    expect(items.map((i) => i.getAttribute('href'))).toEqual(['/', '/book', '/overview', '/inbox', '/settings'].map((p) => `${window.location.origin}${p}`));
    expect(items.filter((i) => i.getAttribute('aria-current') === 'page').map((i) => i.querySelector('.label')?.textContent)).toEqual(['Kassenbuch']);
  });

  it('a sub cash box sees the group menu without locked entries', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_SUB_CASH];
    server.subCash = ['acc-cash'];
    const app = await renderApp();
    await until(() => drawn(app.container).length === 2);
    announceGroups();
    await flush();
    await until(() => nav(app.container)!.shadowRoot!.querySelector('nav')!.getAttribute('aria-label') === 'Finanzen');
    expect(labels(drawn(app.container))).toEqual(['Kassenbuch', 'Buchen']);
  });
});
