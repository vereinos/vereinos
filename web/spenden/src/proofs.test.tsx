import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from './i18n';
import { canProve } from './lib/receipts';
import { fill, fillReceipts } from './test/data';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, openDialog, plain, renderApp, submit, until } from './test/helpers';
import { type Printing, stubPrinting } from './test/print';
import { setWide } from './test/setup';
import { type Donation, RIGHT_CONFIRM, RIGHT_MANAGE, RIGHT_READ } from './types';

const de = createI18n('de').t;
let server: FakeServer;
let printing: Printing;

function setUp(rights = [RIGHT_READ, RIGHT_CONFIRM]) {
  server = new FakeServer();
  server.rights = rights;
  fill(server);
  fillReceipts(server);
  printing = stubPrinting(() => server);
  return server;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
});
afterEach(() => {
  vi.useRealTimers();
});

function labelled(root: ParentNode, label: string): HTMLElement | undefined {
  return [...root.querySelectorAll<HTMLElement>('button')].find((e) => plain(e.getAttribute('aria-label') ?? '') === label);
}

const proveX = 'Vereinfachter Nachweis für die Zuwendung vom 10.07.2026 über ';

describe('the action "Vereinfachter Nachweis"', () => {
  const cases: [string, Partial<Donation>, string[], boolean][] = [
    ['transfer at the limit', { method: 'TRANSFER', amount_cents: 30000 }, [RIGHT_READ, RIGHT_CONFIRM], true],
    ['direct debit', { method: 'DEBIT', amount_cents: 1000 }, [RIGHT_READ, RIGHT_CONFIRM], true],
    ['cash paid in at a bank', { method: 'BANK_DEPOSIT', amount_cents: 1000 }, [RIGHT_READ, RIGHT_CONFIRM], true],
    ['one cent over the limit', { method: 'TRANSFER', amount_cents: 30001 }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['cash to the club', { method: 'CASH', amount_cents: 1000 }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['other method', { method: 'OTHER', amount_cents: 1000 }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['in a receipt', { covered: { kind: 'receipt', id: 'rec-1', number: '2026-0001' } }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['in a proof', { covered: { kind: 'proof', id: 'p-1' } }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['not receiptable', { receiptable: false, consideration: true, notice: 'sponsoring' }, [RIGHT_READ, RIGHT_CONFIRM], false],
    ['without spenden.bestaetigen', { method: 'TRANSFER', amount_cents: 1000 }, [RIGHT_READ, RIGHT_MANAGE], false],
  ];
  it.each(cases)('%s', async (_, change, rights, shown) => {
    setUp(rights);
    const d = server.addDonation({ id: 'don-x', donor_id: 'donor-erika', received_on: '2026-07-10', method: 'TRANSFER', amount_cents: 1000, ...change });
    expect(canProve(d)).toBe(rights.includes(RIGHT_CONFIRM) ? shown : true);
    for (const path of ['/', '/donor?id=donor-erika']) {
      const app = await renderApp({ path });
      await until(() => app.text().includes('10.07.2026'));
      await until(() => app.text().includes('Jugendarbeit'));
      const amount = plain(new Intl.NumberFormat('de', { style: 'currency', currency: 'EUR' }).format(d.amount_cents / 100));
      expect(!!labelled(app.container, `${proveX}${amount}`), path).toBe(shown);
    }
  });

  it('the cards show it too, and it is off with the reason while issuing is locked', async () => {
    setWide(false);
    setUp();
    server.settings.key_state = 'key_unavailable';
    server.addDonation({ id: 'don-x', donor_id: 'donor-erika', received_on: '2026-07-10', amount_cents: 1000 });
    const app = await renderApp({ path: '/' });
    const b = await eventually(() => labelled(app.container, `${proveX}10,00 €`)!);
    await until(() => b.hasAttribute('disabled'));
    expect(document.getElementById(b.getAttribute('aria-describedby')!)?.textContent).toContain(de('lock.key_unavailable'));
  });
});

describe('issuing a simplified proof', () => {
  it('preview, then confirm only after the box; then the chip and the duplicate', async () => {
    setUp();
    const app = await renderApp({ path: '/' });
    // don-1: Anna, 01.02.2026, 50,00 € by transfer.
    await click(await eventually(() => labelled(app.container, 'Vereinfachter Nachweis für die Zuwendung vom 01.02.2026 über 50,00 €')!));
    const d = openDialog();
    expect(d.textContent).toContain(de('proof.explain'));
    expect(d.textContent).toContain('Schritt 1 von 2');
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes('Schritt 2 von 2'));
    expect(printing.postsAtOpen).toEqual([0]);
    expect(printing.window.opener).toBeNull();
    expect(server.callsTo('POST', '/api/simple-proofs/preview').map((c) => c.body)).toEqual([{ donation_id: 'don-1' }]);
    expect(await printing.blobs[0]!.text()).toContain('Vorschau');
    await submit(d, 'Ausstellen');
    expect(server.callsTo('POST', '/api/simple-proofs')).toEqual([]);
    expect(d.querySelector('input[type="checkbox"]')!.getAttribute('aria-invalid')).toBe('true');
    await click(d.querySelector('input[type="checkbox"]'));
    await submit(d, 'Ausstellen');
    await until(() => app.text().includes('Vereinfachter Nachweis ausgestellt.'));
    expect(server.callsTo('POST', '/api/simple-proofs').map((c) => c.body)).toEqual([{ donation_id: 'don-1', confirm: true }]);
    expect(printing.postsAtOpen).toEqual([0, 1]);
    expect(await printing.blobs[1]!.text()).toContain('Prüfwert');
    await until(() => app.text().includes(de('donations.state.proven')));
    expect(de('donations.state.proven')).toContain('Nachweis');
    expect(labelled(app.container, 'Vereinfachter Nachweis für die Zuwendung vom 01.02.2026 über 50,00 €')).toBeUndefined();
    expect(labelled(app.container, 'Bestätigung ausstellen für die Zuwendung vom 01.02.2026 über 50,00 €')).toBeUndefined();

    await click(labelled(app.container, 'Zweitschrift des Nachweises für die Zuwendung vom 01.02.2026 über 50,00 €'));
    const r = openDialog();
    await click(button(r, 'Drucken'));
    await until(() => server.callsTo('POST', /^\/api\/simple-proofs\/proof-\d+\/print$/).length === 1);
    expect(server.callsTo('POST', /print$/)[0]!.body).toEqual({ confirm: true });
    await until(() => app.text().includes(de('proof.reprintDone')));
    expect(await printing.blobs[2]!.text()).toContain('Zweitschrift');
  });

  it('the duplicate is never locked', async () => {
    setUp();
    server.settings.restore_pending = true;
    server.settings.restored_at = '2026-11-20T10:00:00Z';
    server.addProof({ id: 'p-1', donation_id: 'don-1' });
    const app = await renderApp({ path: '/donor?id=donor-anna' });
    const b = await eventually(() => labelled(app.container, 'Zweitschrift des Nachweises für die Zuwendung vom 01.02.2026 über 50,00 €')!);
    expect(b.hasAttribute('disabled')).toBe(false);
    await click(b);
    await click(button(openDialog(), 'Drucken'));
    await until(() => server.callsTo('POST', '/api/simple-proofs/p-1/print').length === 1);
  });

  it('says the codes of the README, e.g. over_limit', async () => {
    setUp();
    server.failNext('POST', /simple-proofs\/preview$/, 409, 'over_limit');
    const app = await renderApp({ path: '/' });
    await click(await eventually(() => labelled(app.container, 'Vereinfachter Nachweis für die Zuwendung vom 01.02.2026 über 50,00 €')!));
    const d = openDialog();
    await submit(d, 'Vorschau öffnen');
    await until(() => d.textContent!.includes(de('error.code.over_limit')));
    expect(printing.window.close).toHaveBeenCalled();
  });
});

describe('the proofs on /receipts', () => {
  for (const wide of [false, true]) {
    it(`lists the proofs of the year with day, donor and check value (${wide ? 'table' : 'cards'})`, async () => {
      setWide(wide);
      setUp();
      server.addProof({ id: 'p-1', donation_id: 'don-1', issued_on: '2026-03-05', sha256_prefix: '0a1b2c3d4e5f' });
      const app = await renderApp({ path: '/receipts' });
      await until(() => app.text().includes('0a1b2c3d4e5f'));
      const text = plain(app.text());
      expect(text).toContain('Vereinfachte Nachweise 2026');
      expect(text).toContain('05.03.2026');
      expect(text).toContain('Mitglied');
      expect(server.callsTo('GET', '/api/simple-proofs?year=2026')).toHaveLength(1);
      await click(labelled(app.container, 'Zweitschrift des Nachweises vom 05.03.2026 für Mitglied'));
      await click(button(openDialog(), 'Drucken'));
      await until(() => server.callsTo('POST', '/api/simple-proofs/p-1/print').length === 1);
    });
  }

  it('says when a year has none; with only spenden.lesen there is no action', async () => {
    setUp([RIGHT_READ]);
    server.addProof({ id: 'p-1', donation_id: 'don-1', issued_on: '2026-03-05' });
    const app = await renderApp({ path: '/receipts' });
    await until(() => app.text().includes('abcdef123456'));
    expect([...app.container.querySelectorAll('button')].filter((b) => /zweitschrift/i.test(b.getAttribute('aria-label') ?? b.textContent ?? ''))).toEqual([]);
    const empty = await renderApp({ path: '/receipts?year=2025' });
    await until(() => empty.text().includes('Keine vereinfachten Nachweise in 2025.'));
  });
});
