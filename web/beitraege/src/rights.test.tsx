import { describe, expect, it } from 'vitest';
import { FakeServer } from './test/fake-server';
import { fill, fillCollect } from './test/data';
import { controls, queryButton, renderApp, until } from './test/helpers';
import { setWide } from './test/setup';
import { RIGHT_COLLECT, RIGHT_MANAGE, RIGHT_READ } from './types';

// Every control that changes something or starts the charge run.
const CHANGING = /anlegen|ändern|löschen|entfernen|bearbeiten|zuordnen|sollstellung|speichern/i;
const PAGES = ['/', '/rates', '/reductions', '/payers'];
const ALL_PAGES = [...PAGES, '/mandates', '/mandate?id=mandate-1', '/collections', '/collections/new', '/collection?id=coll-1', '/audit'];

/** A second run, submitted to the bank: the steps of booking and rejecting. */
function addSubmitted(server: FakeServer) {
  server.collections.push({ ...structuredClone(server.collections[0]!), id: 'coll-2', state: 'SUBMITTED', file_sha256_prefix: '5e884898da28' });
}

describe('rights', () => {
  for (const wide of [false, true]) {
    it(`with beitraege.lesen alone no page offers a change (${wide ? 'tables' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      server.rights = [RIGHT_READ];
      fill(server);
      for (const path of PAGES) {
        const app = await renderApp({ path: `${path}?period=2027` });
        await until(() => app.text().includes(path === '/payers' ? 'Bernd Birke' : path === '/rates' ? 'Erwachsene' : path === '/' ? 'Anna Ahorn' : 'Schüler'));
        const names = [...app.container.querySelectorAll('button, a')]
          .filter((e) => !e.closest('vos-nav'))
          .flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? '']);
        const changing = [...controls(app.container), ...names].filter((c) => CHANGING.test(c));
        expect(changing, path).toEqual([]);
        expect(app.container.querySelectorAll('input[type="checkbox"], dialog[open]'), path).toHaveLength(0);
      }
    });
  }

  it('with beitraege.lesen alone the charge run is no access', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    const app = await renderApp({ path: '/charge-run' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(server.callsTo('POST', /charge-runs/)).toHaveLength(0);
  });

  it('with beitraege.verwalten the same pages offer their changes', async () => {
    const server = new FakeServer();
    fill(server);
    const want: Record<string, string[]> = {
      '/': ['Sollstellung'],
      '/rates': ['Satz anlegen für Erwachsene', 'Satz Erwachsene ab Januar 2020 ändern', 'Satz Erwachsene ab Januar 2020 löschen'],
      '/reductions': ['Ermäßigung anlegen', 'Ermäßigung Schüler ändern', 'Ermäßigung zuordnen', 'Ermäßigung von Anna Ahorn entfernen'],
      '/payers': ['Zahler von Anna Ahorn ändern'],
    };
    for (const [path, names] of Object.entries(want)) {
      const app = await renderApp({ path });
      await until(() => names.every((n) => queryButton(app.container, n) !== undefined));
    }
  });

  // Every control of the direct debit that writes, shows a full IBAN or prints.
  const COLLECTING = /anlegen|ändern|widerrufen|anzeigen|drucken|auskunft|herunterladen|eingereicht|verwerfen|bestätigen|neuer einzug|vermerken|zurückgewiesen|erfassen/i;
  const COLLECT_PAGES: [string, string][] = [
    ['/mandates?status=all', 'TSV-0'],
    ['/mandate?id=mandate-1', 'Vorabankündigungen'],
    ['/collections', '26.11.2026'],
    ['/collection?id=coll-1', '9f86d081884c'],
    ['/collection?id=coll-2', '5e884898da28'],
  ];

  for (const wide of [false, true]) {
    it(`with beitraege.lesen alone mandates and collections show data without a step (${wide ? 'tables' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      server.rights = [RIGHT_READ, RIGHT_MANAGE];
      fillCollect(server);
      addSubmitted(server);
      server.settings.restore = { restored_at: '2026-11-20T03:00:00Z', acknowledged_at: null, locked: true };
      for (const [path, shown] of COLLECT_PAGES) {
        const app = await renderApp({ path });
        await until(() => app.text().includes(shown) && app.text().includes('Einzüge ruhen') === path.startsWith('/collection'));
        const names = [...app.container.querySelectorAll('button, a')]
          .filter((e) => !e.closest('vos-nav'))
          .flatMap((e) => [e.textContent ?? '', e.getAttribute('aria-label') ?? '']);
        expect(names.filter((c) => COLLECTING.test(c)), path).toEqual([]);
        expect(app.text(), path).not.toContain('Sprache des Ausdrucks');
        expect(app.container.querySelectorAll('input[type="checkbox"], dialog[open]'), path).toHaveLength(0);
      }
      expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
    });
  }

  it('with beitraege.lesen alone a new collection is no access and loads no preview', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    fillCollect(server);
    const app = await renderApp({ path: '/collections/new' });
    await until(() => app.text().includes('Kein Zugriff'));
    expect(server.callsTo('GET', /preview/)).toHaveLength(0);
  });

  it('with beitraege.einziehen the steps are there', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_COLLECT];
    fillCollect(server);
    addSubmitted(server);
    server.settings.restore = { restored_at: '2026-11-20T03:00:00Z', acknowledged_at: null, locked: true };
    const want: Record<string, string[]> = {
      '/mandates': ['Mandat anlegen'],
      '/mandate?id=mandate-1': ['IBAN anzeigen', 'Ändern', 'Zahler ändern', 'Widerrufen', 'Formular drucken', 'Auskunft für Kontoinhaber'],
      '/collections': ['Neuer Einzug', 'Bestätigen'],
      '/collection?id=coll-1': ['Datei herunterladen', 'Bei der Bank eingereicht', 'Verwerfen', 'Bestätigen'],
      '/collection?id=coll-2': ['Als gebucht vermerken', 'Von der Bank zurückgewiesen', 'Bestätigen'],
    };
    for (const [path, names] of Object.entries(want)) {
      const app = await renderApp({ path });
      await until(() => names.every((n) => queryButton(app.container, n) !== undefined));
    }
  });

  /** A third run, booked, with one item returned and one not. */
  function addBooked(server: FakeServer) {
    server.collections.push({
      ...structuredClone(server.collections[0]!),
      id: 'coll-3',
      state: 'BOOKED',
      booked_cents: 24000,
      file_sha256_prefix: 'b5a2c96250a6',
      items: [
        { id: 'item-3', mandate_reference: 'TSV-1', iban: '••••3000', amount_cents: 12000, returned: { returned_on: '2026-11-30', reason: 'AM04' } },
        { id: 'item-4', mandate_reference: 'TSV-2', iban: '••••4000', amount_cents: 12000 },
      ],
    });
  }

  it('a return is recorded only with beitraege.einziehen, only at a booked item not returned; beitraege.lesen sees the return', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    fillCollect(server);
    addBooked(server);
    addSubmitted(server);
    const read = await renderApp({ path: '/collection?id=coll-3' });
    await until(() => read.text().includes('Zurückgebucht am 30.11.2026 (AM04 – Konto nicht gedeckt)'));
    expect(controls(read.container).filter((c) => /erfassen/i.test(c))).toEqual([]);

    server.rights = [RIGHT_READ, RIGHT_COLLECT];
    const collect = await renderApp({ path: '/collection?id=coll-3' });
    await until(() => !!queryButton(collect.container, 'Rücklastschrift erfassen für TSV-2'));
    expect(queryButton(collect.container, 'Rücklastschrift erfassen für TSV-1')).toBeUndefined();
    for (const id of ['coll-1', 'coll-2']) {
      const other = await renderApp({ path: `/collection?id=${id}` });
      await until(() => other.text().includes('Lastschriften'));
      expect(controls(other.container).filter((c) => /erfassen/i.test(c)), id).toEqual([]);
    }
  });

  it('with beitraege.lesen alone the audit page and its link are there, without a step of the direct debit', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ];
    fillCollect(server);
    const list = await renderApp({ path: '/collections' });
    await until(() => list.text().includes('26.11.2026'));
    expect(list.container.querySelector('a[href="/audit"]')?.textContent).toBe('Kassenprüfung');
    const audit = await renderApp({ path: '/audit' });
    await until(() => audit.text().includes('Gesamtes Prüfprotokoll'));
    expect(audit.text()).not.toContain('Liste drucken');
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
  });

  it('the list of pre-notifications is there only with beitraege.einziehen', async () => {
    const server = new FakeServer();
    server.rights = [RIGHT_READ, RIGHT_MANAGE];
    fillCollect(server);
    const without = await renderApp({ path: '/collections/new' });
    await until(() => without.text().includes('Kein Zugriff'));
    expect(queryButton(without.container, 'Liste drucken')).toBeUndefined();
    server.rights = [RIGHT_READ, RIGHT_COLLECT];
    const app = await renderApp({ path: '/collections/new' });
    await until(() => !!queryButton(app.container, 'Liste drucken') && !!queryButton(app.container, 'CSV herunterladen'));
  });

  it('without beitraege.lesen there is a page "Kein Zugriff" and nothing else is loaded', async () => {
    const server = new FakeServer();
    server.rights = [];
    for (const path of ALL_PAGES) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('Kein Zugriff'));
      expect(app.container.querySelector('vos-nav')).toBeNull();
    }
    expect(server.calls.map((c) => c.path).filter((p) => p !== '/api/me')).toEqual([]);
  });
});
