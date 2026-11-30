import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, field, renderApp, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_MANAGE, RIGHT_READ, type DepartmentReport, type ReportSums } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');

const sums = (s: Partial<ReportSums>): ReportSums => ({
  members: 0,
  charged_cents: 0,
  received_cents: 0,
  returned_cents: 0,
  returned_count: 0,
  refunded_cents: 0,
  offset_cents: 0,
  paid_cents: 0,
  open_cents: 0,
  credit_cents: 0,
  ...s,
});

const REPORT: DepartmentReport = {
  within: '2026',
  departments: [
    {
      department_id: 'dep-haupt',
      department_name: 'Hauptverein',
      rows: [
        { kind: 'fee', fee_type_id: 'ft-erw', fee_type_name: 'Erwachsene', ...sums({ members: 12, charged_cents: 144000, received_cents: 120000, returned_cents: 12000, returned_count: 1, paid_cents: 108000, open_cents: 36000 }) },
        { kind: 'bank_fees', fee_type_id: null, fee_type_name: null, ...sums({ members: 1, charged_cents: 350, open_cents: 350 }) },
      ],
      total: sums({ members: 12, charged_cents: 144350, received_cents: 120000, returned_cents: 12000, returned_count: 1, paid_cents: 108000, open_cents: 36350 }),
    },
    {
      department_id: 'a1b2c3d4-0000-4000-8000-000000000000',
      department_name: null,
      rows: [{ kind: 'fee', fee_type_id: 'e02d6a10-1234', fee_type_name: null, ...sums({ members: 2, charged_cents: 4000, received_cents: 5000, paid_cents: 5000, credit_cents: 1000 }) }],
      total: sums({ members: 2, charged_cents: 4000, received_cents: 5000, paid_cents: 5000, credit_cents: 1000 }),
    },
  ],
  total: sums({ members: 13, charged_cents: 148350, received_cents: 125000, returned_cents: 12000, returned_count: 1, paid_cents: 113000, open_cents: 36350, credit_cents: 1000 }),
};

function reader(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ];
  server.departmentReport = structuredClone(REPORT);
  return server;
}

const reports = (server: FakeServer) => server.callsTo('GET', /^\/api\/department-report\?/).map((c) => c.path);

describe('report page', () => {
  for (const wide of [false, true]) {
    it(`shows each department with its fee types, sum and the grand total (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = reader();
      const app = await renderApp({ path: '/report?period=2026' });
      await until(() => app.text().includes('Hauptverein'));
      const text = plain(app.text());
      expect(app.container.querySelector('h1')?.textContent).toBe('Abrechnung je Abteilung');
      expect(reports(server)).toEqual(['/api/department-report?within=2026']);
      for (const want of [
        '2026: 2 Abteilungen',
        'Erwachsene',
        'Rücklastschriftgebühren',
        '1.440,00 €',
        '120,00 € (1)',
        '363,50 €',
        'Unbekannte Abteilung (a1b2c3d4)',
        'Unbekannte Beitragsart (e02d6a10)',
        'Gesamt',
        '1.483,50 €',
        'in der Gesamtzahl aber nur einmal',
      ]) {
        expect(text, want).toContain(want);
      }
      // The department with two members gets the hint; Hauptverein gets it for its bank fees of one member, marked in that row.
      const notes = [...app.container.querySelectorAll('[role="note"]')].map((n) => plain(n.textContent ?? ''));
      expect(notes).toEqual([
        'Wenige Mitglieder in markierten Zeilen: Deren Summen lassen auf einzelne Personen schließen, vor Weitergabe prüfen. Vor der Weitergabe',
        'Wenige Mitglieder: Summen lassen auf einzelne Personen schließen, vor Weitergabe prüfen. Vor der Weitergabe',
      ]);
      for (const n of app.container.querySelectorAll('[role="note"]')) {
        expect(n.querySelector('a')?.getAttribute('href')).toBe('https://verein.example/hilfe/beitraege-abrechnung#weitergabe');
      }
      expect(text).not.toContain('nur, wenn du ein Jahr wählst');
      expect(text).toContain('Es zählen die Beiträge für diesen Zeitraum, egal wann das Geld eingegangen ist');
      expect(text).toContain('Soll: was fällig ist. Ist: was bezahlt wurde. Offen: was noch fehlt. Guthaben: was zu viel gezahlt wurde.');
      expect(app.container.querySelector('a[href="https://verein.example/hilfe/beitraege-abrechnung#abrechnung"]')).not.toBeNull();
      expect(app.container.querySelector('a[href="https://verein.example/hilfe/beitraege-abrechnung#spalten"]')?.textContent).toBe('Was die Spalten bedeuten');
      if (wide) {
        expect(app.container.querySelectorAll('table')).toHaveLength(2);
        expect([...app.container.querySelectorAll('table')[0]!.querySelectorAll('th[scope="col"]')].map((th) => th.textContent)).toEqual([
          'Beitragsart',
          'Mitglieder',
          'Soll',
          'Eingänge',
          'Rücklastschriften',
          'Erstattungen',
          'Verrechnungen',
          'Ist',
          'Offen',
          'Guthaben',
        ]);
        expect([...app.container.querySelectorAll('tfoot th[scope="row"]')].map((th) => th.textContent)).toEqual(['Summe', 'Summe']);
        // Only the small row of the larger department is marked; in the small one the hint above says it.
        expect([...app.container.querySelectorAll('tbody th[scope="row"]')].map((th) => th.textContent)).toEqual([
          'Erwachsene',
          'RücklastschriftgebührenWenige Mitglieder',
          'Unbekannte Beitragsart (e02d6a10)',
        ]);
      } else {
        expect(app.container.querySelector('table')).toBeNull();
        // One fee type: one card, no sum repeating it.
        expect([...app.container.querySelectorAll('h3')].map((h) => h.textContent)).toEqual([
          'Beitragsart: Erwachsene',
          'RücklastschriftgebührenWenige Mitglieder',
          'Summe',
          'Beitragsart: Unbekannte Beitragsart (e02d6a10)',
        ]);
        // Amounts of zero are left out of a card, charged, paid and open stay.
        const cardTerms = (h: Element) => [...h.parentElement!.querySelectorAll('dt')].map((dt) => dt.textContent);
        const [, fees, , unknown] = [...app.container.querySelectorAll('h3')];
        expect(cardTerms(fees!)).toEqual(['Mitglieder', 'Soll', 'Ist', 'Offen']);
        expect(cardTerms(unknown!)).toEqual(['Mitglieder', 'Soll', 'Eingänge', 'Ist', 'Offen', 'Guthaben']);
        // The grand total shows every amount.
        const total = app.container.querySelector('[aria-labelledby="report-total"]')!;
        expect(total.querySelectorAll('dt')).toHaveLength(9);
      }
    });
  }

  it('asks for the period chosen and says why bank fees are missing below a year', async () => {
    const server = reader();
    const app = await renderApp({ path: '/report?period=2026' });
    await until(() => app.text().includes('Hauptverein'));
    await type(field<HTMLSelectElement>(app.container, 'Zeitraum'), 'QUARTER');
    await until(() => reports(server).includes('/api/department-report?within=2026-Q1'));
    await type(field<HTMLSelectElement>(app.container, 'Quartal'), '3');
    await until(() => reports(server).includes('/api/department-report?within=2026-Q3'));
    expect(app.path()).toBe('/report?period=2026-Q3');
    expect(app.text()).toContain('Rücklastschriftgebühren gehören zum ganzen Jahr: Sie erscheinen nur, wenn du ein Jahr wählst.');
  });

  it('without a period takes the current year', async () => {
    const server = reader();
    await renderApp({ path: '/report' });
    await until(() => reports(server).length === 1);
    expect(reports(server)).toEqual([`/api/department-report?within=${new Date().getFullYear()}`]);
  });

  it('an empty period says so, with the way to the charge run only to manage', async () => {
    const server = reader();
    server.departmentReport = { within: '', departments: [], total: sums({}) };
    const app = await renderApp({ path: '/report?period=2030' });
    await until(() => app.text().includes('Für 2030 gibt es keine Sollposten.'));
    expect(app.container.querySelector('a[href="/charge-run?period=2030"]')).toBeNull();

    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    const manager = await renderApp({ path: '/report?period=2030' });
    await until(() => manager.text().includes('Für 2030 gibt es keine Sollposten.'));
    expect(manager.container.querySelector('a[href="/charge-run?period=2030"]')?.textContent).toBe('Sollstellung');
  });

  it('a failed load shows the error and loads again', async () => {
    const server = reader();
    server.failNext('GET', /^\/api\/department-report\?/, 500, 'internal');
    const app = await renderApp({ path: '/report?period=2026' });
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.text()).not.toContain('Hauptverein');
    await click(button(app.container, 'Noch einmal versuchen'));
    await until(() => app.text().includes('Hauptverein'));
  });

  it('is linked from the Sollliste with its period and from the audit page', async () => {
    reader();
    const list = await renderApp({ path: '/?period=2026-H2' });
    await until(() => !!list.container.querySelector('a[href="/report?period=2026-H2"]'));
    const audit = await renderApp({ path: '/audit' });
    await until(() => !!audit.container.querySelector('a[href="/report"]'));
  });

  describe('files', () => {
    let clicked: { href: string; download: string }[];
    let urls: string[];
    let blobs: Blob[];
    let opened: { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void };
    beforeEach(() => {
      clicked = [];
      urls = [];
      blobs = [];
      URL.createObjectURL = vi.fn((b: Blob) => {
        blobs.push(b);
        const u = `blob:https://beitraege.example/${urls.length}`;
        urls.push(u);
        return u;
      });
      URL.revokeObjectURL = vi.fn();
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
        clicked.push({ href: this.href, download: this.download });
      });
      opened = { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() };
      vi.stubGlobal('open', vi.fn(() => opened));
    });
    afterEach(() => vi.restoreAllMocks());

    it('downloads the CSV of the period in the language chosen, once, under the name of the server', async () => {
      const server = reader();
      const app = await renderApp({ path: '/report?period=2026-H1' });
      await until(() => app.text().includes('Hauptverein'));
      await type(field<HTMLSelectElement>(app.container, 'Sprache von CSV und Ausdruck'), 'en');
      const csv = button(app.container, 'CSV herunterladen');
      csv.click();
      csv.click();
      await until(() => clicked.length === 1);
      expect(server.callsTo('GET', /\/api\/department-report\/csv/).map((c) => c.path)).toEqual(['/api/department-report/csv?within=2026-H1&lang=en']);
      expect(clicked[0]!.download).toBe('department-report-2026-H1.csv');
    });

    it('opens the page to print without opener', async () => {
      const server = reader();
      const app = await renderApp({ path: '/report?period=2026' });
      await until(() => app.text().includes('Hauptverein'));
      await click(button(app.container, 'Drucken'));
      await until(() => opened.location.href.startsWith('blob:'));
      expect(window.open).toHaveBeenCalledWith('', '_blank');
      expect(opened.opener).toBeNull();
      expect(server.callsTo('GET', /\/api\/department-report\/print/).map((c) => c.path)).toEqual(['/api/department-report/print?within=2026&lang=de']);
      expect(await blobs[0]!.text()).toContain('report 2026 de');
    });
  });
});
