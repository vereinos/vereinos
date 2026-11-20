import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeServer } from './test/fake-server';
import { button, click, eventually, field, queryButton, renderApp, submit, type, unmountAll, until } from './test/helpers';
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

/** Catches the download: the blob and the file name the page hands to the browser. */
function catchDownloads() {
  const saved: { name: string; blob: Blob }[] = [];
  const blobs = new Map<string, Blob>();
  const before = { createObjectURL: URL.createObjectURL, revokeObjectURL: URL.revokeObjectURL };
  Object.assign(URL, {
    createObjectURL: vi.fn((b: Blob) => {
      const url = `blob:x${blobs.size}`;
      blobs.set(url, b);
      return url;
    }),
    revokeObjectURL: vi.fn(),
  });
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push({ name: this.download, blob: blobs.get(this.getAttribute('href') ?? '')! });
  });
  return {
    saved,
    restore: () => {
      Object.assign(URL, before);
      click.mockRestore();
    },
  };
}

const exportButton = (root: ParentNode) => queryButton(root, 'DATEV-Export') as HTMLButtonElement | undefined;

describe('DATEV export on the list', () => {
  it('shows the export only when selling commercially and downloads the file of the period with the count of the server', async () => {
    const { sales } = seed();
    sales.sale({ date: '2026-10-05T10:00:00.000Z', payment: 'CASH', lines: [line] });
    sales.sale({ date: '2026-10-06T10:00:00.000Z', payment: 'NONE', channel: 'GIFT', lines: [line] });
    let app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('B2026-00002'));
    expect(app.text()).not.toContain('DATEV-Export');
    expect(exportButton(app.container)).toBeUndefined();
    unmountAll();

    sales.commercial = true;
    sales.datev = { ...sales.datev, confirmed: true };
    // The server counts all gifts of the period, not only those of the list.
    sales.datevSkipped = 3;
    app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('DATEV-Export'));
    expect(app.text()).toContain('Eine Datei mit den Verkäufen des Zeitraums für dein Steuerbüro');
    expect(app.text()).not.toContain('noch nicht mit dem Steuerbüro geprüft');
    const downloads = catchDownloads();
    try {
      await click(exportButton(app.container));
      await until(() => app.text().includes('Die Datei ist heruntergeladen.'));
      expect(downloads.saved.map((d) => d.name)).toEqual(['EXTF_Buchungsstapel_2026-10-01_2026-10-26.csv']);
      expect(await downloads.saved[0]!.blob.text()).toContain('"EXTF";700');
    } finally {
      downloads.restore();
    }
    const call = sales.calls.find((c) => c.startsWith('GET /api/sales/datev?'))!;
    const url = new URL(call.slice(4), 'https://imkerei.example');
    expect(url.searchParams.get('from')).toBe('2026-09-30T22:00:00.000Z');
    expect(url.searchParams.get('to')).toBe('2026-10-26T22:59:59.999Z');
    expect(app.text()).toContain('3 Verkäufe ohne Bezahlung (Geschenk, Eigenverbrauch) sind nicht im DATEV-Export');

    await type(field<HTMLInputElement>(app.container, 'Von'), '2025-12-01');
    await until(() => app.text().includes('höchstens ein Kalenderjahr'));
    expect(exportButton(app.container)).toBeUndefined();
    expect(app.text()).not.toContain('Die Datei ist heruntergeladen.');
  });

  it('while the accounts are not checked, a note leads to the settings; the download still works', async () => {
    const { sales } = seed();
    sales.commercial = true;
    const app = await renderApp({ path: '/sales/list' });
    await until(() => app.text().includes('noch nicht mit dem Steuerbüro geprüft'));
    const link = button(app.container, 'Konten in den Einstellungen prüfen') as HTMLAnchorElement;
    expect(new URL(link.href).pathname).toBe('/sales/settings');
    expect(exportButton(app.container)!.disabled).toBe(false);
  });

  it.each([
    ['a tax rate without account names the receipts', 400, { statusCode: 400, receipts: ['B2026-00002', 'B2026-00005'] }, 'Die Belege B2026-00002, B2026-00005 haben einen Steuersatz'],
    ['another 400 asks for a new period', 400, { statusCode: 400 }, 'Der Zeitraum muss innerhalb eines Kalenderjahres liegen'],
    ['a server error says to try later', 500, { statusCode: 500 }, 'Bitte versuch es später noch einmal'],
  ])('a failed download shows a sentence: %s', async (_name, status, body, text) => {
    const { sales } = seed();
    sales.commercial = true;
    sales.datevFailure = { status, body };
    const app = await renderApp({ path: '/sales/list' });
    await until(() => exportButton(app.container) !== undefined);
    const downloads = catchDownloads();
    try {
      await click(exportButton(app.container));
      await until(() => app.container.querySelector('[role="alert"]') !== null);
      expect(downloads.saved).toEqual([]);
    } finally {
      downloads.restore();
    }
    const alert = app.container.querySelector('[role="alert"]')!;
    expect(alert.textContent).toContain('Der Export hat nicht geklappt');
    expect(alert.textContent).toContain(text);
    expect(app.text()).not.toContain('server text');
  });

  it('without network the button is off and says why', async () => {
    const { sales } = seed();
    sales.commercial = true;
    const app = await renderApp({ path: '/sales/list', language: 'en' });
    await until(() => app.text().includes('DATEV export'));
    setOnline(false);
    const datev = await eventually(() => {
      const b = queryButton(app.container, 'DATEV export') as HTMLButtonElement;
      if (!b.disabled) throw new Error('still on');
      return b;
    });
    expect(document.getElementById(datev.getAttribute('aria-describedby')!)?.textContent).toMatch(/network/i);
  });
});

describe('DATEV settings', () => {
  it('shows the section only when selling commercially', async () => {
    const { sales } = seed();
    let app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Ich verkaufe gewerblich'));
    expect(app.text()).not.toContain('Kontenrahmen');
    expect(sales.calls).not.toContain('GET /api/sales/datev/settings');
    unmountAll();
    sales.commercial = true;
    app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Kontenrahmen'));
    expect(app.text()).toContain('wenn das unklar ist: SKR03');
    expect(app.text()).toContain('Steht auf Schreiben oder Rechnungen deines Steuerbüros');
    expect(app.text()).not.toContain('Automatikkonten');
  });

  it('presets the accounts with "bitte prüfen" until they are saved as checked', async () => {
    const { sales } = seed();
    sales.commercial = true;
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

  it('a new chart asks first, then puts the accounts back to its defaults and asks to check them again', async () => {
    const { sales } = seed();
    sales.commercial = true;
    sales.datev = { ...sales.datev, confirmed: true, advisorNumber: 4711, updatedAt: '2026-10-01T10:00:00.000Z' };
    const app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Die Konten sind geprüft.'));
    const dialog = () => app.container.querySelector('dialog')!;

    // Cancel keeps everything, the typed account too.
    await type(field(app.container, 'Kasse (bar)'), '1005');
    await type(field<HTMLSelectElement>(app.container, 'Kontenrahmen'), 'SKR04');
    await until(() => dialog().open);
    expect(dialog().textContent).toContain('Kontenrahmen auf SKR04 wechseln?');
    expect(dialog().textContent).toContain('auf die Vorgaben von SKR04 zurückgesetzt');
    expect(dialog().textContent).toContain('noch nicht gespeicherten Änderungen an den Konten gehen dabei verloren');
    await click(button(dialog(), 'Abbrechen'));
    await until(() => !dialog().open);
    expect(sales.calls).not.toContain('PUT /api/sales/datev/settings');
    expect(field<HTMLSelectElement>(app.container, 'Kontenrahmen').value).toBe('SKR03');
    expect(field(app.container, 'Kasse (bar)').value).toBe('1005');

    // Without typed changes the dialog does not speak of them.
    await type(field(app.container, 'Kasse (bar)'), '1000');
    await type(field<HTMLSelectElement>(app.container, 'Kontenrahmen'), 'SKR04');
    await until(() => dialog().open);
    expect(dialog().textContent).not.toContain('gehen dabei verloren');
    await click(button(dialog(), 'Wechseln'));
    await until(() => app.text().includes('Alle Konten stehen wieder auf den Vorgaben von SKR04'));
    expect(field(app.container, 'Kasse (bar)').value).toBe('1600');
    expect(field(app.container, 'Erlöse 19 %').value).toBe('4400');
    expect(app.text()).toContain('Vorbelegt – bitte mit dem Steuerbüro prüfen.');
    expect(sales.datev).toMatchObject({ chart: 'SKR04', confirmed: false, advisorNumber: 4711 });
  });

  it('without network nothing can be saved', async () => {
    const { sales } = seed();
    sales.commercial = true;
    const app = await renderApp({ path: '/sales/settings' });
    await until(() => app.text().includes('Kontenrahmen'));
    setOnline(false);
    await until(() => (button(app.container, 'Konten geprüft, speichern') as HTMLButtonElement).disabled);
    expect(field<HTMLSelectElement>(app.container, 'Kontenrahmen').disabled).toBe(true);
  });
});
