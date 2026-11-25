import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { fill, fillReceipts } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, controls, eventually, field, menu, plain, renderApp, type, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { setWide } from './test/setup';
import { type NumberList, RIGHT_READ } from './types';

const de = createI18n('de').t;
let server: FakeServer;
let printing: Printing;

function setUp() {
  server = new FakeServer();
  server.rights = [RIGHT_READ];
  fill(server);
  fillReceipts(server);
  printing = stubPrinting(() => server);
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => {
  vi.useRealTimers();
});

const LIST: NumberList = {
  year: 2026,
  chain: { state: 'complete', broken_at: '', copies_checked: true },
  rows: [
    { receipt: { number: '2026-0001', issued_on: '2026-03-01', kind: 'SINGLE_MONEY', state: 'REVOKED', total_cents: 5000, replaces: null, replaced_by: '2026-0005' } },
    { gap: { from: '2026-0002', to: '2026-0004', explained: true, next: '2026-0005', set_at: '2026-03-12T09:00:00Z' } },
    { receipt: { number: '2026-0005', issued_on: '2026-03-13', kind: 'COLLECTIVE', state: 'ISSUED', total_cents: 7000, replaces: '2026-0001', replaced_by: null } },
    { gap: { from: '2026-0006', to: '2026-0006', explained: false, next: null, set_at: null } },
  ],
};

describe('the list of numbers', () => {
  for (const wide of [false, true]) {
    it(`shows rows and gaps, the chain complete, with only spenden.lesen (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      setUp();
      server.numberList = structuredClone(LIST);
      const app = await renderApp({ path: '/receipts' });
      await click(await eventually(() => button(app.container, 'Nummernliste')));
      expect(app.path()).toBe('/numbers?year=2026');
      await until(() => app.text().includes('2026-0005'));
      const text = plain(app.text());
      for (const s of [
        '2026-0001',
        'widerrufen und ersetzt',
        'Einzelbestätigung',
        '50,00 €',
        'Lücke nach Wiederherstellung (nächste Nummer ab 2026-0005, gesetzt am 12.03.2026)',
        '2026-0002 – 2026-0004',
        'Sammelbestätigung',
        'gültig',
        'Lücke ohne Erklärung',
      ]) {
        expect(text).toContain(s);
      }
      expect(text).toContain(wide ? '2026-0001' : 'ersetzt durch Nr. 2026-0005');
      expect(text).toContain(de('numbers.complete'));
      expect(app.container.querySelector('[role="alert"]')).toBeNull();
      expect(text).not.toContain(de('numbers.copiesUnchecked'));
      expect(app.container.querySelector('vos-nav a[aria-current="page"]')?.textContent).toBe('Bestätigungen');
      // Only reading: nothing to change, printing is reading too.
      expect(controls(app.container).filter((c) => /widerruf|ausstellen|ersatz/i.test(c))).toEqual([]);
      expect(server.callsTo('GET', '/api/receipts/numbers?year=2026')).toHaveLength(1);
    });
  }

  it('a broken chain is an alert with broken_at and the help', async () => {
    setUp();
    server.numberList = { ...structuredClone(LIST), chain: { state: 'broken', broken_at: '2026-0006', copies_checked: true } };
    const app = await renderApp({ path: '/numbers?year=2026' });
    const alert = await eventually(() => {
      const a = app.container.querySelector('[role="alert"]');
      if (!a) throw new Error('no alert');
      return a;
    });
    expect(alert.textContent).toContain('Nr. 2026-0006');
    expect(alert.querySelector('a[href="https://verein.example/hilfe/spenden-bestaetigungen#nummernliste"]')).not.toBeNull();
    expect(app.text()).not.toContain(de('numbers.complete'));
  });

  it('copies not checked is a note of its own', async () => {
    setUp();
    server.numberList = { ...structuredClone(LIST), chain: { state: 'complete', broken_at: '', copies_checked: false } };
    const app = await renderApp({ path: '/numbers?year=2026' });
    await until(() => app.text().includes(de('numbers.copiesUnchecked')));
    expect(app.text()).toContain(de('numbers.complete'));
    expect(app.container.querySelector('[role="alert"]')).toBeNull();
  });

  it('an empty year says so; the year comes from the select', async () => {
    setUp();
    const app = await renderApp({ path: '/numbers?year=2026' });
    await until(() => app.text().includes('2026-0002'));
    await type(field<HTMLSelectElement>(app.container, 'Jahr'), '2025');
    await until(() => app.text().includes('Keine Bestätigungen in 2025.'));
    expect(server.callsTo('GET', '/api/receipts/numbers?year=2025')).toHaveLength(1);
  });

  it('"Drucken" opens numbers/print per GET as blob in a window opened before', async () => {
    setUp();
    const app = await renderApp({ path: '/numbers?year=2026' });
    await until(() => app.text().includes('2026-0002'));
    const before = server.calls.length;
    await click(button(app.container, 'Drucken'));
    await until(() => printing.urls.length === 1);
    expect(printing.callsAtOpen).toEqual([before]);
    expect(server.callsTo('GET', '/api/receipts/numbers/print?year=2026')).toHaveLength(1);
    expect(server.calls.filter((c) => c.method !== 'GET')).toEqual([]);
    expect(await printing.blobs[0]!.text()).toContain('Nummernliste 2026');
    await until(() => app.text().includes(de('numbers.done')));
  });

  it('is in the menu under Bestätigungen', async () => {
    setUp();
    const app = await renderApp({ path: '/' });
    await until(() => !!app.container.querySelector('vos-nav'));
    await menu(app.container, 'Bestätigungen');
    await click(await eventually(() => button(app.container, 'Nummernliste')));
    await until(() => app.text().includes(de('numbers.intro')));
  });
});
