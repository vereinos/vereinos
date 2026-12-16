import { describe, expect, it } from 'vitest';
import { cash, FakeServer } from './test/fake-server';
import { button, click, field, plain, queryButton, renderApp, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_SETUP } from './types';

const entriesCalls = (s: FakeServer) => s.callsTo('GET', /^\/api\/entries\?/).map((c) => Object.fromEntries(new URL(c.path, 'https://x').searchParams));

describe('cash book', () => {
  it('loads the entries of the chosen account and year', async () => {
    const server = new FakeServer();
    server.addEntry({ account_id: 'acc-bank', text: 'Beitrag Januar' });
    server.addEntry({ account_id: 'acc-cash', text: 'Kaffee', kind: 'OUT' });
    server.addEntry({ account_id: 'acc-bank', booked_on: '2025-05-01', text: 'Altes Jahr' });
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag Januar'));
    expect(entriesCalls(server).at(-1)).toEqual({ account_id: 'acc-bank', year: '2026' });
    expect(plain(app.text())).toContain('Anfangsbestand am 1.1.2026: 1.000,00 €');
    await click(button(app.container, 'B1 · Barkasse'));
    await until(() => app.text().includes('Kaffee'));
    expect(entriesCalls(server).at(-1)).toEqual({ account_id: 'acc-cash', year: '2026' });
    expect(app.path()).toBe('/?account=acc-cash&year=2026');
    await click(button(app.container, 'K1 · Girokonto'));
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
    await until(() => app.text().includes('Altes Jahr'));
    expect(entriesCalls(server).at(-1)).toEqual({ account_id: 'acc-bank', year: '2025' });
    expect(app.text()).not.toContain('Beitrag Januar');
  });

  it('defaults to the year of today, else the newest', async () => {
    const server = new FakeServer();
    server.today = '2027-02-01';
    const app = await renderApp();
    await until(() => entriesCalls(server).length > 0);
    expect(entriesCalls(server)[0]).toEqual({ account_id: 'acc-bank', year: '2026' });
    expect(field<HTMLSelectElement>(app.container, 'Jahr').value).toBe('2026');
  });

  it('"Weitere laden" sends the last number as after and goes at more=false', async () => {
    const server = new FakeServer();
    server.pageSize = 2;
    for (let i = 1; i <= 5; i++) server.addEntry({ account_id: 'acc-bank', text: `Beleg ${i}` });
    const app = await renderApp();
    await until(() => app.text().includes('Beleg 2'));
    expect(app.text()).not.toContain('Beleg 3');
    await click(button(app.container, 'Weitere laden'));
    await until(() => app.text().includes('Beleg 4'));
    expect(entriesCalls(server).at(-1)).toEqual({ account_id: 'acc-bank', year: '2026', after: '2' });
    await click(button(app.container, 'Weitere laden'));
    await until(() => app.text().includes('Beleg 5'));
    expect(entriesCalls(server).at(-1)).toEqual({ account_id: 'acc-bank', year: '2026', after: '4' });
    expect(queryButton(app.container, 'Weitere laden')).toBeUndefined();
  });

  for (const wide of [false, true]) {
    it(`shows kinds, lines and marks (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      server.accounts[0]!.opening_cents = null;
      const late = server.addEntry({ account_id: 'acc-bank', text: 'Spät', late: true, source: 'IMPORT' });
      const orig = server.addEntry({
        account_id: 'acc-bank',
        kind: 'OUT',
        amount_cents: 3000,
        text: 'Miete und Fest',
        lines: [
          { line_no: 1, area: 'ZB', category_id: 'cat-rent', cost_center_id: null, amount_cents: 2000 },
          { line_no: 2, area: 'WGB', category_id: 'cat-misc', cost_center_id: 'cc-fest', amount_cents: 1000 },
        ],
      });
      const rev = server.addEntry({ account_id: 'acc-bank', kind: 'IN', amount_cents: 3000, text: 'Falsch', reverses_id: orig.id, lines: orig.lines });
      orig.reversed_by_id = rev.id;
      server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_OUT', amount_cents: 500, text: 'In die Kasse', transfer_pair_id: 'p', lines: [] });
      const app = await renderApp();
      await until(() => app.text().includes('In die Kasse'));
      const text = plain(app.text());
      expect(text).toContain('Anfangsbestand am 1.1.2026: nicht gesetzt');
      expect(text).toContain(late.doc_no);
      expect(text).toContain('Nachbuchung');
      expect(text).toContain('Import');
      expect(text).toContain('storniert');
      expect(text).toContain(`Storno von ${orig.doc_no}`);
      expect(text).toContain('Umbuchung hinaus');
      expect(text).toContain('Ausgabe');
      expect(text).toContain('-30,00 €');
      expect(text).toContain('Zweckbetrieb · Hallenmiete · 20,00 €');
      expect(text).toContain('wirtschaftlicher Geschäftsbetrieb · Sonstiges · Sommerfest · 10,00 €');
      expect(text).toContain('von Hand');
      // Neither the reversal nor the reversed entry can be reversed again.
      const reverse = [...app.container.querySelectorAll('button[aria-label$="stornieren"]')].map((b) => b.getAttribute('aria-label'));
      expect(reverse).toEqual([`Buchung ${late.doc_no} stornieren`, 'Buchung K1-2026-0004 stornieren']);
      expect(app.container.querySelector(wide ? 'table' : 'ul li')).not.toBeNull();
    });
  }

  it('shows categories in the language of the page', async () => {
    const server = new FakeServer();
    server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    const app = await renderApp({ language: 'en' });
    await until(() => app.text().includes('Beitrag'));
    expect(app.text()).toContain('non-profit area · Membership fees');
  });

  it('without a year the cash is not set up', async () => {
    const server = new FakeServer();
    server.years = [];
    const app = await renderApp();
    await until(() => app.text().includes('Die Kasse ist noch nicht eingerichtet'));
    expect(entriesCalls(server)).toEqual([]);
    expect(queryButton(app.container, 'Buchen')).toBeUndefined();
    expect(app.text()).toContain('Bevor gebucht werden kann, braucht die Kasse ein Geschäftsjahr und mindestens ein aktives Konto.');
    expect(app.text()).toContain('erst das Jahr, dann die Konten');
    expect(button(app.container, 'Wie wird die Kasse eingerichtet?').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen#einrichten');
  });

  // Without finanzen.einrichten the hint names who does it; with it a link leads there. Never "folgt".
  for (const may of [false, true]) {
    it(`the empty cash book ${may ? 'links the setup' : 'names who sets up'}`, async () => {
      const server = new FakeServer();
      server.years = [];
      if (may) server.rights = [...server.rights, RIGHT_SETUP];
      const app = await renderApp();
      await until(() => app.text().includes('Die Kasse ist noch nicht eingerichtet'));
      const link = queryButton(app.container, 'Kasse einrichten');
      expect(app.text()).not.toMatch(/folgt/);
      if (may) {
        expect(link?.getAttribute('href')).toBe('/setup');
        expect(app.text()).not.toContain('Frag die Administration deines Vereins oder die Kasse.');
        await click(link);
        await until(() => app.path() === '/setup');
      } else {
        expect(link).toBeUndefined();
        expect(app.text()).toContain('Frag die Administration deines Vereins oder die Kasse.');
      }
    });
  }

  it('without an active account the cash is not set up', async () => {
    const server = new FakeServer();
    server.accounts = [cash({ active: false })];
    const app = await renderApp();
    await until(() => app.text().includes('Die Kasse ist noch nicht eingerichtet'));
    expect(entriesCalls(server)).toEqual([]);
    expect(queryButton(app.container, 'Buchen')).toBeUndefined();
  });

  it('links its help section', async () => {
    new FakeServer();
    const app = await renderApp();
    await until(() => app.text().includes('Kassenbuch'));
    expect(button(app.container, 'Hilfe').getAttribute('href')).toBe('https://verein.example/hilfe/finanzen#kassenbuch');
  });
});

/** The values of "Bestand danach" in order: the column of the table, or the line of each card. */
function balancesShown(root: HTMLElement, wide: boolean): string[] {
  if (wide) {
    const col = [...root.querySelectorAll('thead th')].findIndex((th) => th.textContent?.startsWith('Bestand danach'));
    return [...root.querySelectorAll('tbody tr')].map((tr) => plain(tr.children[col]!.textContent ?? ''));
  }
  return [...root.querySelectorAll('ul > li')]
    .map((li) => [...li.querySelectorAll('div')].find((d) => d.firstElementChild?.textContent?.startsWith('Bestand danach')))
    .filter((d) => d !== undefined)
    .map((d) => plain(d.lastElementChild!.textContent ?? ''));
}

describe('balance in the cash book', () => {
  for (const wide of [false, true]) {
    for (const tc of [
      { name: 'every kind and a reversal', opening: 100000 as number | null, want: ['1.100,00 €', '1.050,00 €', '1.075,00 €', '1.065,00 €', '1.070,00 €', '1.120,00 €', '1.170,00 €'] },
      { name: 'without an opening balance from 0', opening: null, want: ['100,00 €', '50,00 €', '75,00 €', '65,00 €', '70,00 €', '120,00 €', '170,00 €'] },
    ]) {
      it(`${tc.name}, over two pages (${wide ? 'table' : 'cards'}), ends at the closing balance`, async () => {
        setWide(wide);
        const server = new FakeServer();
        server.pageSize = 4;
        server.accounts[0]!.opening_cents = tc.opening;
        server.addEntry({ account_id: 'acc-bank', kind: 'IN', amount_cents: 10000, text: 'Beitrag' });
        const out = server.addEntry({ account_id: 'acc-bank', kind: 'OUT', amount_cents: 5000, text: 'Miete' });
        server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_IN', amount_cents: 2500, text: 'Aus der Kasse', lines: [] });
        server.addEntry({ account_id: 'acc-bank', kind: 'TRANSFER_OUT', amount_cents: 1000, text: 'In die Kasse', lines: [] });
        server.addEntry({ account_id: 'acc-bank', kind: 'TAKINGS', amount_cents: 500, text: 'Losung' });
        const rev = server.addEntry({ account_id: 'acc-bank', kind: 'IN', amount_cents: 5000, text: 'Storno Miete', reverses_id: out.id, lines: out.lines });
        out.reversed_by_id = rev.id;
        // A later number with an earlier day: the running balance follows the number.
        server.addEntry({ account_id: 'acc-bank', kind: 'IN', amount_cents: 5000, text: 'Nachtrag', booked_on: '2026-01-02' });
        const app = await renderApp();
        await until(() => app.text().includes('Beitrag'));
        expect(balancesShown(app.container, wide)).toEqual(tc.want.slice(0, 4));
        const note = app.container.querySelector('#balance-note');
        expect(note?.textContent).toContain('in der Reihenfolge der Belegnummern');
        // The help sits at the column (table) or at the line of every card, too.
        const helps = [...app.container.querySelectorAll(wide ? 'thead a' : 'ul > li a')];
        expect(helps.length).toBe(wide ? 1 : 4);
        for (const a of helps) {
          expect(a.getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-auswertung#bestand');
          expect(a.textContent).toBe('Wie wird der Bestand gerechnet?');
        }
        expect(note?.textContent?.includes('rechnet ab 0,00 €')).toBe(tc.opening === null);
        expect(app.container.querySelector(wide ? 'table' : 'ul')?.getAttribute('aria-describedby')).toBe('balance-note');
        expect(note?.querySelector('a')?.getAttribute('href')).toBe('https://verein.example/hilfe/finanzen-auswertung#bestand');
        await click(button(app.container, 'Weitere laden'));
        await until(() => app.text().includes('Nachtrag'));
        expect(balancesShown(app.container, wide)).toEqual(tc.want);
        const closing = server.overviewOf(2026).accounts.find((a) => a.id === 'acc-bank')!.closing_cents;
        expect(tc.want.at(-1)).toBe(plain(new Intl.NumberFormat('de', { style: 'currency', currency: 'EUR' }).format(closing / 100)));
        expect(plain(app.text())).toContain(`Endbestand des Jahres über alle Buchungen (Stand 25.11.2026): ${tc.want.at(-1)}`);
      });
    }
  }

  it('without the overview only the closing line is missing', async () => {
    const server = new FakeServer();
    server.addEntry({ account_id: 'acc-bank', text: 'Beitrag' });
    server.failNext('GET', /\/overview$/, 500);
    const app = await renderApp();
    await until(() => app.text().includes('Beitrag'));
    await until(() => server.callsTo('GET', '/api/years/2026/overview').length === 1);
    expect(app.text()).not.toContain('Endbestand');
    expect(app.text()).not.toContain('Laden fehlgeschlagen');
    expect(plain(app.text())).toContain('Anfangsbestand am 1.1.2026: 1.000,00 €');
    expect(balancesShown(app.container, false)).toEqual(['1.010,00 €']);
  });
});
