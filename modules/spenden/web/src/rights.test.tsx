import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { fill, fillReceipts } from './test/data';
import { controls, renderApp, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ, RIGHT_SETUP } from './types';

// Every control that writes something or shows a full address.
const CHANGING = /anlegen|erfassen|ändern|löschen|stornieren|import|übernehmen|speichern|eintragen|anzeigen|vorschau|ausstellen|drucken|widerruf|bestätigen|jahreslauf|nachweis|zweitschrift/i;
const PAGES: [string, string][] = [
  ['/', 'Erika Muster'],
  ['/donors', 'Erika Muster'],
  ['/donor?id=donor-erika', 'Jugendarbeit'],
  ['/donor?id=donor-anna', '50,00'],
  ['/settings', 'Chemnitz-Süd'],
  ['/receipts', '2026-0002'],
  ['/numbers?year=2026', '2026-0002'],
];

/** The names of the buttons and links of the page, outside the menu. */
function names(root: HTMLElement): string[] {
  return [...root.querySelectorAll('button, a')]
    .filter((e) => !e.closest('vos-nav'))
    .flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? ''])
    .map((n) => n.replace(/\s/g, ' '));
}

describe('rights', () => {
  for (const wide of [false, true]) {
    it(`with spenden.lesen alone no page offers a change and the register is never asked (${wide ? 'tables' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      server.rights = [RIGHT_READ];
      fill(server);
      fillReceipts(server);
      server.settings.restore_pending = true;
      server.settings.restored_at = '2026-11-20T10:00:00Z';
      for (const [path, shown] of PAGES) {
        const app = await renderApp({ path });
        await until(() => app.text().includes(shown));
        // The list of numbers is for the audit of the books: printing it only reads.
        const allowed = path.startsWith('/numbers') ? ['Drucken'] : [];
        expect([...new Set([...controls(app.container), ...names(app.container)].filter((c) => CHANGING.test(c)))], path).toEqual(allowed);
        expect(app.container.querySelectorAll('input[type="checkbox"], input[type="file"], dialog[open]'), path).toHaveLength(0);
        expect(app.container.querySelectorAll('input:not([type="search"]):not([readonly]):not([type="radio"])'), path).toHaveLength(0);
      }
      const settings = await renderApp({ path: '/settings' });
      await until(() => settings.text().includes('Chemnitz-Süd'));
      expect([...settings.container.querySelectorAll<HTMLInputElement>('input[type="radio"]')].every((r) => r.disabled)).toBe(true);
      // Members appear as "Mitglied": the names need spenden.verwalten.
      const list = await renderApp({ path: '/donors' });
      await until(() => list.text().includes('Erika Muster'));
      expect(list.text()).toContain('Mitglied');
      expect(list.text()).not.toContain('Anna Ahorn');
      expect(server.callsTo('GET', '/api/members')).toEqual([]);
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
    });
  }

  it('with spenden.lesen alone the import is no access and not in the menu', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/import' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect([...app.container.querySelectorAll('vos-nav a')].map((a) => a.textContent)).toEqual(['Zuwendungen', 'Spender', 'Bestätigungen', 'Einstellungen']);
  });

  it('each further right shows exactly its buttons', async () => {
    const issue = (day: string, amount: string) => [`Bestätigung ausstellen für die Zuwendung vom ${day} über ${amount} €`];
    const prove = (day: string, amount: string) => [`Vereinfachter Nachweis für die Zuwendung vom ${day} über ${amount} €`];
    const want: { right: string; pages: Record<string, string[]> }[] = [
      {
        right: RIGHT_MANAGE,
        pages: {
          // 01.05.2026 is in 2026-0001: no cancellation.
          '/': [
            'Stornieren',
            'Zuwendung erfassen',
            'Zuwendung vom 01.02.2026 über 50,00 € stornieren',
            'Zuwendung vom 01.06.2026 über 20,00 € stornieren',
            'Zuwendung vom 15.03.2026 über 120,00 € stornieren',
          ],
          '/donors': ['Spender anlegen'],
          '/donor?id=donor-erika': ['Stornieren', 'Zuwendung erfassen', 'Zuwendung vom 15.03.2026 über 120,00 € stornieren', 'Ändern'],
          '/receipts': [],
          '/settings': [],
        },
      },
      {
        right: RIGHT_CONFIRM,
        pages: {
          '/': [
            'Bestätigung ausstellen',
            ...issue('01.02.2026', '50,00'),
            ...issue('01.06.2026', '20,00'),
            ...issue('15.03.2026', '120,00'),
            'Vereinfachter Nachweis',
            ...prove('01.02.2026', '50,00'),
            ...prove('01.06.2026', '20,00'),
          ],
          '/donors': [],
          '/donor?id=donor-erika': [
            'Anschrift anzeigen',
            'Bestätigung ausstellen',
            ...issue('15.03.2026', '120,00'),
            'Drucken',
            'Drucken: Nr. 2026-0001',
            'Widerrufen: Nr. 2026-0001',
            'Sammelbestätigung ausstellen',
            'Widerrufen',
          ],
          '/donor?id=donor-anna': [
            'Bestätigung ausstellen',
            ...issue('01.02.2026', '50,00'),
            ...issue('01.06.2026', '20,00'),
            'Vereinfachter Nachweis',
            ...prove('01.02.2026', '50,00'),
            ...prove('01.06.2026', '20,00'),
            'Ersatz ausstellen',
            'Ersatz ausstellen für Nr. 2026-0002',
            'Sammelbestätigung ausstellen',
          ],
          '/receipts': ['Jahreslauf', 'Auswahl drucken', 'Drucken', 'Ersatz ausstellen', 'Ersatz ausstellen für Nr. 2026-0002', 'Drucken: Nr. 2026-0001', 'Widerrufen: Nr. 2026-0001', 'Widerrufen'],
          '/settings': [],
        },
      },
      {
        right: RIGHT_SETUP,
        pages: {
          '/': [],
          '/donors': [],
          '/donor?id=donor-erika': [],
          '/receipts': [],
          '/settings': ['Bescheid eintragen', 'Freistellungsbescheid vom 01.03.2025 löschen', 'Löschen', 'Speichern'],
        },
      },
    ];
    for (const { right, pages } of want) {
      const server = new FakeServer();
      server.rights = [RIGHT_READ, right];
      fill(server);
      fillReceipts(server);
      for (const [path, buttons] of Object.entries(pages)) {
        const app = await renderApp({ path });
        await until(() => app.text().includes(path === '/settings' ? 'Chemnitz-Süd' : path === '/receipts' ? '2026-0002' : 'Erika') || app.text().includes('50,00'));
        await until(() => buttons.every((b) => names(app.container).includes(b)));
        const changing = [...new Set(names(app.container).filter((c) => CHANGING.test(c)))].sort();
        expect(changing, `${right} ${path}`).toEqual([...buttons].sort());
      }
      if (right !== RIGHT_MANAGE) expect(server.callsTo('GET', '/api/members'), right).toEqual([]);
    }
  });

  it.each([
    [RIGHT_READ, false],
    [RIGHT_MANAGE, false],
    [RIGHT_CONFIRM, false],
    [RIGHT_SETUP, true],
  ])('with %s the setup wizard is in the menu, on /settings and at /setup: %s', async (right, shown) => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, right];
    fill(server);
    const settings = await renderApp({ path: '/settings' });
    await until(() => settings.text().includes('Chemnitz-Süd'));
    expect([...settings.container.querySelectorAll('vos-nav a')].some((a) => a.textContent === 'Einrichtung')).toBe(shown);
    expect(names(settings.container).includes('Einrichtungs-Assistent')).toBe(shown);
    const page = await renderApp({ path: '/setup' });
    if (shown) {
      await until(() => page.container.querySelector('h1')?.textContent === 'Vereinsdaten');
    } else {
      await until(() => page.text().includes('Kein Zugriff'));
      expect(page.text()).toContain('nur mit dem Recht „Spenden einrichten“');
      expect(server.callsTo('GET', '/api/setup')).toEqual([]);
    }
  });

  it('without spenden.lesen there is "Kein Zugriff" and nothing else is loaded', async () => {
    const server = new FakeServer();
    server.rights = [];
    for (const path of ['/', '/donors', '/donor?id=x', '/import', '/receipts', '/run', '/numbers', '/settings', '/setup']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Kein Zugriff'));
      expect(app.container.querySelector('vos-nav')).toBeNull();
    }
    expect(server.calls.map((c) => c.path).filter((p) => p !== '/api/me')).toEqual([]);
  });
});
