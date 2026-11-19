import { describe, expect, it } from 'vitest';
import { listCommands } from './lib/queue';
import { apiary, FakeServer, harvest, hive, stockItem, stockMovement } from './test/fake-server';
import { button, click, controls, field, queryButton, renderApp, type Rendered, submit, type, unmountAll, until } from './test/helpers';
import { setOnline } from './test/setup';
import { type JarType, RIGHT_READ, RIGHT_WRITE } from './types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

const CONFLICT = {
  hiveId: 'h1',
  hiveName: 'Volk 1',
  product: 'CheckMite+',
  treatmentDate: '2026-07-01T10:00:00.000Z',
  until: '2026-08-12T22:00:00.000Z',
};

/**
 * Two completed harvests at an own apiary, one at a shared one (EDITOR),
 * one in progress; the honey type comes from the older one.
 */
function seed(rights = [RIGHT_READ, RIGHT_WRITE]): FakeServer {
  const server = new FakeServer().install();
  server.me = { ...server.me, rights };
  server.apiaries = [apiary({ id: 'a1', name: 'Garten am Bach', role: 'OWNER' }), apiary({ id: 'a2', name: 'Waldrand', role: 'EDITOR' })];
  server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h2', name: 'Waldvolk', apiaryId: 'a2' })];
  const hh = (hiveId: string, name: string) => [{ id: `hh-${hiveId}`, hiveId, hiveName: name, framesTaken: 8, honeyAmount: 10, honeyAmountUnit: 'kg' }];
  server.harvests = [
    harvest({ id: 'hv1', apiaryId: 'a1', date: '2026-07-15T10:00:00.000Z', status: 'COMPLETED', totalWeight: 12.5, honeyType: 'Frühtracht', harvestHives: hh('h1', 'Volk 1') }),
    harvest({ id: 'hv2', apiaryId: 'a1', date: '2026-07-20T10:00:00.000Z', status: 'COMPLETED', totalWeight: 8, harvestHives: hh('h1', 'Volk 1') }),
    harvest({ id: 'hv3', apiaryId: 'a2', date: '2026-07-18T10:00:00.000Z', status: 'COMPLETED', totalWeight: 5, harvestHives: hh('h2', 'Waldvolk') }),
    harvest({ id: 'hv4', apiaryId: 'a1', date: '2026-07-25T10:00:00.000Z', status: 'IN_PROGRESS', totalWeight: 3, harvestHives: hh('h1', 'Volk 1') }),
  ];
  return server;
}

/** A lot of hv1 as the fake server keeps it. */
function lot(server: FakeServer, over: Partial<FakeServer['honeyLots'][number]> = {}) {
  const l = {
    id: 'lot1',
    lotNumber: '2026-FT-01',
    honeyType: 'Frühtracht',
    harvestDate: '2026-07-15T10:00:00.000Z',
    quantityKg: 12.5,
    container: null,
    waterContent: null,
    waterContentRating: null,
    notes: null,
    closed: false,
    withdrawalAck: null,
    fillings: [],
    harvestIds: ['hv1'],
    createdAt: '2026-07-16T10:00:00.000Z',
    updatedAt: '2026-07-16T10:00:00.000Z',
    ...over,
  };
  server.honeyLots.push(l);
  for (const h of server.harvests.filter((x) => l.harvestIds.includes(x.id))) {
    h.honeyLotId = l.id;
    h.honeyLotNumber = l.lotNumber;
  }
  return l;
}

/** Jars of 500 g with a glass (10 in stock) and a lid (none in stock). */
function jarType(server: FakeServer, over: Partial<JarType> = {}): JarType {
  server.stockItems.push(
    stockItem({ id: 'glass', name: 'Glas 500 g', category: 'PACKAGING', unit: 'pcs', treatmentProductId: null, withdrawalPeriodDays: null }),
    stockItem({ id: 'lid', name: 'Deckel', category: 'PACKAGING', unit: 'pcs', treatmentProductId: null, withdrawalPeriodDays: null }),
  );
  server.stockMovements.push(stockMovement({ id: 'm-glass', itemId: 'glass', type: 'PURCHASE', quantity: 10 }));
  const j: JarType = {
    id: 'jt1',
    kind: 'jar',
    name: 'DIB 500 g',
    fillWeightG: 500,
    archived: false,
    components: [
      { itemId: 'glass', itemName: 'Glas 500 g', unit: 'pcs', quantity: 1, itemArchived: false },
      { itemId: 'lid', itemName: 'Deckel', unit: 'pcs', quantity: 1, itemArchived: false },
    ],
    inUse: false,
    createdAt: '2026-07-01T10:00:00.000Z',
    updatedAt: '2026-07-01T10:00:00.000Z',
    ...over,
  };
  server.jarTypes.push(j);
  return j;
}

const writes = (server: FakeServer) => server.sent.map((s) => `${s.method} ${s.path}`);

describe('honey page', () => {
  it('is only for the right to write', async () => {
    seed([RIGHT_READ]);
    const app = await renderApp({ path: '/honey' });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(controls(app.container)).not.toContain('Neue Honigcharge');
  });

  it('lists open lots with what is left and their mark, closed ones folded away', async () => {
    const server = seed();
    server.withdrawalConflicts = { h1: [CONFLICT] };
    lot(server);
    lot(server, { id: 'lot2', lotNumber: '2025-LI-03', honeyType: 'Linde', closed: true, harvestIds: [] });
    const app = await renderApp({ path: '/honey' });
    await until(() => app.text().includes('Honigcharge 2026-FT-01'));
    const open = app.container.querySelector('section ul')!;
    expect(open.textContent).toContain('Frühtracht');
    expect(open.textContent).toContain('12,5 kg übrig');
    expect(open.textContent).toContain('Wartezeit prüfen');
    expect(open.textContent).not.toContain('2025-LI-03');
    const closed = app.container.querySelector('details')!;
    expect(closed.open).toBe(false);
    expect(closed.querySelector('summary')!.textContent).toBe('1 geschlossene Honigcharge');
    expect(closed.textContent).toContain('Honigcharge 2025-LI-03');
    expect(app.text()).not.toContain('So kommt der Honig ins Gebinde');
    await click(app.container.querySelector('a[href="/honey/lots/lot1"]'));
    expect(app.path()).toBe('/honey/lots/lot1');
  });

  it('empty, introduces the steps; "Später" puts it away until the next visit, "Jetzt nicht" for good', async () => {
    seed();
    let app: Rendered = await renderApp({ path: '/honey' });
    await until(() => app.text().includes('So kommt der Honig ins Gebinde'));
    expect(app.text()).toContain('Gebinde anlegen: Art, Füllgewicht und was je Gebinde aus dem Lager geht, etwa Glas, Deckel, Etikett.');
    await click(button(app.container, 'Später'));
    expect(app.text()).not.toContain('So kommt der Honig ins Gebinde');
    expect(app.text()).toContain('Noch keine Honigcharge.');
    unmountAll();
    app = await renderApp({ path: '/honey' });
    await until(() => app.text().includes('So kommt der Honig ins Gebinde'));
    await click(button(app.container, 'Jetzt nicht'));
    expect(app.text()).not.toContain('So kommt der Honig ins Gebinde');
    unmountAll();
    app = await renderApp({ path: '/honey' });
    await until(() => app.text().includes('Noch keine Honigcharge.'));
    expect(app.text()).not.toContain('So kommt der Honig ins Gebinde');
  });
});

describe('new lot', () => {
  it('takes two completed own harvests, the suggested lot number and their sum; shared ones are not offered', async () => {
    const server = seed();
    const app = await renderApp({ path: '/honey' });
    await until(() => !!queryButton(app.container, 'Neue Honigcharge'));
    await click(button(app.container, 'Neue Honigcharge'));
    await until(() => !!dialog().querySelector('input[type="checkbox"]'));
    const boxes = [...dialog().querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    // Newest first: hv2 (20 July), hv1 (15 July); not the shared hv3 nor hv4 in progress.
    expect(boxes.map((b) => b.closest('label')!.textContent)).toEqual([
      expect.stringContaining('20.07.2026'),
      expect.stringContaining('15.07.2026'),
    ]);
    expect(dialog().textContent).not.toContain('Waldrand');
    for (const b of boxes) await click(b);
    await until(() => field(dialog(), 'Losnummer').value === '2026-FT-01');
    expect(field(dialog(), 'Sorte').value).toBe('Frühtracht');
    expect(field(dialog(), 'Menge (kg)').value).toBe('20,5');
    expect(field(dialog(), 'Erntedatum').value).toBe('2026-07-20');
    await type(field(dialog(), 'Lagerbehälter (optional)'), 'Hobbock 1');
    await type(field(dialog(), 'Wassergehalt in % (optional)'), '18,5');
    expect(dialog().textContent).toContain('Über der Qualitätsgrenze (DIB)');
    await submit(dialog(), 'Honigcharge anlegen');
    await until(() => app.path().startsWith('/honey/lots/'));
    expect(server.lastBody('POST', '/api/honey/lots')).toEqual({
      lotNumber: '2026-FT-01',
      honeyType: 'Frühtracht',
      harvestDate: '2026-07-20T10:00:00.000Z',
      quantityKg: 20.5,
      container: 'Hobbock 1',
      waterContent: 18.5,
      harvestIds: ['hv2', 'hv1'],
    });
    await until(() => app.text().includes('Honigcharge 2026-FT-01'));
  });

  it('says why the server refused and keeps the dialog', async () => {
    const server = seed();
    server.honeyLots.push({ ...lot(new FakeServer()), id: 'other' });
    const app = await renderApp({ path: '/honey' });
    await until(() => !!queryButton(app.container, 'Neue Honigcharge'));
    await click(button(app.container, 'Neue Honigcharge'));
    await until(() => !!dialog().querySelector('input[type="checkbox"]'));
    // hv1, the older one, brings the honey type and so the suggestion.
    await click(dialog().querySelectorAll('input[type="checkbox"]')[1]);
    await until(() => field(dialog(), 'Losnummer').value === '2026-FT-01');
    await submit(dialog(), 'Honigcharge anlegen');
    await until(() => dialog().textContent!.includes('Diese Losnummer gibt es schon.'));
    expect(app.path()).toBe('/honey');
  });

  it('"Als Honigcharge einlagern" stands at a completed harvest of the keeper only, and starts with it', async () => {
    const server = seed();
    let app = await renderApp({ path: '/harvests/hv1' });
    await until(() => !!queryButton(app.container, 'Als Honigcharge einlagern'));
    await click(button(app.container, 'Als Honigcharge einlagern'));
    await until(() => !!dialog().querySelector('input[type="checkbox"]'));
    const checked = [...dialog().querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].filter((b) => b.checked);
    expect(checked.map((b) => b.closest('label')!.textContent)).toEqual([expect.stringContaining('15.07.2026')]);
    expect(field(dialog(), 'Menge (kg)').value).toBe('12,5');
    unmountAll();
    // At the shared apiary (EDITOR) the helper may reopen, but never store.
    app = await renderApp({ path: '/harvests/hv3' });
    await until(() => !!queryButton(app.container, 'Wiedereröffnen'));
    expect(queryButton(app.container, 'Als Honigcharge einlagern')).toBeUndefined();
    unmountAll();
    // In a lot: neither, and the helper learns no number.
    lot(server, { harvestIds: ['hv3'] });
    app = await renderApp({ path: '/harvests/hv3' });
    await until(() => app.text().includes('In einer Honigcharge eingelagert'));
    expect(app.text()).not.toContain('2026-FT-01');
    expect(queryButton(app.container, 'Wiedereröffnen')).toBeUndefined();
  });
});

describe('lot with withdrawal conflicts', () => {
  it('locks "Abfüllen" until the check is confirmed with a note', async () => {
    const server = seed();
    server.withdrawalConflicts = { h1: [CONFLICT] };
    lot(server);
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => !!queryButton(app.container, 'Abfüllen'));
    expect(app.text()).toContain('CheckMite+');
    const fill = button(app.container, 'Abfüllen');
    expect(fill.hasAttribute('disabled')).toBe(true);
    expect(reason(fill)).toContain('nach der Bestätigung');
    await click(button(app.container, 'Prüfung bestätigen'));
    await submit(dialog(), 'Bestätigen');
    expect(dialog().textContent).toContain('Bitte ausfüllen.');
    expect(writes(server)).toEqual([]);
    await type(field(dialog(), 'Notiz'), 'Analyse 2026-117 ohne Befund');
    await submit(dialog(), 'Bestätigen');
    await until(() => !button(app.container, 'Abfüllen').hasAttribute('disabled'));
    expect(server.lastBody('POST', '/api/honey/lots/lot1/withdrawal-ack')).toEqual({ note: 'Analyse 2026-117 ohne Befund' });
    expect(app.text()).toContain('Analyse 2026-117 ohne Befund');
    expect(queryButton(app.container, 'Prüfung bestätigen')).toBeUndefined();
  });
});

describe('filling', () => {
  async function openFilling(server: FakeServer) {
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => !!queryButton(app.container, 'Abfüllen'));
    await click(button(app.container, 'Abfüllen'));
    await until(() => !!dialog().querySelector('select'));
    return { app, server };
  }

  it('previews the bookings with short stock as a warning, books online, then shows the warnings and the labels', async () => {
    const server = seed();
    lot(server);
    jarType(server);
    const { app } = await openFilling(server);
    await type(field(dialog(), 'Gebinde 1'), 'jt1');
    await type(field(dialog(), 'Anzahl 1'), '12');
    expect(field(dialog(), 'Mindestens haltbar bis').value).toBe(
      `${Number(field(dialog(), 'Abfülldatum').value.slice(0, 4)) + 2}${field(dialog(), 'Abfülldatum').value.slice(4)}`,
    );
    const preview = dialog().textContent!;
    expect(preview).toContain('Honig: 6 kg');
    expect(preview).toContain('Glas 500 g: 12 Stk.');
    expect(preview).toContain('zu wenig (10 Stk. im Lager)');
    expect(preview).toContain('Deckel: 12 Stk.');
    await type(field(dialog(), 'Abfülldatum'), '2026-08-01');
    expect(field(dialog(), 'Mindestens haltbar bis').value).toBe('2028-08-01');
    await submit(dialog(), 'Buchen');
    await until(() => dialog().textContent!.includes('Zu wenig im Lager'));
    expect(server.lastBody('POST', '/api/honey/lots/lot1/fillings')).toEqual({
      date: '2026-08-01T10:00:00.000Z',
      bestBefore: '2028-08-01T10:00:00.000Z',
      lines: [{ jarTypeId: 'jt1', jarCount: 12 }],
    });
    expect(dialog().textContent).toContain('Glas 500 g');
    expect(dialog().textContent).toContain('Deckel');
    expect(await listCommands()).toEqual([]);
    await click(button(dialog(), 'Etiketten drucken'));
    const link = [...dialog().querySelectorAll('a')].find((a) => a.textContent === 'Etiketten öffnen')!;
    const href = new URL(link.getAttribute('href')!, 'https://imkerei.example');
    expect(href.pathname).toBe('/api/honey/lots/lot1/labels');
    expect(Object.fromEntries(href.searchParams)).toEqual({ filling: server.honeyLots[0]!.fillings[0]!.id, format: '70x37', count: '12', skip: '0', origin: 'Deutschland' });
    expect(link.getAttribute('target')).toBe('_blank');
    await type(field(dialog(), 'Etikettenbogen (A4)'), '105x74');
    await type(field(dialog(), 'Leer lassen'), '8');
    expect(dialog().textContent).toContain('Ganze Zahl, weniger als Etiketten je Bogen.');
    expect(link.hasAttribute('href')).toBe(false);
    await type(field(dialog(), 'Leer lassen'), '3');
    await type(field(dialog(), 'Zusatzzeile (optional)'), 'Kühl lagern');
    expect(new URL(link.getAttribute('href')!, 'https://imkerei.example').searchParams.get('extra')).toBe('Kühl lagern');
    // The sheet stays for the next time; origin and extra line do not.
    expect(window.localStorage.getItem('imkerei.honey-label-format')).toBe('105x74');
    expect(JSON.stringify(window.localStorage)).not.toContain('Kühl');
    await click(button(dialog(), 'Abbrechen'));
    await until(() => app.text().includes('12 × DIB 500 g'));
  });

  it('without network "Buchen" is off with a reason and nothing goes into the queue', async () => {
    const server = seed();
    lot(server);
    jarType(server);
    await openFilling(server);
    await type(field(dialog(), 'Gebinde 1'), 'jt1');
    await type(field(dialog(), 'Anzahl 1'), '2');
    setOnline(false);
    await until(() => button(dialog(), 'Buchen').hasAttribute('disabled'));
    expect(reason(button(dialog(), 'Buchen'))).toBe('Abfüllen geht nur mit Netz: Bestand und Lose rechnet der Server.');
    await submit(dialog(), 'Buchen');
    expect(writes(server)).toEqual([]);
    expect(await listCommands()).toEqual([]);
  });

  it('refuses more honey than is left, naming the reason', async () => {
    const server = seed();
    lot(server);
    jarType(server);
    await openFilling(server);
    await type(field(dialog(), 'Gebinde 1'), 'jt1');
    await type(field(dialog(), 'Anzahl 1'), '30');
    expect(dialog().textContent).toContain('mehr als in der Honigcharge übrig ist');
    await submit(dialog(), 'Buchen');
    expect(writes(server)).toEqual([]);
  });
});

describe('trace', () => {
  it('shows harvests, hives and treatments and links print and CSV of the server, off without network', async () => {
    const server = seed();
    server.withdrawalConflicts = { h1: [CONFLICT] };
    lot(server, { withdrawalAck: { confirmedAt: '2026-07-17T10:00:00.000Z', note: 'geprüft', confirmedBySelf: true } });
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => app.text().includes('CheckMite+ am'));
    expect(app.text()).toContain('Ernte am 15.07.2026 · Garten am Bach');
    expect(app.text()).toContain('Ernten der Honigcharge');
    const print = [...app.container.querySelectorAll('a')].find((a) => a.textContent === 'Drucken')!;
    const csv = [...app.container.querySelectorAll('a')].find((a) => a.textContent === 'CSV herunterladen')!;
    expect(print.getAttribute('href')).toBe('/api/honey/lots/lot1/trace/print');
    expect(print.getAttribute('target')).toBe('_blank');
    expect(csv.getAttribute('href')).toBe('/api/honey/lots/lot1/trace/csv');
    setOnline(false);
    await until(() => !print.hasAttribute('href'));
    expect(print.getAttribute('aria-disabled')).toBe('true');
    expect(reason(csv)).toBe('Drucken und CSV gehen nur mit Netz.');
  });
});

describe('finished goods in the stock', () => {
  function honeyStock(server: FakeServer) {
    server.stockItems.push(
      stockItem({
        id: 'honey1',
        name: 'DIB 500 g Frühtracht',
        category: 'HONEY',
        unit: 'pcs',
        treatmentProductId: null,
        withdrawalPeriodDays: null,
        honeyType: 'Frühtracht',
        jarTypeId: 'jt1',
      }),
    );
    server.stockMovements.push(
      stockMovement({ id: 'mh1', itemId: 'honey1', type: 'ADJUSTMENT', quantity: 12, lotNumber: '2026-FT-01', expiryDate: '2028-08-01T09:00:00.000Z' }),
      stockMovement({ id: 'mh2', itemId: 'honey1', type: 'ADJUSTMENT', quantity: 1, lotNumber: '2025-LI-03', expiryDate: '2027-06-01T09:00:00.000Z' }),
    );
  }

  it('shows "Fertigware" with items, lots, jars and best-before date; "Posten anlegen" does not offer it', async () => {
    const server = seed();
    honeyStock(server);
    const app = await renderApp({ path: '/inventory' });
    await until(() => app.text().includes('L 2026-FT-01'));
    const section = [...app.container.querySelectorAll('h2')].find((h) => h.textContent === 'Fertigware')!.closest('section')!;
    expect(section.textContent).toContain('DIB 500 g Frühtracht');
    expect(section.textContent).toContain('Sorte: Frühtracht');
    expect(section.textContent).toContain('12 Stück');
    expect(section.textContent).toContain('1 Stück');
    expect(section.textContent).toContain('mindestens haltbar bis 01.08.2028');
    await click(button(app.container, 'Posten anlegen'));
    const options = [...field<HTMLSelectElement>(dialog(), 'Kategorie').options].map((o) => o.value);
    expect(options).not.toContain('HONEY');
    expect(options).toContain('PACKAGING');
  });

  it('books by hand only consumption or correction, of a lot in stock', async () => {
    const server = seed();
    honeyStock(server);
    const app = await renderApp({ path: '/inventory' });
    await until(() => !!queryButton(app.container, 'Buchen für DIB 500 g Frühtracht'));
    await click(button(app.container, 'Buchen für DIB 500 g Frühtracht'));
    const kinds = [...dialog().querySelectorAll<HTMLInputElement>('input[type="radio"][name="type"]')].map((r) => r.value);
    expect(kinds).toEqual(['CONSUMPTION', 'ADJUSTMENT']);
    await until(() => field<HTMLSelectElement>(dialog(), 'Losnummer').options.length === 3);
    expect([...field<HTMLSelectElement>(dialog(), 'Losnummer').options].map((o) => o.value)).toEqual(['', '2025-LI-03', '2026-FT-01']);
    await type(field(dialog(), 'Menge'), '2');
    await submit(dialog(), 'Buchen');
    expect(dialog().textContent).toContain('Bitte ausfüllen.');
    expect(writes(server)).toEqual([]);
    await type(field(dialog(), 'Losnummer'), '2026-FT-01');
    await submit(dialog(), 'Buchen');
    await until(() => server.sent.length === 1);
    expect(server.lastBody('POST', '/api/inventory/items/honey1/movements')).toMatchObject({ type: 'CONSUMPTION', quantity: 2, lotNumber: '2026-FT-01' });
  });

  it('the history of finished goods names lots (L), not the batch of a medicine', async () => {
    const server = seed();
    honeyStock(server);
    const app = await renderApp({ path: '/inventory' });
    await until(() => !!queryButton(app.container, 'Verlauf von DIB 500 g Frühtracht'));
    await click(button(app.container, 'Verlauf von DIB 500 g Frühtracht'));
    await until(() => dialog().textContent!.includes('Lose von DIB 500 g Frühtracht'));
    const text = dialog().textContent!;
    expect(text).toContain('L 2026-FT-01Rest 12 Stk.');
    expect(text).not.toContain('Ch.-B.');
    expect(text).not.toContain('Charge');
  });

  it('an empty "Fertigware" points to the honey instead of a create button', async () => {
    seed();
    const app = await renderApp({ path: '/inventory' });
    await until(() => !!queryButton(app.container, 'Fertigware'));
    await click(button(app.container, 'Fertigware'));
    expect(app.text()).toContain('Sie kommt beim Abfüllen einer Honigcharge hinzu.');
    expect(queryButton(app.container, 'Zum Honig')).toBeDefined();
  });
});

describe('containers', () => {
  it('creates a jar with parts of packaging', async () => {
    const server = seed();
    jarType(server);
    server.jarTypes = [];
    const app = await renderApp({ path: '/honey/jar-types' });
    await until(() => app.text().includes('Noch kein Gebinde.'));
    await click(button(app.container, 'Neues Gebinde'));
    await until(() => !!queryButton(dialog(), 'Teil hinzufügen'));
    expect(field(dialog(), 'Gebindeart').value).toBe('jar');
    await type(field(dialog(), 'Name'), 'DIB 250 g');
    await type(field(dialog(), 'Füllgewicht'), '250');
    await click(button(dialog(), 'Teil hinzufügen'));
    await click(button(dialog(), 'Teil hinzufügen'));
    await type(field(dialog(), 'Teil 1'), 'glass');
    await type(field(dialog(), 'Teil 2'), 'glass');
    await submit(dialog(), 'Speichern');
    expect(dialog().textContent).toContain('Jeden Posten nur einmal.');
    await type(field(dialog(), 'Teil 2'), 'lid');
    await type(field(dialog(), 'Menge je Gebinde 2'), '1,5');
    await submit(dialog(), 'Speichern');
    await until(() => app.text().includes('Glas · 250 g'));
    expect(server.lastBody('POST', '/api/honey/jar-types')).toEqual({
      kind: 'jar',
      name: 'DIB 250 g',
      fillWeightG: 250,
      components: [
        { itemId: 'glass', quantity: 1 },
        { itemId: 'lid', quantity: 1.5 },
      ],
    });
  });

  it('keeps the fill weight of one in use, archives it and deletes only one not in use', async () => {
    const server = seed();
    jarType(server, { inUse: true });
    server.jarTypes.push({ ...server.jarTypes[0]!, id: 'jt2', name: 'Klein', fillWeightG: 50, inUse: false, components: [] });
    const app = await renderApp({ path: '/honey/jar-types' });
    await until(() => app.text().includes('DIB 500 g'));
    expect(queryButton(app.container, 'DIB 500 g löschen')).toBeUndefined();
    await click(button(app.container, 'DIB 500 g ändern'));
    await until(() => !!dialog().querySelector('input'));
    expect(field(dialog(), 'Füllgewicht').disabled).toBe(true);
    expect(field(dialog(), 'Gebindeart').disabled).toBe(false);
    await type(field(dialog(), 'Name'), 'DIB 500');
    await type(field(dialog(), 'Gebindeart'), 'bottle');
    await submit(dialog(), 'Speichern');
    await until(() => app.text().includes('Kunststoffflasche (z. B. Bär) · 500 g'));
    expect(server.lastBody('PATCH', '/api/honey/jar-types/jt1')).toEqual({
      kind: 'bottle',
      name: 'DIB 500',
      components: [
        { itemId: 'glass', quantity: 1 },
        { itemId: 'lid', quantity: 1 },
      ],
    });
    await click(button(app.container, 'DIB 500 archivieren'));
    await until(() => app.text().includes('Archiviert'));
    expect(server.lastBody('PATCH', '/api/honey/jar-types/jt1')).toEqual({ archived: true });
    await click(button(app.container, 'Klein löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => !queryButton(app.container, 'Klein löschen'));
    expect(writes(server).at(-1)).toBe('DELETE /api/honey/jar-types/jt2');
  });
  it('creates a bucket of 12 kg, typed in kg, and lists kind and weight', async () => {
    const server = seed();
    const app = await renderApp({ path: '/honey/jar-types' });
    await until(() => app.text().includes('Noch kein Gebinde.'));
    await click(button(app.container, 'Neues Gebinde'));
    await until(() => !!dialog().querySelector('input'));
    await type(field(dialog(), 'Gebindeart'), 'bucket');
    await type(field(dialog(), 'Name'), 'Eimer 12 kg');
    await type(field(dialog(), 'Einheit'), 'kg');
    await type(field(dialog(), 'Füllgewicht'), '40,5');
    await submit(dialog(), 'Speichern');
    expect(dialog().textContent).toContain('Von 10 g bis 40 kg, auf ganze Gramm.');
    await type(field(dialog(), 'Füllgewicht'), '12');
    await submit(dialog(), 'Speichern');
    await until(() => app.text().includes('Eimer · 12 kg'));
    expect(server.lastBody('POST', '/api/honey/jar-types')).toEqual({ kind: 'bucket', name: 'Eimer 12 kg', fillWeightG: 12000, components: [] });
    await click(button(app.container, 'Eimer 12 kg ändern'));
    await until(() => !!dialog().querySelector('input'));
    expect(field(dialog(), 'Füllgewicht').value).toBe('12');
    expect(field(dialog(), 'Einheit').value).toBe('kg');
  });
});

describe('labels of containers', () => {
  const filling = {
    id: 'f1',
    lotId: 'lot1',
    jarTypeId: 'jt1',
    jarTypeName: 'DIB 500 g',
    fillWeightG: 500,
    productItemId: 'p1',
    date: '2026-08-01T10:00:00.000Z',
    jarCount: 3,
    honeyKg: 1.5,
    bestBefore: '2028-08-01T10:00:00.000Z',
    note: null,
    createdAt: '2026-08-01T10:00:00.000Z',
  };

  async function openLabels() {
    const app = await renderApp({ path: '/honey/lots/lot1' });
    await until(() => !!queryButton(app.container, 'Etiketten für DIB 500 g vom 01.08.2026'));
    await click(button(app.container, 'Etiketten für DIB 500 g vom 01.08.2026'));
    await until(() => !!dialog().querySelector('select'));
    return app;
  }

  it('starts with the large sheet for a hobbock and the count of the filling', async () => {
    const server = seed();
    window.localStorage.setItem('imkerei.honey-label-format', '63x38');
    jarType(server, { kind: 'hobbock' });
    lot(server, { fillings: [filling] });
    await openLabels();
    await until(() => field(dialog(), 'Etikettenbogen (A4)').value === '105x74');
    expect(field(dialog(), 'Anzahl').value).toBe('3');
  });

  it('starts with the sheet chosen last for a jar', async () => {
    const server = seed();
    window.localStorage.setItem('imkerei.honey-label-format', '63x38');
    jarType(server);
    lot(server, { fillings: [filling] });
    await openLabels();
    expect(field(dialog(), 'Etikettenbogen (A4)').value).toBe('63x38');
    expect(field(dialog(), 'Anzahl').value).toBe('3');
  });
});

