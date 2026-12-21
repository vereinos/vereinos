import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { loadSettings, STORAGE_KEY } from '@/lib/settings';
import { click, flush, jsonResponse, renderApp, RIGHTS_ADMIN, rightsOnly, settingsButton, stubApi } from '@/test/render';
import { ADMIN_DESTINATIONS } from './destinations';
import { BAR_MAX, hiddenInBar } from './navigation';

/** Labels of the destinations the bar below 600px shows (the rest is hidden there by CSS). */
const barLabels = (c: HTMLElement) =>
  [...c.querySelectorAll('nav > ul > li')].filter((li) => !li.classList.contains('max-medium:hidden')).map((li) => li.querySelector('a')!.textContent);
/** The text of the label tooltip right after el, or null without one; hidden from screen readers. */
function tooltipOf(el: Element): string | null {
  const tip = el.nextElementSibling;
  if (tip?.getAttribute('role') !== 'tooltip') return null;
  expect(tip.getAttribute('aria-hidden')).toBe('true');
  return tip.textContent;
}
const more = (c: HTMLElement) => c.querySelector<HTMLButtonElement>('nav [data-nav-more] > button');
const moreList = (c: HTMLElement) => c.querySelector<HTMLElement>('nav [data-nav-more] ul');

function key(el: Element, k: string) {
  act(() => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
  });
}

describe('hiddenInBar', () => {
  it('hides all from the fifth on with more than BAR_MAX destinations', () => {
    expect([...hiddenInBar(ADMIN_DESTINATIONS)]).toEqual(ADMIN_DESTINATIONS.slice(BAR_MAX - 1).map((d) => d.to));
  });

  it('hides nothing with at most BAR_MAX destinations', () => {
    expect(hiddenInBar(ADMIN_DESTINATIONS.slice(0, BAR_MAX)).size).toBe(0);
  });
});

describe('the navigation bar below 600px', () => {
  it('shows four destinations and "Mehr" with six, and "Mehr" lists the others', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(barLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach']);
    const button = more(app.container)!;
    expect(button.textContent).toBe('Mehr');
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(button.hasAttribute('data-active')).toBe(false);
    expect(moreList(app.container)).toBeNull();

    button.focus();
    await click(button);
    expect(button.getAttribute('aria-expanded')).toBe('true');
    const list = moreList(app.container)!;
    expect(button.getAttribute('aria-controls')).toBe(list.id);
    expect([...list.querySelectorAll('a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['Verein', '/verwaltung/verein'],
      ['Funktionen', '/verwaltung/rollen'],
    ]);
    // The first entry takes the focus, so the list works with the keyboard.
    expect(document.activeElement).toBe(list.querySelector('a'));

    key(document.activeElement!, 'Escape');
    expect(moreList(app.container)).toBeNull();
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(button);
  });

  it('closes the list on going to an entry, whose heading takes the focus', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await click(more(app.container));
    await click(moreList(app.container)!.querySelector('a[href="/verwaltung/rollen"]'));
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Funktionen');
    expect(moreList(app.container)).toBeNull();
    expect(document.activeElement).toBe(app.container.querySelector('h1'));
    // The current page lies behind "Mehr": "Mehr" is marked.
    expect(more(app.container)!.hasAttribute('data-active')).toBe(true);
  });

  it('marks "Mehr" on a page behind it, not on one in the bar', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    let app = await renderApp({ path: '/verwaltung/rollen' });
    await flush();
    expect(more(app.container)!.hasAttribute('data-active')).toBe(true);
    expect(more(app.container)!.querySelector('span')?.className).toContain('bg-secondary-container');
    expect(barLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach']);

    app = await renderApp({ path: '/verwaltung/personen' });
    await flush();
    expect(more(app.container)!.hasAttribute('data-active')).toBe(false);
  });

  it('closes on a click outside', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    await click(more(app.container));
    act(() => {
      document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
    });
    expect(moreList(app.container)).toBeNull();
  });

  it('has one destination "Personen" instead of members and accounts; with only core.accounts.read it leads to "Weitere Zugänge"', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const admin = await renderApp({ path: '/verwaltung/konten' });
    await flush();
    const labels = [...admin.container.querySelectorAll('nav[aria-label="Navigation der Verwaltung"] a')].map((a) => a.textContent);
    expect(labels).toContain('Personen');
    expect(labels).not.toContain('Mitglieder');
    expect(labels).not.toContain('Zugänge');
    const people = [...admin.container.querySelectorAll<HTMLAnchorElement>('nav a')].find((a) => a.textContent === 'Personen')!;
    expect(people.getAttribute('href')).toBe('/verwaltung/personen');
    // Current on both of its pages.
    expect(people.getAttribute('aria-current')).toBe('page');

    stubApi({ rights: rightsOnly('core.accounts.read') });
    const accounts = await renderApp({ path: '/verwaltung' });
    await flush();
    const only = [...accounts.container.querySelectorAll<HTMLAnchorElement>('nav a')].find((a) => a.textContent === 'Personen');
    expect(only?.getAttribute('href')).toBe('/verwaltung/konten');
  });

  it('has no "Mehr" with at most five destinations', async () => {
    stubApi({ rights: rightsOnly('core.members.read', 'core.accounts.read', 'core.roles.read') });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(barLabels(app.container).length).toBeLessThanOrEqual(BAR_MAX);
    expect(more(app.container)).toBeNull();

    stubApi({ rights: RIGHTS_ADMIN });
    const members = await renderApp({ path: '/' });
    await flush();
    expect(barLabels(members.container)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
    expect(more(members.container)).toBeNull();
  });
});

const railToggle = (c: HTMLElement) => c.querySelector<HTMLButtonElement>('nav [data-rail-toggle]');
const railRadio = (c: HTMLElement, value: string) => c.querySelector<HTMLInputElement>(`input[name="vos-rail"][value="${value}"]`);
/** The links of the rail (the first nav; a page may have its own tabs in a nav). */
const navLinks = (c: HTMLElement) => [...c.querySelector('nav')!.querySelectorAll<HTMLAnchorElement>(':scope > ul > li > a')];
const classes = (el: Element | null) => el?.className.split(/\s+/) ?? [];

describe('the rail from 600px', () => {
  it('shows labels by default, with a native toggle that names the list it controls', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/' });
    await flush();
    const toggle = railToggle(app.container)!;
    expect(toggle.tagName).toBe('BUTTON');
    expect(toggle.type).toBe('button');
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(toggle.getAttribute('aria-label')).toBe('Beschriftung der Seitenleiste');
    expect(tooltipOf(toggle)).toBe('Beschriftung ausblenden');
    expect(toggle.hasAttribute('title')).toBe(false);
    expect(toggle.getAttribute('aria-controls')).toBe(app.container.querySelector('nav > ul')!.id);
    expect(classes(toggle)).toEqual(expect.arrayContaining(['max-medium:hidden', 'medium:mt-auto', 'size-12']));
    expect(classes(app.container.querySelector('nav'))).toContain('medium:w-24');
    expect(classes(app.container.querySelector('main'))).toContain('medium:pl-30');
    for (const a of navLinks(app.container)) {
      expect(tooltipOf(a)).toBeNull();
      expect(a.querySelector('span:last-child')!.className).not.toContain('sr-only');
    }
  });

  it('drops the labels on a click, keeps the names and the focus, and stores the choice', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/kalender' });
    await flush();
    const toggle = railToggle(app.container)!;
    toggle.focus();
    await click(toggle);

    expect(railToggle(app.container)).toBe(toggle);
    expect(document.activeElement).toBe(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(toggle.getAttribute('aria-label')).toBe('Beschriftung der Seitenleiste');
    expect(tooltipOf(toggle)).toBe('Beschriftung einblenden');
    expect(classes(app.container.querySelector('nav'))).toContain('medium:w-20');
    expect(classes(app.container.querySelector('nav'))).not.toContain('medium:w-24');
    expect(classes(app.container.querySelector('main'))).toContain('medium:pl-26');
    expect(classes(app.container.querySelector('main'))).not.toContain('medium:pl-30');

    const links = navLinks(app.container);
    expect(links.map((a) => a.textContent)).toEqual(['Schreibtisch', 'Kalender', 'Postfach', 'Benachrichtigungen']);
    for (const a of links) {
      expect(tooltipOf(a)).toBe(a.textContent);
      // Hidden on the rail only, for screen readers; the bar below 600px keeps it.
      expect(classes(a.querySelector('span:last-child'))).toContain('medium:sr-only');
      expect(classes(a.querySelector('span:last-child'))).not.toContain('sr-only');
    }
    expect(links.filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.textContent)).toEqual(['Kalender']);
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!)).toMatchObject({ rail: 'icons' });

    await click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(navLinks(app.container).every((a) => tooltipOf(a) === null)).toBe(true);
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!)).toMatchObject({ rail: 'labels' });
  });

  it('keeps toggle and profile menu in step', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/' });
    await flush();
    await click(settingsButton(app.container));
    const toggle = railToggle(app.container)!;
    expect(railRadio(app.container, 'labels')!.checked).toBe(true);
    expect(railRadio(app.container, 'labels')!.closest('label')!.textContent).toBe('Mit Beschriftung');
    expect(railRadio(app.container, 'icons')!.closest('label')!.textContent).toBe('Nur Symbole');
    expect(railRadio(app.container, 'icons')!.closest('fieldset')!.querySelector('legend')!.textContent).toBe('Seitenleiste');

    await click(railRadio(app.container, 'icons'));
    expect(railRadio(app.container, 'icons')!.checked).toBe(true);
    expect(toggle.getAttribute('aria-expanded')).toBe('false');

    await click(toggle);
    expect(railRadio(app.container, 'labels')!.checked).toBe(true);
    expect(railRadio(app.container, 'icons')!.checked).toBe(false);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
  });

  it('keeps the choice after signing out, for the next sign-in on this device', async () => {
    stubApi({ rights: RIGHTS_ADMIN, routes: { 'POST /api/v1/auth/logout': () => jsonResponse({}) } });
    const app = await renderApp({ path: '/' });
    await flush();
    await click(railToggle(app.container));
    await click(settingsButton(app.container));
    const signOut = [...app.container.querySelectorAll('button')].find((b) => b.textContent === 'Abmelden');
    await click(signOut!);
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Anmelden');
    expect(loadSettings(['de']).rail).toBe('icons');
  });

  it('works the same in the administration, which uses the same component', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung/personen', settings: { scheme: 'system', language: 'de', rail: 'icons' } });
    await flush();
    expect(app.container.querySelector('nav')!.getAttribute('aria-label')).toBe('Navigation der Verwaltung');
    const toggle = railToggle(app.container)!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(classes(app.container.querySelector('nav'))).toContain('medium:w-20');
    const links = navLinks(app.container);
    expect(links.map(tooltipOf)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach', 'Verein', 'Funktionen']);
    expect(links.find((a) => a.getAttribute('aria-current') === 'page')?.textContent).toBe('Personen');

    await click(toggle);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(classes(app.container.querySelector('nav'))).toContain('medium:w-24');
  });

  it('leaves the bar below 600px as it is, even with icons only stored', async () => {
    stubApi({ rights: RIGHTS_ADMIN });
    const app = await renderApp({ path: '/verwaltung', settings: { scheme: 'system', language: 'de', rail: 'icons' } });
    await flush();
    expect(barLabels(app.container)).toEqual(['Übersicht', 'Personen', 'Struktur', 'Postfach']);
    expect(more(app.container)!.textContent).toBe('Mehr');
    expect(classes(railToggle(app.container))).toContain('max-medium:hidden');
    await click(settingsButton(app.container));
    expect(classes(railRadio(app.container, 'icons')!.closest('fieldset'))).toContain('max-medium:hidden');
  });
});

const versionBlock = (c: HTMLElement) => c.querySelector<HTMLElement>('nav [data-core-version]');
const healthCalls = (mock: ReturnType<typeof stubApi>) => mock.mock.calls.filter(([input]) => String(input) === '/vos/health').length;
const ICONS = { scheme: 'system', language: 'de', rail: 'icons' } as const;

describe('the version of the core in the rail', () => {
  it('shows "VereinOS <version>" as selectable text above the toggle in the administration', async () => {
    stubApi({ health: { status: 'ok', version: '2026.12.6' } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    const block = versionBlock(app.container)!;
    expect(block.textContent).toBe('VereinOS 2026.12.6');
    expect(classes(block)).toEqual(expect.arrayContaining(['max-medium:hidden', 'medium:mt-auto', 'min-h-12']));
    expect(classes(block.querySelector('p'))).toEqual(expect.arrayContaining(['select-text', '[overflow-wrap:anywhere]', 'text-label-small']));
    expect(block.nextElementSibling).toBe(railToggle(app.container));
    // The block holds the foot of the rail, not the toggle.
    expect(classes(railToggle(app.container))).not.toContain('medium:mt-auto');
  });

  it('shows an info symbol named "VereinOS <version>" with a label tooltip without labels', async () => {
    stubApi({ health: { status: 'ok', version: '2026.12.6' } });
    const app = await renderApp({ path: '/verwaltung', settings: ICONS });
    await flush();
    const symbol = versionBlock(app.container)!.querySelector<HTMLElement>('[role="img"]')!;
    expect(symbol.getAttribute('aria-label')).toBe('VereinOS 2026.12.6');
    expect(symbol.tabIndex).toBe(0);
    expect(symbol.hasAttribute('title')).toBe(false);
    expect(symbol.querySelector('svg')!.getAttribute('aria-hidden')).toBe('true');
    expect(tooltipOf(symbol)).toBe('VereinOS 2026.12.6');
    expect(versionBlock(app.container)!.querySelector('p')).toBeNull();
  });

  it('shows a development version as it is', async () => {
    stubApi({ health: { status: 'ok', version: 'dev+abc1234.dirty' } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(versionBlock(app.container)!.textContent).toBe('VereinOS dev+abc1234.dirty');
  });

  it('shows nothing in the members area and does not ask for it there', async () => {
    const mock = stubApi();
    const app = await renderApp({ path: '/kalender' });
    await flush();
    expect(versionBlock(app.container)).toBeNull();
    expect(healthCalls(mock)).toBe(0);
    expect(classes(railToggle(app.container))).toContain('medium:mt-auto');
  });

  it('keeps the block empty while loading and leaves it out after an error', async () => {
    let answer!: (r: Response) => void;
    stubApi({ routes: { 'GET /vos/health': () => new Promise<Response>((resolve) => (answer = resolve)) } });
    const app = await renderApp({ path: '/verwaltung' });
    await flush();
    expect(versionBlock(app.container)!.textContent).toBe('');
    expect(classes(versionBlock(app.container))).toContain('min-h-12');
    await act(async () => answer(jsonResponse({ error: 'down' }, 503)));
    await flush();
    expect(versionBlock(app.container)).toBeNull();
    expect(app.container.querySelector('nav')!.textContent).not.toContain('VereinOS');
    // The toggle stays at the foot of the rail.
    expect(railToggle(app.container)!.previousElementSibling!.className).toContain('medium:mt-auto');
  });
});
