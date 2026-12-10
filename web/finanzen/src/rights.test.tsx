import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { controls, renderApp, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_BOOK, RIGHT_CLOSE, RIGHT_READ, RIGHT_SETUP } from './types';

// Every control that writes something.
const CHANGING = /buchen|storn|entwurf|fortsetzen|verwerfen|bestätigen|speichern|anlegen|ändern|eröffnen|einrichten|vorlage|aktivieren|anfangsbestand/i;

/** The names of the buttons and links of the page, outside the menu. */
function names(root: HTMLElement): string[] {
  return [...root.querySelectorAll('button, a')]
    .filter((e) => !e.closest('vos-nav'))
    .flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? ''])
    .filter(Boolean);
}

const menu = (root: HTMLElement) => [...root.querySelectorAll('vos-nav a')].map((a) => a.textContent);

/** A cash book with an entry, a draft and a restore to confirm. */
function setUp(rights: string[]) {
  const server = new FakeServer();
  server.rights = rights;
  server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
  server.addDraft({ payload: { kind: 'IN', account_id: 'acc-bank', text: 'Entwurf A' } });
  server.lock();
  return server;
}

describe('rights', () => {
  for (const wide of [false, true]) {
    it(`with finanzen.lesen alone: no booking, reversal, drafts or confirmation (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = setUp([RIGHT_READ]);
      const app = await renderApp();
      await until(() => app.text().includes('Beitrag'));
      expect([...new Set([...controls(app.container), ...names(app.container)].filter((c) => CHANGING.test(c)))]).toEqual([]);
      expect(app.text()).not.toContain('Entwurf A');
      expect(app.text()).toContain('Bestätigen darf, wer das Recht');
      expect(server.callsTo('GET', /^\/api\/drafts/)).toEqual([]);
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
      expect(menu(app.container)).toEqual(['Kassenbuch', 'Übersicht', 'Eingangskorb']);
      const book = await renderApp({ path: '/book' });
      await until(() => book.text().includes('Kein Zugriff'));
      expect(book.container.querySelector('form')).toBeNull();
      expect(server.callsTo('GET', /^\/api\/drafts/)).toEqual([]);
    });
  }

  it('without finanzen.lesen: no access', async () => {
    const server = new FakeServer();
    server.rights = [];
    const app = await renderApp();
    await until(() => app.text().includes('Kein Zugriff'));
    expect(app.container.querySelector('vos-nav')).toBeNull();
  });

  it('finanzen.buchen and finanzen.abschliessen show exactly their buttons', async () => {
    const want: { rights: string[]; has: string[]; hasNot: string[]; menu: string[] }[] = [
      {
        rights: [RIGHT_READ, RIGHT_BOOK],
        has: ['Buchen', 'Stornieren', 'Fortsetzen', 'Verwerfen'],
        hasNot: ['Nächste Belegnummern bestätigen'],
        menu: ['Kassenbuch', 'Buchen', 'Übersicht', 'Eingangskorb'],
      },
      {
        rights: [RIGHT_READ, RIGHT_CLOSE],
        has: ['Nächste Belegnummern bestätigen'],
        hasNot: ['Buchen', 'Stornieren', 'Fortsetzen', 'Verwerfen'],
        menu: ['Kassenbuch', 'Übersicht', 'Eingangskorb'],
      },
    ];
    for (const w of want) {
      setUp(w.rights);
      const app = await renderApp();
      await until(() => app.text().includes('Beitrag'));
      const shown = controls(app.container);
      for (const c of w.has) expect(shown, `${w.rights} ${c}`).toContain(c);
      for (const c of w.hasNot) expect(shown, `${w.rights} ${c}`).not.toContain(c);
      expect(menu(app.container)).toEqual(w.menu);
    }
  });

  it('finanzen.einrichten: the menu entry, the three pages and the wizard, nothing without it', async () => {
    for (const rights of [[RIGHT_READ], [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE]]) {
      const server = setUp(rights);
      for (const path of ['/settings', '/accounts', '/categories', '/setup', '/setup?step=4']) {
        const app = await renderApp({ path });
        await until(() => app.text().includes('Kein Zugriff'));
        expect(app.text(), path).toContain('Einrichten darf nur, wer das Recht „Kasse einrichten“ hat.');
        expect(menu(app.container)).not.toContain('Einrichten');
        expect(app.container.querySelector('main form, dialog')).toBeNull();
      }
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
      expect(server.callsTo('GET', '/api/departments')).toEqual([]);
      expect(server.callsTo('GET', '/api/setup')).toEqual([]);
    }
    const server = setUp([RIGHT_READ, RIGHT_SETUP]);
    server.restore = { ...server.restore, locked: false };
    server.settings.restore_pending = false;
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag'));
    expect(menu(app.container)).toEqual(['Kassenbuch', 'Übersicht', 'Eingangskorb', 'Einrichten']);
    for (const [path, title] of [
      ['/settings', 'Funktion für Benachrichtigungen'],
      ['/accounts', 'Konto anlegen'],
      ['/categories', 'Kostenstelle anlegen'],
      ['/setup', 'Schritt 4 von 5'],
      ['/setup?step=4', 'Funktion für Benachrichtigungen'],
    ] as const) {
      const page = await renderApp({ path });
      await until(() => page.text().includes(title));
      expect(page.text()).not.toContain('Kein Zugriff');
    }
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });

  // The ways into the wizard: the button on /settings and the link of the empty cash book, only with finanzen.einrichten.
  it.each([
    ['with finanzen.einrichten', [RIGHT_READ, RIGHT_SETUP], true],
    ['with finanzen.lesen alone', [RIGHT_READ], false],
    ['with buchen and abschliessen', [RIGHT_READ, RIGHT_BOOK, RIGHT_CLOSE], false],
  ] as const)('the ways into the wizard %s', async (_, rights, may) => {
    const server = new FakeServer();
    server.rights = [...rights];
    server.years = [];
    const ledger = await renderApp();
    await until(() => ledger.text().includes('Die Kasse ist noch nicht eingerichtet'));
    const link = ledger.container.querySelector('a[href="/setup"]');
    expect(link === null, 'ledger').toBe(!may);
    const settings = await renderApp({ path: '/settings' });
    await until(() => settings.text().includes(may ? 'Funktion für Benachrichtigungen' : 'Kein Zugriff'));
    const button = [...settings.container.querySelectorAll('main a')].find((a) => a.textContent === 'Einrichtungs-Assistent');
    expect(button?.getAttribute('href') ?? null, 'settings').toBe(may ? '/setup' : null);
  });
});
