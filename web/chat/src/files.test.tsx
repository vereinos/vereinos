import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { Attachment } from './lib/api';
import { body, calls, click, flush, json, ME, message, renderApp, stubApi, type } from './test/helpers';

const sendButton = (c: HTMLElement) => c.querySelector('button[type="submit"]') as HTMLButtonElement;

/** Picks files with the paper clip's file input, as the browser does. */
async function pick(container: HTMLElement, files: File[]) {
  const input = container.querySelector('input[type="file"]') as HTMLInputElement;
  expect(input).not.toBeNull();
  await act(async () => {
    Object.defineProperty(input, 'files', { configurable: true, value: files });
    input.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await flush();
}

function attachment(over: Partial<Attachment> & { id: number }): Attachment {
  return { name: 'datei.txt', type: 'text/plain', size: 10, image: false, thumbnail: false, ...over };
}

/** The server side of uploads: pieces must come with the right offset. */
function uploadServer(size: number, opts: { chunk?: number; conflictAt?: number; done?: Attachment } = {}) {
  const offsets: number[] = [];
  const pieces: number[] = [];
  let received = 0;
  let conflict = opts.conflictAt;
  const routes = {
    'POST /api/v1/conversations/1/uploads': () => json({ id: 7, chunk_bytes: opts.chunk ?? 4 }, 201),
    'PUT /api/v1/uploads/7': (init?: RequestInit, url?: string) => {
      const offset = Number(new URL(url!, 'http://x').searchParams.get('offset'));
      offsets.push(offset);
      if (offset === conflict) {
        // The server got more of the last piece than the client knows.
        conflict = undefined;
        received += 2;
        return json({ error: 'offset_mismatch', received }, 409);
      }
      if (offset !== received) return json({ error: 'offset_mismatch', received }, 409);
      const n = (init?.body as Blob).size;
      pieces.push(n);
      received += n;
      if (received < size) return json({ received });
      return json({ attachment: opts.done ?? attachment({ id: 7, size }) });
    },
  };
  return { routes, offsets, pieces };
}

describe('files', () => {
  it('uploads in pieces with the right offsets and sends once all are up', async () => {
    const server = uploadServer(10);
    let release!: () => void;
    const gate = new Promise<void>((resolve) => (release = resolve));
    const mock = stubApi({
      ...server.routes,
      'PUT /api/v1/uploads/7': async (init, url) => {
        if (server.offsets.length === 1) await gate; // hold the second piece
        return server.routes['PUT /api/v1/uploads/7'](init, url);
      },
      'POST /api/v1/conversations/1/messages': () =>
        json(message({ id: 5, author: 'sub-me', body: '', attachments: [attachment({ id: 7 })] }), 201),
    });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'Liste.txt')]);
    expect(body(mock.mock.calls.find(([u]) => String(u).endsWith('/uploads'))?.[1])).toEqual({ name: 'Liste.txt', size: 10 });
    const chip = container.querySelector('[data-chip]')!;
    expect(chip.getAttribute('data-chip')).toBe('uploading');
    expect(chip.textContent).toContain('Liste.txt');
    expect(chip.querySelector('[role="progressbar"]')?.getAttribute('aria-valuenow')).toBe('40');
    expect(sendButton(container).disabled).toBe(true);

    await act(async () => release());
    await flush();
    expect(server.offsets).toEqual([0, 4, 8]);
    expect(server.pieces).toEqual([4, 4, 2]);
    expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done');
    expect(sendButton(container).disabled).toBe(false);

    await click(sendButton(container));
    const sent = mock.mock.calls.find(([u, i]) => String(u) === '/api/v1/conversations/1/messages' && i?.method === 'POST');
    expect(body(sent?.[1])).toEqual({ body: '', attachments: [7] });
    expect(container.querySelector('[data-chip]')).toBeNull();
    expect(container.querySelector('[data-message="5"] [data-file-card="7"]')).not.toBeNull();
  });

  it('goes on from what the server has after a 409', async () => {
    const server = uploadServer(10, { conflictAt: 4 });
    stubApi(server.routes);
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'x.txt')]);
    // 0..4, then 409 at 4 with received 6, then 6..10.
    expect(server.offsets).toEqual([0, 4, 6]);
    expect(server.pieces).toEqual([4, 4]);
    expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done');
  });

  it.each([
    ['de', 'POST', 413, 'file_too_large', 'Zu groß: höchstens 25 MB je Datei.'],
    ['de', 'POST', 507, 'quota_exceeded', 'Der Speicher des Vereins ist voll.'],
    ['de', 'PUT', 507, 'storage_full', 'Der Speicher des Vereins ist voll.'],
    ['en', 'POST', 413, 'file_too_large', 'Too large: 25 MB per file at most.'],
    ['en', 'PUT', 507, 'storage_full', "The club's storage is full."],
  ] as const)('%s: %s %i %s shows its text', async (language, method, status, code, text) => {
    const server = uploadServer(10);
    const mock = stubApi({
      ...server.routes,
      [method === 'POST' ? 'POST /api/v1/conversations/1/uploads' : 'PUT /api/v1/uploads/7']: () =>
        json({ error: code }, status),
      'DELETE /api/v1/uploads/7': () => json(null, 204),
    });
    const { container } = await renderApp({ path: '/c/1', language });
    await pick(container, [new File(['0123456789'], 'x.txt')]);
    const chip = container.querySelector('[data-chip]')!;
    expect(chip.getAttribute('data-chip')).toBe('error');
    expect(chip.querySelector('[role="alert"]')?.textContent).toContain(text);
    // What was reserved goes at once.
    if (method === 'PUT') expect(calls(mock)).toContain('DELETE /api/v1/uploads/7');
    // A failed file does not block sending a text.
    expect(sendButton(container).disabled).toBe(true);
    await type(container.querySelector('textarea'), 'Hallo');
    expect(sendButton(container).disabled).toBe(false);
  });

  it('refuses files over the limit before uploading', async () => {
    const mock = stubApi({ 'GET /api/v1/me': () => json({ ...ME, files: { max_bytes: 5, chunk_bytes: 4 } }) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'gross.bin')]);
    expect(calls(mock).some((c) => c.includes('/uploads'))).toBe(false);
    expect(container.querySelector('[data-chip] [role="alert"]')?.textContent).toBe('Zu groß: höchstens 5 Byte je Datei.');
  });

  it('takes at most 10 files per message and removes a file on request', async () => {
    const server = uploadServer(10);
    const mock = stubApi({ ...server.routes, 'DELETE /api/v1/uploads/7': () => json(null, 204) });
    const { container } = await renderApp({ path: '/c/1' });
    const eleven = Array.from({ length: 11 }, (_, i) => new File(['x'], `f${i}.txt`));
    await pick(container, eleven);
    expect(container.querySelector('[data-chip]')).toBeNull();
    expect(container.querySelector('[role="alert"]')?.textContent).toBe('Höchstens 10 Dateien je Nachricht.');
    expect(calls(mock).some((c) => c.includes('/uploads'))).toBe(false);

    await pick(container, [new File(['0123456789'], 'weg.txt')]);
    expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done');
    const remove = container.querySelector('[data-chip] button') as HTMLButtonElement;
    expect(remove.getAttribute('aria-label')).toBe('weg.txt entfernen');
    await click(remove);
    expect(container.querySelector('[data-chip]')).toBeNull();
    expect(calls(mock)).toContain('DELETE /api/v1/uploads/7');
    const clip = container.querySelector('button[aria-label^="Dateien anhängen"]') as HTMLButtonElement;
    expect(clip).not.toBeNull();
    expect(clip.disabled).toBe(false);
  });

  it('makes a preview image of at most 480 px for pictures', async () => {
    const drawn: number[][] = [];
    vi.stubGlobal('createImageBitmap', async () => ({ width: 1920, height: 960, close() {} }));
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      drawImage: (_: unknown, ...args: number[]) => drawn.push(args),
    } as unknown as CanvasRenderingContext2D);
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation(function (cb, type) {
      cb(new Blob(['webp'], { type }));
    });
    const server = uploadServer(10, { done: attachment({ id: 7, name: 'foto.jpg', type: 'image/jpeg', image: true }) });
    const mock = stubApi({ ...server.routes, 'PUT /api/v1/uploads/7/thumbnail': () => json(null, 204) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'foto.jpg', { type: 'image/jpeg' })]);
    expect(drawn).toEqual([[0, 0, 480, 240]]);
    const thumb = mock.mock.calls.find(([u]) => String(u) === '/api/v1/uploads/7/thumbnail');
    expect((thumb?.[1]?.body as Blob).type).toBe('image/webp');
    expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done');
  });

  it('shows pictures with preview and alt, other files as card to download', async () => {
    stubApi({
      'GET /api/v1/conversations/1/messages': () =>
        json({
          messages: [
            message({
              id: 1,
              body: '',
              attachments: [
                attachment({ id: 11, name: 'Arbeitseinsatz.jpg', type: 'image/jpeg', image: true, thumbnail: true, size: 2_400_000 }),
                attachment({ id: 12, name: 'ohne-vorschau.png', type: 'image/png', image: true }),
                attachment({ id: 13, name: 'Protokoll.pdf', type: 'application/pdf', size: 52_224 }),
              ],
            }),
          ],
        }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    const msg = container.querySelector('[data-message="1"]')!;
    expect(msg.querySelector('[data-body]')).toBeNull();
    const img = msg.querySelector('img')!;
    expect(img.getAttribute('alt')).toBe('Arbeitseinsatz.jpg');
    expect(img.getAttribute('src')).toBe('/api/v1/files/11/thumbnail');
    expect(img.getAttribute('loading')).toBe('lazy');
    const link = img.closest('a')!;
    expect(link.getAttribute('href')).toBe('/api/v1/files/11');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.getAttribute('rel')).toBe('noopener');
    expect(msg.querySelectorAll('img')).toHaveLength(1);

    const card = msg.querySelector('[data-file-card="13"]')!;
    expect(card.getAttribute('href')).toBe('/api/v1/files/13');
    expect(card.getAttribute('download')).toBe('Protokoll.pdf');
    expect(card.textContent).toContain('Protokoll.pdf');
    expect(card.textContent).toContain('51 kB');
    expect(card.getAttribute('aria-label')).toBe('Protokoll.pdf herunterladen, 51 kB');
    expect(msg.querySelector('[data-file-card="12"]')?.getAttribute('download')).toBe('ohne-vorschau.png');
  });

  it('shows no files of a deleted message', async () => {
    stubApi({
      'GET /api/v1/conversations/1/messages': () =>
        json({ messages: [message({ id: 1, body: '', deleted_at: '2026-10-26T09:01:00Z', attachments: [attachment({ id: 3 })] })] }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    expect(container.querySelector('[data-attachments]')).toBeNull();
  });
});
