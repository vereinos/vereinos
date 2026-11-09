import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { Attachment } from './lib/api';
import { isImage } from './lib/chat';
import { goTo } from './lib/navigate';
import { body, calls, click, flush, json, ME, message, renderApp, stubApi, type } from './test/helpers';

vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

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

const FAILED = {
  de: 'Eine Datei wurde nicht hochgeladen. Entferne sie, dann kannst du senden.',
  en: 'A file was not uploaded. Remove it, then you can send.',
};

describe('isImage', () => {
  it.each([
    ['foto.jpg', 'image/jpeg', true],
    ['ohne-endung', 'image/heic', true],
    ['IMG_0001.HEIC', '', true],
    ['IMG_0001.heif', 'application/octet-stream', true],
    ['bild.jpeg', '', true],
    ['bild.png', 'application/octet-stream', true],
    ['bild.webp', '', true],
    ['scan.tif', '', true],
    ['liste.txt', '', false],
    ['daten.bin', 'application/octet-stream', false],
    ['heic.pdf', '', false],
    // A specific type the browser knows wins over the ending.
    ['Rechnung.jpg', 'application/pdf', false],
  ] as const)('%s (%s): %s', (name, type, image) => {
    expect(isImage({ name, type })).toBe(image);
  });
});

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
    // The hint about place and device is for photos only.
    expect(container.querySelector('[data-exif]')).toBeNull();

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
    // Another attempt would not mend these.
    expect(chip.querySelector('[data-retry]')).toBeNull();
    // What was reserved goes at once.
    if (method === 'PUT') expect(calls(mock)).toContain('DELETE /api/v1/uploads/7');
    // A failed file blocks sending, so it is not left out unnoticed; the
    // hint says what to do. Once it is removed, the text goes.
    await type(container.querySelector('textarea'), 'Hallo');
    expect(sendButton(container).disabled).toBe(true);
    const hint = container.querySelector('[data-failed]');
    expect(hint?.textContent).toBe(FAILED[language]);
    expect(container.querySelector('textarea')?.getAttribute('aria-describedby')).toContain(hint?.id);
    await click(chip.querySelector('button[aria-label$="entfernen"], button[aria-label^="Remove"]') as HTMLButtonElement);
    expect(container.querySelector('[data-failed]')).toBeNull();
    expect(sendButton(container).disabled).toBe(false);
  });

  it('refuses files over the limit before uploading', async () => {
    const mock = stubApi({ 'GET /api/v1/me': () => json({ ...ME, files: { max_bytes: 5, chunk_bytes: 4 } }) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'gross.bin')]);
    expect(calls(mock).some((c) => c.includes('/uploads'))).toBe(false);
    expect(container.querySelector('[data-chip] [role="alert"]')?.textContent).toBe('Zu groß: höchstens 5 Byte je Datei.');
  });

  it('takes the files that fit in 10 and tells how many did not', async () => {
    // Uploads never answer: the files stay listed.
    stubApi({ 'POST /api/v1/conversations/1/uploads': () => new Promise<Response>(() => {}) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, Array.from({ length: 8 }, (_, i) => new File(['x'], `a${i}.txt`)));
    expect(container.querySelector('[role="alert"]')).toBeNull();
    await pick(container, Array.from({ length: 5 }, (_, i) => new File(['x'], `b${i}.txt`)));
    const chips = [...container.querySelectorAll('[data-chip]')].map((c) => c.querySelector('.truncate')?.textContent);
    expect(chips).toHaveLength(10);
    expect(chips.slice(8)).toEqual(['b0.txt', 'b1.txt']);
    expect(container.querySelector('form > [role="alert"]')?.textContent).toBe(
      'Höchstens 10 Dateien je Nachricht: 3 Dateien wurden nicht angehängt.',
    );
    const clip = container.querySelector('button[aria-label^="Dateien anhängen"]') as HTMLButtonElement;
    expect(clip.disabled).toBe(true);
  });

  it.each([
    ['de', 1, 'Höchstens 10 Dateien je Nachricht: 1 Datei wurde nicht angehängt.'],
    ['en', 2, '10 files per message at most: 2 files were not attached.'],
  ] as const)('%s: tells about %i file(s) over the limit', async (language, over, text) => {
    stubApi({ 'POST /api/v1/conversations/1/uploads': () => new Promise<Response>(() => {}) });
    const { container } = await renderApp({ path: '/c/1', language });
    await pick(container, Array.from({ length: 10 + over }, (_, i) => new File(['x'], `f${i}.txt`)));
    expect(container.querySelectorAll('[data-chip]')).toHaveLength(10);
    expect(container.querySelector('form > [role="alert"]')?.textContent).toBe(text);
  });

  it('removes a file on request', async () => {
    const server = uploadServer(10);
    const mock = stubApi({ ...server.routes, 'DELETE /api/v1/uploads/7': () => json(null, 204) });
    const { container } = await renderApp({ path: '/c/1' });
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

  it.each([
    [429, 'too_many_uploads', 'Zu viele Uploads auf einmal.'],
    [500, 'internal', 'Das Hochladen hat nicht geklappt.'],
  ] as const)('after %i %s the same file can be tried again', async (status, code, text) => {
    const server = uploadServer(10);
    let refuse = true;
    const mock = stubApi({
      ...server.routes,
      'POST /api/v1/conversations/1/uploads': () => {
        if (!refuse) return server.routes['POST /api/v1/conversations/1/uploads']();
        refuse = false;
        return json({ error: code }, status);
      },
    });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'Protokoll.pdf')]);
    const chip = container.querySelector('[data-chip]')!;
    expect(chip.getAttribute('data-chip')).toBe('error');
    expect(chip.querySelector('[role="alert"]')?.textContent).toContain(text);
    const retry = chip.querySelector('[data-retry]') as HTMLButtonElement;
    expect(retry.getAttribute('aria-label')).toBe('Protokoll.pdf noch einmal hochladen');
    await click(retry);
    expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done');
    expect(server.offsets).toEqual([0, 4, 8]);
    expect(calls(mock).filter((c) => c === 'POST /api/v1/conversations/1/uploads')).toHaveLength(2);
  });

  it('blocks sending while a file can be tried again, and sends all after the retry', async () => {
    const server = uploadServer(10);
    let refuse = true;
    const mock = stubApi({
      ...server.routes,
      'POST /api/v1/conversations/1/uploads': () => {
        if (!refuse) return server.routes['POST /api/v1/conversations/1/uploads']();
        refuse = false;
        return json({ error: 'network' }, 503);
      },
      'POST /api/v1/conversations/1/messages': () =>
        json(message({ id: 5, author: 'sub-me', body: 'Fotos', attachments: [attachment({ id: 7 })] }), 201),
    });
    const { container } = await renderApp({ path: '/c/1', language: 'en' });
    await pick(container, [new File(['0123456789'], 'a.txt')]);
    await type(container.querySelector('textarea'), 'Fotos');
    expect(sendButton(container).disabled).toBe(true);
    expect(container.querySelector('[data-failed]')?.textContent).toBe(
      'A file was not uploaded. Upload it again or remove it, then you can send.',
    );
    // Enter does not send around the disabled button either.
    await act(async () => {
      container.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    });
    expect(calls(mock)).not.toContain('POST /api/v1/conversations/1/messages');

    await click(container.querySelector('[data-retry]') as HTMLButtonElement);
    expect(container.querySelector('[data-failed]')).toBeNull();
    expect(sendButton(container).disabled).toBe(false);
    await click(sendButton(container));
    const sent = mock.mock.calls.find(([u, i]) => String(u) === '/api/v1/conversations/1/messages' && i?.method === 'POST');
    expect(body(sent?.[1])).toEqual({ body: 'Fotos', attachments: [7] });
  });

  it('counts the failed files in the hint', async () => {
    const mock = stubApi({ 'GET /api/v1/me': () => json({ ...ME, files: { max_bytes: 5, chunk_bytes: 4 } }) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'a.bin'), new File(['0123456789'], 'b.bin')]);
    expect(calls(mock).some((c) => c.includes('/uploads'))).toBe(false);
    expect(container.querySelector('[data-failed]')?.textContent).toBe(
      '2 Dateien wurden nicht hochgeladen. Entferne sie, dann kannst du senden.',
    );
  });

  it('shows one line about the files: the failed one outranks the wait', async () => {
    stubApi({
      'GET /api/v1/me': () => json({ ...ME, files: { max_bytes: 5, chunk_bytes: 4 } }),
      'POST /api/v1/conversations/1/uploads': () => new Promise<Response>(() => {}),
    });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'gross.bin'), new File(['x'], 'klein.txt')]);
    expect([...container.querySelectorAll('[data-chip]')].map((c) => c.getAttribute('data-chip'))).toEqual([
      'error',
      'uploading',
    ]);
    const lines = () => [...container.querySelectorAll('[id$="-failed"], [id$="-wait"]')];
    const described = () => container.querySelector('textarea')?.getAttribute('aria-describedby')?.split(' ') ?? [];
    expect(container.querySelectorAll('p[data-failed]')).toHaveLength(1);
    expect(lines().map((p) => p.id.replace(/.*-/, ''))).toEqual(['failed']);
    expect(described().filter((id) => /-(failed|wait)$/.test(id))).toEqual([lines()[0]!.id]);

    const chip = container.querySelector('[data-chip="error"]')!;
    await click(chip.querySelector('button[aria-label$="entfernen"]') as HTMLButtonElement);
    expect(lines().map((p) => p.id.replace(/.*-/, ''))).toEqual(['wait']);
    expect(described().filter((id) => /-(failed|wait)$/.test(id))).toEqual([lines()[0]!.id]);
    expect(lines()[0]?.textContent).toBe('Senden geht, sobald alle Dateien hochgeladen sind.');
  });

  it('shows the hint about place and device for photos without a type from the browser', async () => {
    stubApi({ 'POST /api/v1/conversations/1/uploads': () => new Promise<Response>(() => {}) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['x'], 'liste.txt', { type: '' })]);
    expect(container.querySelector('[data-exif]')).toBeNull();
    await pick(container, [new File(['x'], 'IMG_0042.HEIC', { type: '' })]);
    expect(container.querySelector('[data-exif]')).not.toBeNull();
  });

  it('marks the file when the session ends during the upload', async () => {
    const server = uploadServer(10);
    stubApi({ ...server.routes, 'PUT /api/v1/uploads/7': () => json({ error: 'not_signed_in' }, 401) });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'x.txt')]);
    const chip = container.querySelector('[data-chip]')!;
    expect(chip.getAttribute('data-chip')).toBe('error');
    expect(chip.querySelector('[role="alert"]')?.textContent).toBe(
      'Die Anmeldung wird erneuert. Hänge die Datei danach noch einmal an.',
    );
    expect(chip.querySelector('[data-retry]')).toBeNull();
    expect(goTo).toHaveBeenCalledWith('/login?silent=1');
  });

  it('makes a preview image of at most 480 px for pictures, once more after 429', async () => {
    const drawn: number[][] = [];
    vi.stubGlobal('createImageBitmap', async () => ({ width: 1920, height: 960, close() {} }));
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({
      drawImage: (_: unknown, ...args: number[]) => drawn.push(args),
    } as unknown as CanvasRenderingContext2D);
    vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation(function (cb, type) {
      cb(new Blob(['webp'], { type }));
    });
    const server = uploadServer(10, { done: attachment({ id: 7, name: 'foto.jpg', type: 'image/jpeg', image: true }) });
    let thumbs = 0;
    const mock = stubApi({
      ...server.routes,
      'PUT /api/v1/uploads/7/thumbnail': () => (++thumbs === 1 ? json({ error: 'rate_limited' }, 429) : json(null, 204)),
    });
    const { container } = await renderApp({ path: '/c/1' });
    await pick(container, [new File(['0123456789'], 'foto.jpg', { type: 'image/jpeg' })]);
    expect(container.querySelector('[data-exif]')).not.toBeNull();
    expect(drawn).toEqual([[0, 0, 480, 240]]);
    await vi.waitFor(() => expect(container.querySelector('[data-chip]')?.getAttribute('data-chip')).toBe('done'), {
      timeout: 3000,
    });
    const tries = mock.mock.calls.filter(([u]) => String(u) === '/api/v1/uploads/7/thumbnail');
    expect(tries).toHaveLength(2);
    expect((tries[1]?.[1]?.body as Blob).type).toBe('image/webp');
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
                attachment({
                  id: 11,
                  name: 'Arbeitseinsatz.jpg',
                  type: 'image/jpeg',
                  image: true,
                  thumbnail: true,
                  thumbnail_width: 480,
                  thumbnail_height: 360,
                  size: 2_400_000,
                }),
                attachment({
                  id: 14,
                  name: 'quer.webp',
                  type: 'image/webp',
                  image: true,
                  thumbnail: true,
                  thumbnail_width: 480,
                  thumbnail_height: 120,
                }),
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
    // The place is kept before the image loads: at most 288 px tall.
    expect([img.getAttribute('width'), img.getAttribute('height')]).toEqual(['384', '288']);
    expect(img.style.aspectRatio).toBe('384 / 288');
    const wide = msg.querySelector('[data-picture="14"] img')!;
    expect([wide.getAttribute('width'), wide.getAttribute('height')]).toEqual(['480', '120']);
    const link = img.closest('a')!;
    expect(link.getAttribute('href')).toBe('/api/v1/files/11');
    expect(link.getAttribute('target')).toBe('_blank');
    expect(link.getAttribute('rel')).toBe('noopener');
    expect(link.getAttribute('aria-label')).toBe('Arbeitseinsatz.jpg in neuem Tab öffnen');
    expect(msg.querySelectorAll('img')).toHaveLength(2);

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
