import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, field, renderApp, type, until } from './test/helpers';
import { setWide } from './test/setup';
import { localMidnight } from './lib/format';
import { dispositionName } from './lib/api';
import { RIGHT_READ, type AuditReport } from './types';

const plain = (s: string) => s.replace(/\s/g, ' ');

const REPORT: AuditReport = {
  since: '2026-11-01T09:00:00Z',
  created: 1,
  changed: 3,
  entries: [
    { at: '2026-11-02T10:00:00Z', sub: 'sub-kasse-0123456789', action: 'MANDATE_CHANGED', mandate_id: 'mandate-1', mandate_reference: 'TSV-1', detail: 'CREATED' },
    { at: '2026-11-03T10:00:00Z', sub: 'sub-kasse-0123456789', action: 'MANDATE_CHANGED', mandate_id: 'mandate-9', mandate_reference: null, detail: 'IBAN' },
    { at: '2026-11-04T10:00:00Z', sub: null, action: 'CREDITOR_CHANGED', mandate_id: null, mandate_reference: null, detail: 'CREDITOR' },
    { at: '2026-11-05T10:00:00Z', sub: 'abc', action: 'MANDATE_CHANGED', mandate_id: 'mandate-1', mandate_reference: 'TSV-1', detail: 'SOMETHING_NEW' },
  ],
};

function reader(): FakeServer {
  const server = new FakeServer();
  server.rights = [RIGHT_READ];
  server.auditReport = structuredClone(REPORT);
  return server;
}

const reports = (server: FakeServer) => server.calls.filter((c) => c.path.startsWith('/api/audit-report')).map((c) => c.path);

describe('audit page', () => {
  for (const wide of [false, true]) {
    it(`shows since, count and each change with time, kind, reference and detail (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      reader();
      const app = await renderApp({ path: '/audit' });
      await until(() => app.text().includes('TSV-1'));
      const text = plain(app.text());
      expect(app.container.querySelector('h1')?.textContent).toBe('Kassenprüfung');
      expect(text).toContain('Seit 01.11.2026');
      expect(text).toContain('1 angelegt, 3 geändert');
      for (const want of ['Mandat', 'Gläubiger', 'angelegt', 'IBAN geändert', 'Gläubiger-ID oder Vereinskonto geändert', 'SOMETHING_NEW', 'gelöscht', 'System', 'sub-kass…']) {
        expect(text, want).toContain(want);
      }
      expect(text).not.toContain('sub-kasse-0123456789');
      expect(app.container.querySelectorAll('a[href="/mandate?id=mandate-1"]')).toHaveLength(2);
      expect(app.container.querySelector('a[href="/mandate?id=mandate-9"]')).toBeNull();
      expect(app.container.querySelector('a[href="https://verein.example/hilfe/beitraege-einzug#kassenpruefung"]')).not.toBeNull();
      if (wide) {
        expect([...app.container.querySelectorAll('th[scope="col"]')].map((th) => th.textContent)).toEqual([
          'Zeit',
          'Art',
          'Mandatsreferenz',
          'Änderung',
          'Von (Kennung)',
        ]);
        expect(app.container.querySelectorAll('th[scope="row"]')).toHaveLength(4);
      } else {
        expect(app.container.querySelector('table')).toBeNull();
      }
    });
  }

  it('without since names the whole audit log; an empty report says so', async () => {
    const server = reader();
    server.auditReport = { since: null, entries: [], created: 0, changed: 0 };
    const app = await renderApp({ path: '/audit' });
    await until(() => app.text().includes('Gesamtes Prüfprotokoll (2 Jahre)'));
    expect(app.text()).toContain('Keine Änderungen im Prüfprotokoll.');

    server.auditReport = { since: '2026-11-01T09:00:00Z', entries: [], created: 0, changed: 0 };
    const again = await renderApp({ path: '/audit' });
    await until(() => plain(again.text()).includes('Keine Änderungen seit 01.11.2026'));
    expect(again.text()).toContain('0 angelegt, 0 geändert');
  });

  it('a day asks with local midnight and its offset; "Zurücksetzen" asks without since', async () => {
    const server = reader();
    const app = await renderApp({ path: '/audit' });
    await until(() => app.text().includes('TSV-1'));
    expect(reports(server)).toEqual(['/api/audit-report']);
    await type(field(app.container, 'Seit (optional)'), '2026-10-01');
    const since = localMidnight('2026-10-01');
    expect(since).toMatch(/^2026-10-01T00:00:00[+-]\d\d:\d\d$/);
    await until(() => reports(server).length === 2);
    expect(reports(server)[1]).toBe(`/api/audit-report?since=${encodeURIComponent(since)}`);
    await click(button(app.container, 'Zurücksetzen'));
    expect(field(app.container, 'Seit (optional)').value).toBe('');
    await until(() => app.text().includes('Seit 01.11.2026'));
    expect(reports(server).filter((p) => p === '/api/audit-report').length).toBeGreaterThanOrEqual(1);
    expect(reports(server).every((p) => p === '/api/audit-report' || p.includes(encodeURIComponent(since)))).toBe(true);
  });

  describe('CSV', () => {
    let clicked: { href: string; download: string }[];
    let revoked: string[];
    beforeEach(() => {
      clicked = [];
      revoked = [];
      URL.createObjectURL = vi.fn(() => 'blob:https://beitraege.example/csv');
      URL.revokeObjectURL = vi.fn((u: string) => void revoked.push(u));
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
        clicked.push({ href: this.href, download: this.download });
      });
    });
    afterEach(() => vi.restoreAllMocks());

    it('uses the same since and the language chosen, saves under the name of the server, once', async () => {
      const server = reader();
      const app = await renderApp({ path: '/audit' });
      await until(() => app.text().includes('TSV-1'));
      await type(field(app.container, 'Seit (optional)'), '2026-10-01');
      await type(field<HTMLSelectElement>(app.container, 'Sprache der CSV-Datei'), 'en');
      const csv = button(app.container, 'CSV herunterladen');
      csv.click();
      csv.click();
      await until(() => clicked.length === 1);
      const since = encodeURIComponent(localMidnight('2026-10-01'));
      expect(server.callsTo('GET', /\/api\/audit-report\/csv/).map((c) => c.path)).toEqual([`/api/audit-report/csv?since=${since}&lang=en`]);
      expect(clicked[0]).toEqual({ href: 'blob:https://beitraege.example/csv', download: 'audit-report-2026-11-23.csv' });
      await until(() => revoked.length === 1);
    });

    it('without a day sends only the language', async () => {
      const server = reader();
      const app = await renderApp({ path: '/audit' });
      await until(() => app.text().includes('TSV-1'));
      await click(button(app.container, 'CSV herunterladen'));
      await until(() => clicked.length === 1);
      expect(server.callsTo('GET', /\/api\/audit-report\/csv/).map((c) => c.path)).toEqual(['/api/audit-report/csv?lang=de']);
      expect(clicked[0]!.download).toBe('kassenpruefung-2026-11-23.csv');
    });
  });
});

describe('dispositionName', () => {
  it.each([
    [null, null],
    ['attachment', null],
    ['attachment; filename=prenotice-2027-03-03.csv', 'prenotice-2027-03-03.csv'],
    ['attachment; filename="a b.csv"', 'a b.csv'],
    ["attachment; filename*=utf-8''vorabank%C3%BCndigung.csv", 'vorabankündigung.csv'],
    ['attachment; filename="../../etc/x.csv"', 'x.csv'],
    ['attachment; filename=".."', null],
  ])('%s', (header, want) => {
    expect(dispositionName(header)).toBe(want);
  });
});
