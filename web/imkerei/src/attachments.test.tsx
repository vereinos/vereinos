import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { attachmentErrorKey } from './components/attachments-panel';
import { ApiError } from './lib/api';
import { FakeServer, stockItem, stockMovement } from './test/fake-server';
import { button, click, controls, flush, queryButton, renderApp, until } from './test/helpers';
import { setOnline } from './test/setup';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const MEDICINE = stockItem({ id: 'si-med', name: 'Oxalsäure 3,5 %' });
const GLASS = stockItem({ id: 'si-glass', name: 'Glas 500 g', category: 'PACKAGING', unit: 'pcs', treatmentProductId: null });

function seed(): FakeServer {
  const server = new FakeServer().install();
  server.stockItems = [MEDICINE, GLASS];
  server.stockMovements = [
    stockMovement({ id: 'm-med', itemId: MEDICINE.id, type: 'PURCHASE', quantity: 100, supplier: 'Tierarztpraxis', lotNumber: 'A1' }),
    stockMovement({ id: 'm-glass', itemId: GLASS.id, type: 'PURCHASE', quantity: 50 }),
  ];
  return server;
}

function dialog(): HTMLDialogElement {
  const all = [...document.querySelectorAll<HTMLDialogElement>('dialog[open]')];
  const d = all.at(-1);
  if (!d) throw new Error('no open dialog');
  return d;
}

/** Opens the receipts below root (the <details> of the panel). */
async function openReceipts(root: ParentNode) {
  const details = root.querySelector('details');
  if (!details) throw new Error('no receipts');
  await act(async () => {
    details.open = true;
    details.dispatchEvent(new Event('toggle'));
  });
  await flush();
  return details;
}

/** Chooses file in the input of the panel, as the file chooser or the camera would. */
async function choose(root: ParentNode, file: File, input: 'attachment-file' | 'attachment-camera' = 'attachment-file') {
  const el = root.querySelector<HTMLInputElement>(`[data-testid="${input}"]`);
  if (!el) throw new Error(`no ${input}`);
  Object.defineProperty(el, 'files', { configurable: true, value: [file] });
  await act(async () => {
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}

const pdf = (name = 'Rechnung.pdf') => new File(['%PDF-1.7 Rechnung'], name, { type: 'application/pdf' });

async function history(name: string) {
  const app = await renderApp({ path: '/inventory' });
  await click(button(app.container, `Verlauf von ${name}`));
  return { app, d: dialog() };
}

describe('receipts in the history of an item', () => {
  it('attaches a file to a movement; the receipt of a medicine shows a lock instead of delete', async () => {
    const server = seed();
    const { d } = await history('Oxalsäure 3,5 %');
    expect(server.calls().some((c) => c.includes('/attachments'))).toBe(false);
    const details = await openReceipts(d);
    expect(details.textContent).toContain('Noch keine Belege.');
    // No touch: no camera.
    expect(queryButton(details, 'Foto aufnehmen')).toBeUndefined();
    expect(controls(details)).toContain('Datei wählen');
    await choose(details, pdf('Rechnung Tierarzt.pdf'));
    await until(() => details.textContent!.includes('Rechnung Tierarzt.pdf'));
    const link = button(details, 'Rechnung Tierarzt.pdf');
    expect(link.getAttribute('href')).toMatch(/^\/api\/inventory\/movements\/m-med\/attachments\/att\d+$/);
    expect(link.getAttribute('target')).toBe('_blank');
    expect(details.textContent).toContain('PDF');
    expect(details.textContent).toContain('Aufbewahrt wie das Bestandsbuch');
    expect(queryButton(details, 'Beleg „Rechnung Tierarzt.pdf“ löschen')).toBeUndefined();
  });

  it('deletes an unprotected receipt after asking', async () => {
    const server = seed();
    server.attachments['movement:m-glass'] = [
      { id: 'att9', name: 'Lieferschein.pdf', type: 'application/pdf', size: 2_500_000, protected: false, createdAt: '2026-10-21T10:00:00.000Z' },
    ];
    const { d } = await history('Glas 500 g');
    const details = await openReceipts(d);
    await until(() => details.textContent!.includes('Lieferschein.pdf'));
    expect(details.textContent).toContain('PDF · 2,5 MB · 21.10.2026');
    await click(button(details, 'Beleg „Lieferschein.pdf“ löschen'));
    const confirm = dialog();
    expect(confirm.textContent).toContain('Beleg „Lieferschein.pdf“ löschen?');
    expect(controls(confirm)).toEqual(['Abbrechen', 'Löschen']);
    await click(button(confirm, 'Löschen'));
    await until(() => details.textContent!.includes('Noch keine Belege.'));
    expect(server.calls()).toContain('DELETE /api/inventory/movements/m-glass/attachments/att9');
  });

  it('offers the camera on a touch device', async () => {
    seed();
    const real = window.matchMedia;
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: (query: string) => ({ matches: query === '(pointer: coarse)', media: query, addEventListener: () => {}, removeEventListener: () => {} }),
    });
    try {
      const { d } = await history('Glas 500 g');
      const details = await openReceipts(d);
      expect(controls(details)).toEqual(expect.arrayContaining(['Foto aufnehmen', 'Datei wählen']));
      const camera = details.querySelector('[data-testid="attachment-camera"]')!;
      expect(camera.getAttribute('capture')).toBe('environment');
      expect(camera.getAttribute('accept')).toBe('image/*');
      await choose(details, new File(['jpeg'], 'Foto.jpg', { type: 'image/jpeg' }), 'attachment-camera');
      await until(() => details.textContent!.includes('Foto.jpg'));
    } finally {
      Object.defineProperty(window, 'matchMedia', { configurable: true, value: real });
    }
  });

  it('is off without network and says why', async () => {
    seed();
    const { d } = await history('Glas 500 g');
    setOnline(false);
    await flush();
    expect(d.querySelector('details')).toBeNull();
    expect(d.textContent).toContain('Belege gehen nur mit Netz.');
    setOnline(true);
    await flush();
    expect(d.querySelector('details')).not.toBeNull();
  });

  it('shows the progress while uploading', async () => {
    const server = seed();
    let release!: () => void;
    server.uploadGate = new Promise((r) => (release = r));
    const { d } = await history('Glas 500 g');
    const details = await openReceipts(d);
    await choose(details, pdf());
    const bar = details.querySelector('progress');
    expect(bar).not.toBeNull();
    expect(bar!.getAttribute('value')).toBe('50');
    expect(details.textContent).toContain('Beleg wird hochgeladen');
    expect(button(details, 'Datei wählen')).toHaveProperty('disabled', true);
    release();
    await until(() => details.querySelector('progress') === null);
    expect(details.textContent).toContain('Rechnung.pdf');
  });

  it.each([
    [413, 'file_too_large', 'Die Datei ist größer als 10 MB.'],
    [413, 'quota_exceeded', 'Der Platz für deine Belege ist voll.'],
    [415, 'unsupported_type', 'Diese Datei geht nicht. Erlaubt sind PDF, JPEG, PNG und WebP.'],
    [429, 'too_many_uploads', 'Es laden gerade schon zwei Belege hoch.'],
    [507, 'storage_full', 'Auf dem Server ist gerade kein Platz frei.'],
    [409, 'attachment_limit', 'Hier hängen schon 20 Belege'],
    [400, 'invalid_name', 'Der Dateiname geht nicht.'],
  ])('says what went wrong at %i %s', async (status, message, text) => {
    const server = seed();
    server.uploadFail = { status, message };
    const { d } = await history('Glas 500 g');
    const details = await openReceipts(d);
    await choose(details, pdf());
    await until(() => details.querySelector('[role="alert"]') !== null);
    expect(details.querySelector('[role="alert"]')!.textContent).toContain(text);
    expect(details.textContent).not.toContain('server text');
  });

  it('refuses a file over 10 MB before sending it', async () => {
    const server = seed();
    const { d } = await history('Glas 500 g');
    const details = await openReceipts(d);
    const big = new File(['x'], 'gross.pdf', { type: 'application/pdf' });
    Object.defineProperty(big, 'size', { value: 10_000_001 });
    await choose(details, big);
    expect(details.querySelector('[role="alert"]')!.textContent).toBe('Die Datei ist größer als 10 MB.');
    expect(server.calls().filter((c) => c.startsWith('POST'))).toEqual([]);
  });

  it('asks for the compatible camera format when a HEIC photo cannot be converted', async () => {
    const server = seed();
    const { d } = await history('Glas 500 g');
    const details = await openReceipts(d);
    // jsdom has no createImageBitmap: as a browser that cannot decode HEIC.
    await choose(details, new File(['heic'], 'IMG_0001.HEIC', { type: 'image/heic' }));
    expect(details.querySelector('[role="alert"]')!.textContent).toContain('„Maximale Kompatibilität“');
    expect(server.calls().filter((c) => c.startsWith('POST'))).toEqual([]);
  });
});

describe('receipts of a lot', () => {
  it('attaches a file to the lot', async () => {
    const server = seed();
    server.honeyLots.push({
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
      harvestIds: [],
      createdAt: '2026-07-16T10:00:00.000Z',
      updatedAt: '2026-07-16T10:00:00.000Z',
    });
    const app = await renderApp({ path: '/honey/lots/lot1' });
    const details = await openReceipts(app.container);
    await choose(details, new File(['png'], 'Befund.png', { type: 'image/png' }));
    await until(() => details.textContent!.includes('Befund.png'));
    expect(button(details, 'Befund.png').getAttribute('href')).toMatch(/^\/api\/honey\/lots\/lot1\/attachments\/att\d+$/);
    expect(controls(details)).toContain('Beleg „Befund.png“ löschen');
  });
});

describe('attachmentErrorKey', () => {
  it('maps statuses and codes', () => {
    expect(attachmentErrorKey(new ApiError(0))).toBe('attachments.error.network');
    expect(attachmentErrorKey(new ApiError(409, { message: 'attachment_protected' }))).toBe('attachments.error.protected');
    expect(attachmentErrorKey(new ApiError(500))).toBe('attachments.error.generic');
    expect(attachmentErrorKey(new Error('x'))).toBe('attachments.error.generic');
  });
});

describe('in English', () => {
  it('names the buttons', async () => {
    seed();
    const app = await renderApp({ path: '/inventory', language: 'en' });
    await click(button(app.container, 'History of Glas 500 g'));
    const details = await openReceipts(dialog());
    expect(details.querySelector('summary')!.textContent).toBe('Receipts');
    expect(controls(details)).toContain('Choose file');
  });
});
