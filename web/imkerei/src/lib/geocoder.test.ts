import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { GAP_MS, GeocodeError, geocode, geocoderHost, MAX_BYTES, parseHits, resetGeocoder, searchUrl, TIMEOUT_MS, waitMs, zoomOf } from './geocoder';

const BASE = 'https://geo.example/nominatim';

const hit = (over: Record<string, unknown> = {}) => ({
  lat: '50.8336',
  lon: '12.9247',
  place_rank: 26,
  display_name: 'Waldweg, Chemnitz, Sachsen, Deutschland',
  ...over,
});

function answer(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  resetGeocoder();
  vi.useFakeTimers();
  fetchMock = vi.fn(async () => answer([hit()]));
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('searchUrl', () => {
  it('encodes q and asks for jsonv2, 5 hits, in the language of the UI', () => {
    const u = new URL(searchUrl(BASE, 'Am Waldweg 3 & Söhne/#?', 'de'));
    expect(u.origin + u.pathname).toBe('https://geo.example/nominatim/search');
    expect(u.searchParams.get('q')).toBe('Am Waldweg 3 & Söhne/#?');
    expect(u.searchParams.get('format')).toBe('jsonv2');
    expect(u.searchParams.get('limit')).toBe('5');
    expect(u.searchParams.get('accept-language')).toBe('de');
    expect([...u.searchParams.keys()]).toEqual(['q', 'format', 'limit', 'accept-language']);
    expect(searchUrl('https://nominatim.openstreetmap.org', 'a b', 'en')).toBe(
      'https://nominatim.openstreetmap.org/search?q=a+b&format=jsonv2&limit=5&accept-language=en',
    );
  });

  it('names the host for the hint', () => {
    expect(geocoderHost('https://nominatim.openstreetmap.org')).toBe('nominatim.openstreetmap.org');
    expect(geocoderHost('http://geocoder-test2345.localhost:8399')).toBe('geocoder-test2345.localhost:8399');
  });
});

describe('zoomOf', () => {
  it.each([
    [30, 17],
    [26, 17],
    [25, 14],
    [16, 14],
    [15, 11],
    [4, 11],
  ])('place_rank %i is zoom %i', (rank, zoom) => {
    expect(zoomOf(rank)).toBe(zoom);
  });
});

describe('parseHits', () => {
  it('takes strings and numbers as coordinates and the zoom from place_rank', () => {
    expect(parseHits([hit(), hit({ lat: 48.1, lon: -11.5, place_rank: 16, display_name: '  München  ' })])).toEqual([
      { name: 'Waldweg, Chemnitz, Sachsen, Deutschland', lat: 50.8336, lng: 12.9247, zoom: 17 },
      { name: 'München', lat: 48.1, lng: -11.5, zoom: 14 },
    ]);
  });

  it('fails on an answer that is no list', () => {
    for (const bad of [null, {}, 'Waldweg', { 0: hit() }]) {
      expect(() => parseHits(bad)).toThrowError(GeocodeError);
    }
  });

  it('drops entries that are not sound', () => {
    const bad = [
      null,
      'Waldweg',
      hit({ lat: 'abc' }),
      hit({ lat: '91' }),
      hit({ lat: 91 }),
      hit({ lon: '180.5' }),
      hit({ lat: '' }),
      hit({ lat: ' 50' }),
      hit({ lat: '5e1' }),
      hit({ lat: Number.NaN }),
      hit({ lon: undefined }),
      hit({ display_name: undefined }),
      hit({ display_name: '   ' }),
      hit({ display_name: 42 }),
      hit({ display_name: 'x'.repeat(301) }),
      hit({ place_rank: '26' }),
      hit({ place_rank: undefined }),
    ];
    for (const entry of bad) expect(parseHits([entry]), JSON.stringify(entry)).toEqual([]);
    expect(parseHits([hit({ display_name: 'x'.repeat(300) })])).toHaveLength(1);
  });

  it('keeps at most 5 hits', () => {
    expect(parseHits(Array.from({ length: 8 }, () => hit()))).toHaveLength(5);
  });

  it('keeps markup as text', () => {
    expect(parseHits([hit({ display_name: '<img src=x onerror=alert(1)>' })])[0]!.name).toBe('<img src=x onerror=alert(1)>');
  });
});

describe('geocode', () => {
  it('sends no cookies, the origin as Referer and the URL of the search', async () => {
    expect(await geocode(BASE, '  Waldweg Chemnitz ', 'de')).toEqual([
      { name: 'Waldweg, Chemnitz, Sachsen, Deutschland', lat: 50.8336, lng: 12.9247, zoom: 17 },
    ]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0]! as [string, RequestInit];
    expect(url).toBe(searchUrl(BASE, 'Waldweg Chemnitz', 'de'));
    expect(init.credentials).toBe('omit');
    expect(init.referrerPolicy).toBe('strict-origin');
    expect(init.signal).toBeInstanceOf(AbortSignal);
    expect(init.headers).toBeUndefined();
  });

  it('sends nothing within a second of the last request or while one runs', async () => {
    let release!: (r: Response) => void;
    fetchMock.mockImplementationOnce(() => new Promise<Response>((r) => (release = r)));
    const first = geocode(BASE, 'Waldweg', 'de');
    expect(waitMs()).toBe(GAP_MS);
    await expect(geocode(BASE, 'Feldweg', 'de')).rejects.toMatchObject({ reason: 'busy' });
    release(answer([hit()]));
    await first;
    await expect(geocode(BASE, 'Feldweg', 'de')).rejects.toMatchObject({ reason: 'busy' });
    expect(fetchMock).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(GAP_MS - 1);
    expect(waitMs()).toBe(1);
    await expect(geocode(BASE, 'Feldweg', 'de')).rejects.toMatchObject({ reason: 'busy' });
    vi.advanceTimersByTime(1);
    expect(waitMs()).toBe(0);
    await geocode(BASE, 'Feldweg', 'de');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('answers the same search from the memory of the page, without a request', async () => {
    const hits = await geocode(BASE, 'Waldweg', 'de');
    // Even at once: nothing goes out, so nothing is throttled.
    expect(await geocode(BASE, ' Waldweg ', 'de')).toBe(hits);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    // Another language is another search.
    vi.advanceTimersByTime(GAP_MS);
    await geocode(BASE, 'Waldweg', 'en');
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('fails on an error status, a broken answer, no network or after 10 s, without retry', async () => {
    const cases: [string, () => Promise<Response>, string][] = [
      ['429', async () => answer({ error: 'too many' }, 429), 'failed'],
      ['500', async () => answer([hit()], 500), 'failed'],
      ['no JSON', async () => new Response('<html>', { status: 200 }), 'failed'],
      ['no list', async () => answer({ hits: [hit()] }), 'invalid'],
      ['no network', async () => Promise.reject(new TypeError('Failed to fetch')), 'failed'],
    ];
    for (const [name, impl, reason] of cases) {
      fetchMock.mockImplementationOnce(impl);
      await expect(geocode(BASE, `Weg ${name}`, 'de'), name).rejects.toMatchObject({ reason });
      vi.advanceTimersByTime(GAP_MS);
    }
    expect(fetchMock).toHaveBeenCalledTimes(cases.length);

    fetchMock.mockImplementationOnce(
      (_url: string, init: RequestInit) =>
        new Promise<Response>((_, reject) => init.signal!.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))),
    );
    const slow = geocode(BASE, 'Langsamer Weg', 'de');
    const caught = expect(slow).rejects.toMatchObject({ reason: 'failed' });
    vi.advanceTimersByTime(TIMEOUT_MS);
    await caught;
    // A failed search is not cached: it may go again, a second later.
    vi.advanceTimersByTime(GAP_MS);
    await geocode(BASE, 'Langsamer Weg', 'de');
    expect(fetchMock).toHaveBeenCalledTimes(cases.length + 2);
  });

  it('reads an answer up to 256 KiB and refuses a larger one as invalid', async () => {
    const padded = (bytes: number) => {
      const base = JSON.stringify([hit()]);
      return base.slice(0, -1) + ' '.repeat(bytes - base.length) + ']';
    };
    const streamed = (text: string) => {
      const bytes = new TextEncoder().encode(text);
      let sent = 0;
      // In chunks and without Content-Length, as a chunked answer comes.
      return new Response(
        new ReadableStream<Uint8Array>({
          pull(c) {
            if (sent >= bytes.length) return c.close();
            c.enqueue(bytes.slice(sent, sent + 16 * 1024));
            sent += 16 * 1024;
          },
        }),
        { status: 200 },
      );
    };

    fetchMock.mockImplementationOnce(async () => streamed(padded(MAX_BYTES)));
    await expect(geocode(BASE, 'Grosser Weg', 'de')).resolves.toHaveLength(1);
    vi.advanceTimersByTime(GAP_MS);

    fetchMock.mockImplementationOnce(async () => streamed(padded(MAX_BYTES + 1)));
    await expect(geocode(BASE, 'Zu grosser Weg', 'de')).rejects.toMatchObject({ reason: 'invalid' });
    vi.advanceTimersByTime(GAP_MS);

    fetchMock.mockImplementationOnce(
      async () => new Response(JSON.stringify([hit()]), { status: 200, headers: { 'Content-Length': String(MAX_BYTES + 1) } }),
    );
    await expect(geocode(BASE, 'Angekuendigt grosser Weg', 'de')).rejects.toMatchObject({ reason: 'invalid' });
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });
});
