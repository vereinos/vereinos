import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { canProve, openYears } from './lib/receipts';
import { fill, fillReceipts } from './test/data';
import { FakeServer } from './test/fake-server';
import { answer, button, click, eventually, field, openDialog, plain, question, queryButton, renderApp, submit, type, until } from './test/helpers';
import { setWide } from './test/setup';
import type { Donation, InKind } from './types';

const de = createI18n('de').t;
const Q_CONS = de('question.consideration');
const Q_KIND = de('donation.form.kind');
const Q_BUSINESS = de('inKind.business');
const Q_UNDER = de('inKind.underYear');
const Q_DOCS = de('inKind.documents');

const MOWER: InKind = {
  description: 'Rasenmäher mit Benzinmotor',
  age: '2 Jahre',
  condition: 'gebraucht, voll funktionsfähig',
  valuation_note: null,
  business_assets: false,
  held_under_year: false,
  purchase_price_cents: null,
  valuation_basis: 'COMPARISON',
  valuation_present: true,
  not_service: true,
};

/** Erika's gift in kind of 01.04.2026, worth 80,00 €, open for a receipt. */
function addItem(server: FakeServer, extra: Partial<Donation> = {}) {
  return server.addDonation({ id: 'don-ik', donor_id: 'donor-erika', kind: 'IN_KIND', method: 'OTHER', received_on: '2026-04-01', amount_cents: 8000, in_kind: MOWER, ...extra });
}

async function openEntry(path = '/') {
  const app = await renderApp({ path });
  await click(await eventually(() => button(app.container, 'Zuwendung erfassen')));
  return { app, d: openDialog() };
}

async function pickKind(d: HTMLElement, label: string) {
  await click([...question(d, Q_KIND).querySelectorAll('label')].find((l) => l.textContent?.trim() === label)?.querySelector('input'));
}

/** Everything of a gift in kind from private assets with documents, held for longer than a year. */
async function fillItem(d: HTMLElement, value = '80') {
  await type(field<HTMLSelectElement>(d, 'Spender'), 'donor-erika');
  await pickKind(d, 'Sache');
  await answer(d, Q_BUSINESS, false);
  await click(field(d, de('inKind.notService')));
  await type(field(d, de('inKind.description')), '  Rasenmäher mit Benzinmotor ');
  await type(field(d, de('inKind.age')), '2 Jahre');
  await type(field(d, de('inKind.condition')), 'gebraucht, voll funktionsfähig');
  await answer(d, Q_UNDER, false);
  await type(field(d, de('donation.form.value')), value);
  await type(field<HTMLSelectElement>(d, de('inKind.basis')), 'COMPARISON');
  await answer(d, Q_DOCS, true);
  await answer(d, Q_CONS, false);
}

describe('the kind of a donation', () => {
  it('has none chosen beforehand; without it nothing is sent', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    expect(question(d, Q_KIND).querySelectorAll('input:checked')).toHaveLength(0);
    await type(field<HTMLSelectElement>(d, 'Spender'), 'donor-erika');
    await answer(d, Q_CONS, false);
    await submit(d, 'Erfassen');
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    expect(question(d, Q_KIND).getAttribute('aria-invalid')).toBe('true');
    expect(question(d, Q_KIND).textContent).toContain(de('donation.form.kindMissing'));
    await until(() => document.activeElement === question(d, Q_KIND).querySelector('input'));
  });

  it('for money there is no question on items and no "Wert"', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await pickKind(d, 'Geld');
    expect(() => question(d, Q_BUSINESS)).toThrow();
    expect(() => field(d, de('donation.form.value'))).toThrow();
    expect(field<HTMLSelectElement>(d, 'Zahlart')).toBeDefined();
  });
});

describe('entering a gift in kind', () => {
  it('marks every empty required field and focuses the first', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await type(field<HTMLSelectElement>(d, 'Spender'), 'donor-erika');
    await pickKind(d, 'Sache');
    expect(() => field<HTMLSelectElement>(d, 'Zahlart')).toThrow();
    for (const q of [Q_BUSINESS, Q_UNDER, Q_DOCS]) expect(question(d, q).querySelectorAll('input:checked')).toHaveLength(0);
    await submit(d, 'Erfassen');
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    for (const q of [Q_BUSINESS, Q_UNDER, Q_DOCS]) expect(question(d, q).getAttribute('aria-invalid'), q).toBe('true');
    for (const l of ['inKind.description', 'inKind.age', 'inKind.condition', 'inKind.basis', 'inKind.notService', 'donation.form.value']) {
      expect(field(d, de(l)).getAttribute('aria-invalid'), l).toBe('true');
    }
    expect(d.textContent).toContain(de('inKind.notServiceMissing'));
    // The note is free unless the basis is "Sonstiges".
    expect(field(d, de('inKind.note')).getAttribute('aria-invalid')).toBeNull();
    await until(() => document.activeElement === question(d, Q_BUSINESS).querySelector('input'));
  });

  it('sends kind, the full in_kind and no method; an empty note is left out', async () => {
    const server = new FakeServer();
    fill(server);
    const { app, d } = await openEntry();
    await fillItem(d);
    expect(d.textContent).toContain(de('inKind.notServiceHint'));
    await submit(d, 'Erfassen');
    await until(() => server.callsTo('POST', '/api/donations').length === 1);
    const body = server.callsTo('POST', '/api/donations')[0]!.body as Record<string, unknown>;
    expect(body).toEqual({
      kind: 'IN_KIND',
      donor_id: 'donor-erika',
      received_on: '2026-11-24',
      amount_cents: 8000,
      earmark: null,
      consideration: false,
      in_kind: {
        description: 'Rasenmäher mit Benzinmotor',
        age: '2 Jahre',
        condition: 'gebraucht, voll funktionsfähig',
        business_assets: false,
        held_under_year: false,
        valuation_basis: 'COMPARISON',
        valuation_present: true,
        not_service: true,
      },
    });
    expect('method' in body).toBe(false);
    await until(() => app.text().includes('Zuwendung erfasst.'));
    await until(() => app.text().includes('Sache: Rasenmäher mit Benzinmotor'));
  });

  it('needs the note for "Sonstiges" and sends it', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await fillItem(d);
    await type(field<HTMLSelectElement>(d, de('inKind.basis')), 'OTHER');
    await submit(d, 'Erfassen');
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    expect(field(d, de('inKind.note')).getAttribute('aria-invalid')).toBe('true');
    await type(field(d, de('inKind.note')), 'Kleinanzeigen, drei Angebote');
    await submit(d, 'Erfassen');
    await until(() => server.callsTo('POST', '/api/donations').length === 1);
    expect(server.callsTo('POST', '/api/donations')[0]!.body).toMatchObject({ in_kind: { valuation_basis: 'OTHER', valuation_note: 'Kleinanzeigen, drei Angebote' } });
  });

  it('held under a year: the purchase price is required, a value above it never goes out', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await fillItem(d, '150');
    expect(() => field(d, de('inKind.price'))).toThrow();
    await answer(d, Q_UNDER, true);
    expect(question(d, Q_UNDER).textContent).toContain(de('inKind.underYearNotice'));
    const notice = d.querySelector(`#${CSS.escape(question(d, Q_UNDER).getAttribute('aria-describedby')!.split(' ')[1]!)}`);
    expect(notice?.textContent).toBe(de('inKind.underYearNotice'));
    await submit(d, 'Erfassen');
    expect(field(d, de('inKind.price')).getAttribute('aria-invalid')).toBe('true');
    await type(field(d, de('inKind.price')), '120');
    await submit(d, 'Erfassen');
    expect(server.callsTo('POST', '/api/donations')).toHaveLength(0);
    const value = field(d, de('donation.form.value'));
    expect(value.getAttribute('aria-invalid')).toBe('true');
    expect(d.textContent).toContain(de('error.code.value_above_cost'));
    await type(value, '120');
    await submit(d, 'Erfassen');
    await until(() => server.callsTo('POST', '/api/donations').length === 1);
    expect(server.callsTo('POST', '/api/donations')[0]!.body).toMatchObject({ amount_cents: 12000, in_kind: { held_under_year: true, purchase_price_cents: 12000 } });
  });

  it('puts a field error of the server at its field: 400 value_above_cost at the value', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await fillItem(d);
    server.failNext('POST', /^\/api\/donations$/, 400, 'value_above_cost', { field: 'amount_cents' });
    await submit(d, 'Erfassen');
    const value = field(d, de('donation.form.value'));
    await until(() => value.getAttribute('aria-invalid') === 'true');
    expect(value.parentElement!.textContent).toContain(de('error.code.value_above_cost'));
    expect(d.querySelector('[role="alert"]')).toBeNull();
    await until(() => document.activeElement === value);
    server.failNext('POST', /^\/api\/donations$/, 400, 'invalid', { field: 'in_kind.age' });
    await submit(d, 'Erfassen');
    await until(() => field(d, de('inKind.age')).getAttribute('aria-invalid') === 'true');
    expect(d.textContent).toContain(de('inKind.ageInvalid'));
  });

  it('shows the notices of business assets and missing documents; saved, the badge and no receipt', async () => {
    for (const [business, docs, notice] of [
      [true, true, 'in_kind_business_assets'],
      [false, false, 'in_kind_valuation_missing'],
    ] as const) {
      const server = new FakeServer();
      fill(server);
      const { app, d } = await openEntry();
      await fillItem(d);
      expect(d.textContent).not.toContain(de('inKind.businessNotice'));
      expect(d.textContent).not.toContain(de('inKind.documentsNotice'));
      await answer(d, Q_BUSINESS, business);
      await answer(d, Q_DOCS, docs);
      const q = question(d, business ? Q_BUSINESS : Q_DOCS);
      expect(q.textContent).toContain(de(business ? 'inKind.businessNotice' : 'inKind.documentsNotice'));
      expect(q.getAttribute('aria-describedby')!.split(' ')).toHaveLength(2);
      await submit(d, 'Erfassen');
      await until(() => app.text().includes(de(`notice.${notice}`)));
      await until(() => app.text().includes(de(`donations.state.notice.${notice}`)));
      const created = server.donations.at(-1)!;
      expect(created.receiptable).toBe(false);
      expect(queryButton(app.container, `Bestätigung ausstellen für die Zuwendung vom 24.11.2026 über 80,00 €`)).toBeUndefined();
    }
  });

  it('links its help page', async () => {
    const server = new FakeServer();
    fill(server);
    const { d } = await openEntry();
    await pickKind(d, 'Sache');
    expect(d.querySelector('a[href$="/hilfe/spenden-sachspende"]')?.textContent).toContain(de('inKind.help'));
  });
});

describe('a gift in kind in the list', () => {
  for (const wide of [false, true]) {
    it(`says "Sache" with its description, or that the details are locked (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      const server = new FakeServer();
      fill(server);
      addItem(server);
      server.addDonation({ id: 'don-locked', donor_id: 'donor-erika', kind: 'IN_KIND', method: 'OTHER', received_on: '2026-04-02', amount_cents: 3000, in_kind: null });
      const app = await renderApp({ path: '/' });
      await until(() => app.text().includes('Sache: Rasenmäher mit Benzinmotor'));
      expect(app.text()).toContain('Sache: Angaben gesperrt');
      expect(app.text()).not.toContain('sonstige');
      const page = await renderApp({ path: '/donor?id=donor-erika' });
      await until(() => page.text().includes('Sache: Rasenmäher mit Benzinmotor'));
      expect(page.text()).toContain('Sache: Angaben gesperrt');
    });
  }
});

describe('receipts and gifts in kind', () => {
  it('never offers a simplified proof or a collective year for an item', () => {
    const base = { receiptable: true, covered: null, received_on: '2025-04-01', amount_cents: 5000, method: 'TRANSFER' } as const;
    const money = { ...base, kind: 'MONEY' } as Donation;
    const item = { ...base, kind: 'IN_KIND' } as Donation;
    expect(canProve(money)).toBe(true);
    expect(canProve(item)).toBe(false);
    expect(openYears([item])).toEqual([]);
    expect(openYears([item, { ...money, received_on: '2026-01-01' }])).toEqual([2026]);
  });

  it('the donor page has no collective year that only has items', async () => {
    const server = new FakeServer();
    fill(server);
    addItem(server, { received_on: '2025-04-01' });
    const app = await renderApp({ path: '/donor?id=donor-erika' });
    await until(() => app.text().includes('Sache: Rasenmäher'));
    const years = [...field<HTMLSelectElement>(app.container, de('donor.collectiveYear')).options].map((o) => o.value);
    expect(years).toEqual(['2026']);
    expect(queryButton(app.container, `Vereinfachter Nachweis für die Zuwendung vom 01.04.2025 über 80,00 €`)).toBeUndefined();
  });

  it('409 not_money has a text of its own', () => {
    expect(de('error.code.not_money')).toBe('Ein vereinfachter Nachweis geht nur für Geld, das über eine Bank gezahlt wurde.');
  });
});

describe('issuing the receipt of a gift in kind', () => {
  let blobs: Blob[];
  beforeEach(() => {
    blobs = [];
    vi.stubGlobal(
      'open',
      vi.fn(() => ({ opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() })),
    );
    URL.createObjectURL = vi.fn((b: Blob) => {
      blobs.push(b);
      return `blob:https://spenden.example/${blobs.length}`;
    });
    URL.revokeObjectURL = vi.fn();
  });

  it('sends SINGLE_IN_KIND for preview and issue, with value and description in the dialog', async () => {
    const server = new FakeServer();
    fill(server);
    addItem(server);
    const app = await renderApp({ path: '/' });
    const label = 'Bestätigung ausstellen für die Zuwendung vom 01.04.2026 über 80,00 €';
    await click(await eventually(() => [...app.container.querySelectorAll('button')].find((b) => plain(b.getAttribute('aria-label') ?? '') === label)));
    const d = openDialog();
    expect(d.querySelector('h2')?.textContent).toBe(de('issue.titleInKind'));
    expect(plain(d.textContent!)).toContain('Sache vom 01.04.2026 im Wert von 80,00 €: Rasenmäher mit Benzinmotor');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    for (const b of d.querySelectorAll('input[type="checkbox"]')) await click(b);
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes('Bestätigung Nr. 2026-0001 ausgestellt.'));
    expect(server.callsTo('POST', '/api/receipts/preview').map((c) => c.body)).toEqual([{ donation_id: 'don-ik', kind: 'SINGLE_IN_KIND' }]);
    expect(server.callsTo('POST', '/api/receipts').map((c) => c.body)).toEqual([{ donation_id: 'don-ik', kind: 'SINGLE_IN_KIND', confirm: true, liability_ack: true }]);
    expect(server.receipts.at(-1)!.kind).toBe('SINGLE_IN_KIND');
  });

  it('a replacement takes the item as single receipt with SINGLE_IN_KIND, never in a year', async () => {
    const server = new FakeServer();
    fill(server);
    fillReceipts(server);
    addItem(server, { donor_id: 'donor-anna', received_on: '2025-04-01', member_obligation: false });
    server.coreAddresses.add('m-anna');
    const app = await renderApp({ path: '/receipts' });
    await click(await eventually(() => button(app.container, 'Ersatz ausstellen für Nr. 2026-0002')));
    const r = openDialog();
    await click([...r.querySelectorAll('label')].find((l) => l.textContent === de('issue.mode_collective'))!.querySelector('input'));
    expect([...field<HTMLSelectElement>(r, 'Jahr').options].map((o) => o.value)).toEqual(['', '2026']);
    await click([...r.querySelectorAll('label')].find((l) => l.textContent === de('issue.mode_single'))!.querySelector('input'));
    await type(field<HTMLSelectElement>(r, 'Zuwendung'), 'don-ik');
    await submit(r, 'Weiter');
    expect(r.querySelector('h2')?.textContent).toBe(de('issue.titleReplaceInKind', { number: '2026-0002' }));
    await submit(r, 'Vorschau öffnen');
    await until(() => server.callsTo('POST', '/api/receipts/preview').length === 1);
    expect(server.callsTo('POST', '/api/receipts/preview')[0]!.body).toEqual({ donation_id: 'don-ik', kind: 'SINGLE_IN_KIND', replaces_id: 'rec-2' });
  });

  it('money keeps its body without kind', async () => {
    const server = new FakeServer();
    fill(server);
    const app = await renderApp({ path: '/' });
    const label = 'Bestätigung ausstellen für die Zuwendung vom 15.03.2026 über 120,00 €';
    await click(await eventually(() => [...app.container.querySelectorAll('button')].find((b) => plain(b.getAttribute('aria-label') ?? '') === label)));
    const d = openDialog();
    expect(d.querySelector('h2')?.textContent).toBe(de('issue.titleSingle'));
    await submit(d, 'Vorschau öffnen');
    await until(() => server.callsTo('POST', '/api/receipts/preview').length === 1);
    expect(server.callsTo('POST', '/api/receipts/preview')[0]!.body).toEqual({ donation_id: 'don-2' });
  });
});
