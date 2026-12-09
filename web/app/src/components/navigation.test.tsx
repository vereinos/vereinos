import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { click, flush, renderApp, RIGHTS_ADMIN, rightsOnly, stubApi } from '@/test/render';
import { ADMIN_DESTINATIONS } from './destinations';
import { BAR_MAX, hiddenInBar } from './navigation';

/** Labels of the destinations the bar below 600px shows (the rest is hidden there by CSS). */
const barLabels = (c: HTMLElement) =>
  [...c.querySelectorAll('nav > ul > li')].filter((li) => !li.classList.contains('max-medium:hidden')).map((li) => li.textContent);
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
