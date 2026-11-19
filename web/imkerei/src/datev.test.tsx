import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, field, renderApp, submit, type, unmountAll, until } from './test/helpers';
import { SalesFake } from './test/sales-server';
import { setOnline } from './test/setup';
import { RIGHT_READ, RIGHT_SALES, RIGHT_WRITE, type SaleLine } from './types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 26 October 2026, 11:00 local. */
const NOW = new Date('2026-10-26T10:00:00.000Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

function seed() {
  const server = new FakeServer().install();
  server.me = { ...server.me, rights: [RIGHT_READ, RIGHT_WRITE, RIGHT_SALES] };
  const sales = new SalesFake(server).install();
  return { server, sales };
}

const line: SaleLine = {
  id: 'l1',
  position: 1,
  itemId: 'p-honey',
  description: 'Frühtracht',
  unit: 'pcs',
  quantity: 1,
  unitPriceCents: 650,
  vatRateBp: 700,
  lotNumber: null,
  grossCents: 650,
};

const datevLink = (root: ParentNode) => root.querySelector<HTMLAnchorElement>('a[href^="/api/sales/datev"], a[aria-disabled="true"]');

describe('DATEV export on the list', () => {
  it('shows the link only when selling commercially, for the period of the list, with the gifts it leaves out', async () => {
    const { sales } = seed();
    sales.sale({ date: '2026-10-05T10:00:00.000Z', payment: 'CASH', lines: [line] });
    sales.sale({ date: '2026-10-06T10:00:00.000Z', payment: 'NONE', channel: 'GIFT', lines: [line] });
    let app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('B2026-00002'));
    expect(app.text()).not.toContain('DATEV-Export');
    expect(datevLink(app.container)).toBeNull();
    unmountAll();

    sales.commercial = true;
    app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('DATEV-Export'));
    const link = datevLink(app.container)!;
    const url = new URL(link.href);
    expect(url.pathname).toBe('/api/sales/datev');
    expect(url.searchParams.get('from')).toBe('2026-09-30T22:00:00.000Z');
    expect(url.searchParams.get('to')).toBe('2026-10-26T22:59:59.999Z');
    expect(link.hasAttribute('download')).toBe(true);
    expect(app.text()).toContain('1 Verkauf ohne Bezahlung (Geschenk, Eigenverbrauch) ist nicht im DATEV-Export');

    await type(field<HTMLInputElement>(app.container, 'Von'), '2025-12-01');
    await until(() => app.text().includes('höchstens ein Kalenderjahr'));
    expect(app.container.querySelector('a[href^="/api/sales/datev"]')).toBeNull();
  });

  it('without network the link is off and says why', async () => {
    const { sales } = seed();
    sales.commercial = true;
    const app = await renderApp({ path: '/sales/list', language: 'en' });
    await until(() => app.text().includes('DATEV export'));
    setOnline(false);
    await until(() => app.container.querySelector('a[aria-disabled="true"]') !== null);
    const links = [...app.container.querySelectorAll<HTMLAnchorElement>('a[aria-disabled="true"]')];
    const datev = links.find((a) => a.textContent === 'DATEV export')!;
    expect(datev.hasAttribute('href')).toBe(false);
    expect(document.getElementById(datev.getAttribute('aria-describedby')!)?.textContent).toMatch(/network/i);
  });
});

describe('DATEV settings', () => {
  it('presets the accounts with "bitte prüfen" until they are saved as checked', async () => {
    const { sales } = seed();
    const app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Kontenrahmen'));
    expect(app.text()).toContain('Vorbelegt – bitte mit dem Steuerbüro prüfen.');
    expect(field(app.container, 'Kasse (bar)').value).toBe('1000');
    expect(field(app.container, 'Erlöse 7 %').value).toBe('8300');

    await type(field(app.container, 'Kasse (bar)'), '100');
    await type(field(app.container, 'Beraternummer (freiwillig)'), '12');
    await submit(app.container, 'Konten geprüft, speichern');
    expect(app.text()).toContain('Bitte genau 4 Ziffern eingeben.');
    expect(app.text()).toContain('Bitte eine Zahl von 1001 bis 9999999 eingeben oder leer lassen.');
    expect(sales.calls).not.toContain('PUT /api/sales/datev/settings');

    await type(field(app.container, 'Kasse (bar)'), '1001');
    await type(field(app.container, 'Beraternummer (freiwillig)'), '4711');
    await submit(app.container, 'Konten geprüft, speichern');
    await until(() => sales.datev.confirmed);
    expect(sales.datev).toMatchObject({ chart: 'SKR03', advisorNumber: 4711, clientNumber: null, accounts: { cash: '1001', bank: '1200' } });
    await until(() => app.text().includes('Gespeichert.'));
    expect(app.text()).not.toContain('bitte mit dem Steuerbüro prüfen');
    expect(app.text()).toContain('Die Konten sind geprüft.');
    expect(field(app.container, 'Kasse (bar)').value).toBe('1001');
  });

  it('a new chart puts the accounts back to its defaults and asks to check them again', async () => {
    const { sales } = seed();
    sales.datev = { ...sales.datev, confirmed: true, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Die Konten sind geprüft.'));
    await type(field<HTMLSelectElement>(app.container, 'Kontenrahmen'), 'SKR04');
    await until(() => app.text().includes('Alle Konten stehen wieder auf den Vorgaben von SKR04'));
    expect(field(app.container, 'Kasse (bar)').value).toBe('1600');
    expect(field(app.container, 'Erlöse 19 %').value).toBe('4400');
    expect(app.text()).toContain('Vorbelegt – bitte mit dem Steuerbüro prüfen.');
    expect(sales.datev.confirmed).toBe(false);
  });

  it('without network nothing can be saved', async () => {
    seed();
    const app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Kontenrahmen'));
    setOnline(false);
    await until(() => (button(app.container, 'Konten geprüft, speichern') as HTMLButtonElement).disabled);
    expect(field<HTMLSelectElement>(app.container, 'Kontenrahmen').disabled).toBe(true);
  });
});
