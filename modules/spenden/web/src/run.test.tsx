import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { addPart, type RunTotals } from './pages/run';
import { createI18n } from './i18n';
import { fill, fillReceipts } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, plain, queryButton, renderApp, submit, type, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ } from './types';

const de = createI18n('de').t;
let server: FakeServer;
let printing: Printing;

/**
 * 2026: Anna (member, no address in the core) with two open donations,
 * Erika (external with address) with one, Bernd (member, address in the
 * core) with one, Clara (member, no address) with one, and a blocked donor.
 */
function setUp(rights = [RIGHT_READ, RIGHT_CONFIRM]) {
  server = new FakeServer();
  server.rights = rights;
  fill(server);
  fillReceipts(server);
  server.addDonor({ id: 'donor-bernd', kind: 'member', member: 'm-bernd' });
  server.addDonor({ id: 'donor-clara', kind: 'member', member: 'm-clara' });
  server.addDonor({ id: 'donor-gone', kind: 'member', member: null, blocked: true });
  server.coreAddresses.add('m-bernd');
  server.addDonation({ id: 'don-b', donor_id: 'donor-bernd', received_on: '2026-04-01', amount_cents: 1000, member_obligation: false });
  server.addDonation({ id: 'don-c', donor_id: 'donor-clara', received_on: '2026-04-02', amount_cents: 1500, member_obligation: false });
  server.addDonation({ id: 'don-g', donor_id: 'donor-gone', received_on: '2026-04-03', amount_cents: 700, member_obligation: false });
  return server;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => {
  vi.useRealTimers();
});

const ANNA = { street: 'Am Hang 3', postcode: '09113', city: 'Chemnitz', country: null };

async function openRun(path = '/run?year=2026') {
  const app = await renderApp({ path });
  printing = stubPrinting(() => server);
  await submit(await eventually(() => app.container), 'Vorschau erstellen');
  await until(() => app.text().includes('Bereit'));
  return app;
}

/** The entry of a donor in the list of missing addresses, opened. */
async function missingEntry(root: HTMLElement, name: string): Promise<HTMLElement> {
  const toggle = [...root.querySelectorAll('button[aria-expanded]')].find((b) => b.textContent?.includes(name)) as HTMLElement;
  if (toggle.getAttribute('aria-expanded') === 'false') await click(toggle);
  return toggle.closest('li')!;
}

async function enterAnna(root: HTMLElement) {
  const li = await missingEntry(root, 'Anna Ahorn');
  expect(field(li, 'Land').value).toBe('DE');
  await type(field(li, 'Straße und Hausnummer'), ANNA.street);
  await type(field(li, 'Postleitzahl'), ANNA.postcode);
  await type(field(li, 'Ort'), ANNA.city);
}

async function toIssue(root: HTMLElement) {
  await submit(root, 'Weiter');
  await until(() => root.textContent!.includes('Schritt 2 von 3'));
}

async function tickAndIssue(root: HTMLElement) {
  for (const b of root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')) if (!b.checked) await click(b);
  await submit(root, 'Ausstellen');
}

describe('the year-end run: preview', () => {
  it('shows numbers, ready by kind and source, the list of missing addresses and the skipped', async () => {
    setUp();
    const app = await openRun();
    expect(server.callsTo('POST', '/api/receipts/runs/preview').map((c) => c.body)).toEqual([{ year: 2026 }]);
    const text = plain(app.text());
    // anna 50+20, bernd 10, clara 15, erika 120, gone 7
    expect(text).toContain('Spender5');
    expect(text).toContain('Zuwendungen6');
    expect(text).toContain('Summe222,00 €');
    expect(text).toContain('Bereit (2)');
    expect(text).toContain('2 × Einzelbestätigung');
    expect(text).toContain('1 × Anschrift aus den Spenderdaten');
    expect(text).toContain('1 × Anschrift aus dem Mitgliederverzeichnis');
    expect(text).toContain('Anschrift fehlt (2)');
    expect(text).toContain('Anna Ahorn');
    expect(text).toContain('Clara Ceder');
    expect(text).toContain(`Übersprungen (1)`);
    expect(text).toContain(`${de('donors.blocked')}: ${de('error.code.donor_blocked')}`);
    // The forms are closed; the country defaults to DE.
    const li = await missingEntry(app.container, 'Clara Ceder');
    expect(field(li, 'Land').value).toBe('DE');
    // Nothing of the names in the query cache.
    expect(JSON.stringify(app.client.getQueryCache().getAll().map((q) => q.state.data))).not.toContain('Clara Ceder');
    expect(JSON.stringify(app.client.getMutationCache().getAll().map((m) => m.state.data))).not.toContain('Clara Ceder');
  });

  it('the year defaults to the year before; changing it starts over', async () => {
    setUp();
    const app = await renderApp({ path: '/run' });
    const year = await eventually(() => field<HTMLSelectElement>(app.container, 'Jahr'));
    expect(year.value).toBe('2025');
    await submit(app.container, 'Vorschau erstellen');
    await until(() => app.text().includes('nichts auszustellen'));
    expect(server.callsTo('POST', '/api/receipts/runs/preview').map((c) => c.body)).toEqual([{ year: 2025 }]);
    await type(year, '2026');
    await until(() => app.path() === '/run?year=2026');
    expect(app.text()).not.toContain('nichts auszustellen');
  });

  it('issueLock: preview and issue are off with the reason', async () => {
    setUp();
    server.settings.backup_confirmed_at = null;
    const app = await renderApp({ path: '/run?year=2026' });
    const b = await eventually(() => button(app.container, 'Vorschau erstellen'));
    await until(() => b.hasAttribute('disabled'));
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toContain(de('lock.setup'));
    expect(server.callsTo('POST', /runs/)).toEqual([]);
  });

  it('issueLock arriving after the preview turns "Ausstellen" off with the reason', async () => {
    setUp();
    const app = await openRun();
    await toIssue(app.container);
    expect(button(app.container, 'Ausstellen').hasAttribute('disabled')).toBe(false);
    server.status = { state: 'expired', valid_until: '2026-03-01', warn_from: null, basis_id: 'ex-1' };
    await act(async () => {
      await app.client.invalidateQueries();
    });
    await until(() => button(app.container, 'Ausstellen').hasAttribute('disabled'));
    const b = button(app.container, 'Ausstellen');
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toContain(de('lock.exemption_expired'));
  });

  it('a half-filled form stops at its field with the focus and sends nothing', async () => {
    setUp();
    const app = await openRun();
    const li = await missingEntry(app.container, 'Anna Ahorn');
    await type(field(li, 'Ort'), 'Chemnitz');
    await submit(app.container, 'Weiter');
    expect(field(li, 'Straße und Hausnummer').getAttribute('aria-invalid')).toBe('true');
    await until(() => document.activeElement === field(li, 'Straße und Hausnummer'));
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(server.callsTo('POST', '/api/receipts/runs')).toEqual([]);
  });

  it('"Abbrechen" before issuing drops the preview and what was typed', async () => {
    setUp();
    const app = await openRun();
    await enterAnna(app.container);
    await toIssue(app.container);
    await click(button(app.container, 'Abbrechen'));
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(app.text()).not.toContain('Anna Ahorn');
    expect(queryButton(app.container, 'Weiter')).toBeUndefined();
    expect(server.callsTo('POST', '/api/receipts/runs')).toEqual([]);
  });
});

describe('the year-end run: issuing', () => {
  it('sends confirm only with both boxes and manual only for complete forms, never for ready donors', async () => {
    setUp();
    const app = await openRun();
    await enterAnna(app.container);
    await toIssue(app.container);
    expect(document.activeElement?.textContent).toBe('Schritt 2 von 3: Ausstellen');
    expect(plain(app.text())).toContain('3 Spender bekommen eine Bestätigung, davon 1 mit Anschrift von Hand; 2 werden übersprungen.');
    expect(app.text()).toContain(de('issue.liability'));
    await submit(app.container, 'Ausstellen');
    expect(server.callsTo('POST', '/api/receipts/runs')).toEqual([]);
    const boxes = app.container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]');
    expect([...boxes].map((b) => b.getAttribute('aria-invalid'))).toEqual(['true', 'true']);
    await click(boxes[0]);
    await submit(app.container, 'Ausstellen');
    expect(server.callsTo('POST', '/api/receipts/runs')).toEqual([]);
    await click(boxes[1]);
    await submit(app.container, 'Ausstellen');
    await until(() => app.text().includes('Schritt 3 von 3'));
    expect(server.callsTo('POST', '/api/receipts/runs').map((c) => c.body)).toEqual([
      { year: 2026, confirm: true, liability_ack: true, manual: { 'donor-anna': ANNA } },
    ]);
    expect(app.text()).toContain('3 Bestätigungen ausgestellt.');
    // Clara stayed empty: skipped with the text of the README.
    expect(plain(app.text())).toContain(`Clara Ceder: ${de('error.code.address_missing')}`);
  });

  it('goes on while remaining > 0, sums up the parts and dedupes the skipped', async () => {
    setUp();
    server.runBatch = 2;
    const app = await openRun();
    await enterAnna(app.container);
    await toIssue(app.container);
    await tickAndIssue(app.container);
    await until(() => app.text().includes('Schritt 3 von 3'));
    const runs = server.callsTo('POST', '/api/receipts/runs');
    expect(runs).toHaveLength(2);
    expect(runs[1]!.body).toEqual(runs[0]!.body);
    expect(app.text()).toContain('3 Bestätigungen ausgestellt.');
    expect([...app.text().matchAll(/Clara Ceder/g)]).toHaveLength(1);
    expect(app.text()).not.toContain('Fortsetzen');
  });

  it('makes at most 20 calls, then offers "Fortsetzen"', async () => {
    setUp();
    for (let i = 0; i < 25; i++) {
      const id = `donor-x${String(i).padStart(2, '0')}`;
      server.addDonor({ id, kind: 'external', name: `Extern ${i}` }, { street: 'Weg 1', postcode: '09111', city: 'Chemnitz', country: null });
      server.addDonation({ id: `don-x${i}`, donor_id: id, received_on: '2026-05-05', amount_cents: 100 });
    }
    server.runBatch = 1;
    const app = await openRun();
    await toIssue(app.container);
    await tickAndIssue(app.container);
    await until(() => app.text().includes('Schritt 3 von 3'), { timeout: 15000 });
    expect(server.callsTo('POST', '/api/receipts/runs')).toHaveLength(20);
    expect(app.text()).toContain('20 Bestätigungen ausgestellt.');
    expect(app.text()).toContain('Angehalten. 7 Spender sind noch nicht geprüft');
    await click(button(app.container, 'Fortsetzen'));
    await until(() => app.text().includes('27 Bestätigungen ausgestellt.'), { timeout: 15000 });
    expect(server.callsTo('POST', '/api/receipts/runs')).toHaveLength(27);
  });

  it('"Anhalten" prevents the next call', async () => {
    setUp();
    server.runBatch = 1;
    const app = await openRun();
    await toIssue(app.container);
    let release!: () => void;
    server.hold = new Promise<void>((r) => (release = r));
    await tickAndIssue(app.container);
    await until(() => app.text().includes('Stelle aus … Teil 1 von höchstens 20'));
    expect(app.container.querySelector('[role="status"][aria-live="polite"]')?.textContent).toContain('Teil 1');
    await click(button(app.container, 'Anhalten'));
    server.hold = null;
    release();
    await until(() => app.text().includes('Schritt 3 von 3'));
    expect(server.callsTo('POST', '/api/receipts/runs')).toHaveLength(1);
    expect(app.text()).toContain('1 Bestätigung ausgestellt.');
    expect(app.text()).toContain('Angehalten.');
    expect(queryButton(app.container, 'Fortsetzen')).toBeDefined();
  });

  it('stopped shows the text of its code and "Fortsetzen" carries on', async () => {
    setUp();
    server.runBatch = 1;
    server.stopNext = 'busy';
    const app = await openRun();
    await toIssue(app.container);
    await tickAndIssue(app.container);
    await until(() => app.text().includes('Schritt 3 von 3'));
    expect(server.callsTo('POST', '/api/receipts/runs')).toHaveLength(1);
    expect(app.text()).toContain(`Der Lauf wurde angehalten: ${de('error.code.busy')}`);
    await click(button(app.container, 'Fortsetzen'));
    await until(() => !app.text().includes('Fortsetzen'));
    expect(app.text()).toContain('2 Bestätigungen ausgestellt.');
  });

  it('names address_ignored for a member the core knew after all', async () => {
    setUp();
    const app = await openRun();
    await enterAnna(app.container);
    await toIssue(app.container);
    server.coreAddresses.add('m-anna');
    await tickAndIssue(app.container);
    await until(() => app.text().includes('Schritt 3 von 3'));
    expect(plain(app.text())).toContain(`Anna Ahorn: ${de('hint.address_ignored')}`);
  });
});

describe('the year-end run: printing', () => {
  it('prints in blocks of 50, one window per click, opened before the call', async () => {
    setUp();
    server.addresses.set('donor-erika', null);
    for (let i = 0; i < 120; i++) {
      const id = `donor-x${String(i).padStart(3, '0')}`;
      server.addDonor({ id, kind: 'external', name: `Extern ${i}` }, { street: 'Weg 1', postcode: '09111', city: 'Chemnitz', country: null });
      server.addDonation({ id: `don-x${i}`, donor_id: id, received_on: '2026-05-05', amount_cents: 100 });
    }
    server.coreAddresses.clear();
    const app = await openRun();
    await toIssue(app.container);
    await tickAndIssue(app.container);
    await until(() => app.text().includes('120 Bestätigungen ausgestellt.'));
    const blocks = [...app.container.querySelectorAll('button')].filter((b) => b.textContent?.startsWith('Drucken: Nr.'));
    expect(blocks.map((b) => b.textContent)).toEqual([
      'Drucken: Nr. 2026-0003 bis 2026-0052 (50)',
      'Drucken: Nr. 2026-0053 bis 2026-0102 (50)',
      'Drucken: Nr. 2026-0103 bis 2026-0122 (20)',
    ]);
    for (const b of blocks) await click(b);
    await until(() => server.callsTo('POST', '/api/receipts/print').length === 3);
    const prints = server.callsTo('POST', '/api/receipts/print').map((c) => c.body as { ids: string[]; confirm: boolean });
    expect(prints.map((p) => p.ids.length)).toEqual([50, 50, 20]);
    expect(prints.every((p) => p.confirm)).toBe(true);
    expect(new Set(prints.flatMap((p) => p.ids)).size).toBe(120);
    const posts = server.calls.filter((c) => c.method === 'POST').length;
    expect(printing.postsAtOpen).toEqual([posts - 3, posts - 2, posts - 1]);
    expect(await printing.blobs[0]!.text()).toContain('Original 2026-0003');
    // The skipped stand with the text of their reason.
    expect(plain(app.text())).toContain(`Erika Muster: ${de('error.code.address_missing')}`);
    expect(plain(app.text())).toContain(`Anna Ahorn: ${de('error.code.address_missing')}`);
  });
});

describe('the year-end run: rights', () => {
  it('without spenden.bestaetigen neither the button on /receipts nor the page', async () => {
    setUp([RIGHT_READ, RIGHT_MANAGE]);
    const receipts = await renderApp({ path: '/receipts' });
    await until(() => receipts.text().includes('2026-0002'));
    expect(queryButton(receipts.container, 'Jahreslauf')).toBeUndefined();
    expect(queryButton(receipts.container, 'Nummernliste')).toBeDefined();
    const run = await renderApp({ path: '/run?year=2026' });
    await until(() => run.text().includes('Kein Zugriff'));
    expect(run.text()).toContain(de('run.noAccess'));
    expect(server.callsTo('POST', /runs/)).toEqual([]);
  });

  it('with spenden.bestaetigen the button leads to the run of the year before', async () => {
    setUp();
    const app = await renderApp({ path: '/receipts' });
    await click(await eventually(() => button(app.container, 'Jahreslauf')));
    expect(app.path()).toBe('/run?year=2025');
    await until(() => app.text().includes('Schritt 1 von 3'));
    expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Bestätigungen');
  });
});

describe('addPart', () => {
  it('sums issued, keeps the last code of a skipped donor and drops the ones issued later', () => {
    const empty: RunTotals = { issued: [], skipped: new Map(), warnings: [], remaining: 0 };
    const a = addPart(empty, {
      year: 2026,
      issued: [{ id: 'r2', number: '2026-0002', donor_id: 'b', kind: 'SINGLE_MONEY' }],
      skipped: [{ donor_id: 'c', code: 'address_missing' }, { donor_id: 'd', code: 'busy' }],
      warnings: [{ donor_id: 'b', code: 'address_ignored' }],
      remaining: 2,
    });
    const b = addPart(a, {
      year: 2026,
      issued: [{ id: 'r1', number: '2026-0001', donor_id: 'd', kind: 'COLLECTIVE' }],
      skipped: [{ donor_id: 'c', code: 'address_missing' }],
      warnings: [{ donor_id: 'b', code: 'address_ignored' }],
      remaining: 0,
      stopped: 'busy',
    });
    expect(b.issued.map((r) => r.number)).toEqual(['2026-0001', '2026-0002']);
    expect([...b.skipped]).toEqual([['c', 'address_missing']]);
    expect(b.warnings).toHaveLength(1);
    expect(b.remaining).toBe(0);
    expect(b.stopped).toBe('busy');
  });
});
