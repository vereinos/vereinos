// The address search online (2h-iii-b): the browser asks Nominatim (or the
// instance of IMKEREI_GEOCODER) on a click only, never the module. Within
// the usage policy of Nominatim: at most one request per second from this
// page, no retry, the same search never twice (cached in the memory of the
// page, never in the storage of the browser), a Referer naming the origin.
// The answer is from a third party: checked strictly, rendered as text only.
import type { GeocoderConfig } from '@/types';

export type { GeocoderConfig };

/** A checked hit: the name as text, the place and the zoom of the map on it. */
export interface GeocodeHit {
  name: string;
  lat: number;
  lng: number;
  zoom: number;
}

export const MIN_QUERY = 3;
export const MAX_QUERY = 200;
export const LIMIT = 5;
/** At most one request per second (the policy of Nominatim). */
export const GAP_MS = 1000;
export const TIMEOUT_MS = 10_000;
export const MAX_NAME = 300;
/** The largest answer read: five hits are a few KiB, more is not Nominatim. */
export const MAX_BYTES = 256 * 1024;
const MAX_CACHED = 50;

export type GeocodeFailure = 'busy' | 'failed' | 'invalid';

export class GeocodeError extends Error {
  constructor(readonly reason: GeocodeFailure) {
    super(`geocoder: ${reason}`);
    this.name = 'GeocodeError';
  }
}

/** The host the search goes to, for the hint at the button. */
export function geocoderHost(base: string): string {
  try {
    return new URL(base).host;
  } catch {
    return base;
  }
}

/** <base>/search with the query encoded, jsonv2, 5 hits, in the language of the UI. */
export function searchUrl(base: string, q: string, language: 'de' | 'en'): string {
  const params = new URLSearchParams({ q, format: 'jsonv2', limit: String(LIMIT), 'accept-language': language });
  return `${base}/search?${params.toString()}`;
}

/** The zoom of the map on a hit: a street or an address 17, a village or a district 14, more 11. */
export function zoomOf(placeRank: number): number {
  if (placeRank >= 26) return 17;
  if (placeRank >= 16) return 14;
  return 11;
}

const DECIMAL = /^-?\d{1,3}(\.\d{1,15})?$/;

/** A coordinate as Nominatim sends it (a string, sometimes a number), NaN for anything else. */
function coordinate(v: unknown): number {
  if (typeof v === 'number') return v;
  if (typeof v === 'string' && DECIMAL.test(v)) return Number(v);
  return NaN;
}

/**
 * The hits of a jsonv2 answer. Not a list: an error. An entry without a
 * name, with a name too long, a place out of range or no place_rank is
 * dropped.
 */
export function parseHits(data: unknown): GeocodeHit[] {
  if (!Array.isArray(data)) throw new GeocodeError('invalid');
  const hits: GeocodeHit[] = [];
  for (const entry of data.slice(0, LIMIT)) {
    if (typeof entry !== 'object' || entry === null) continue;
    const e = entry as Record<string, unknown>;
    const name = typeof e.display_name === 'string' ? e.display_name.trim() : '';
    const lat = coordinate(e.lat);
    const lng = coordinate(e.lon);
    const rank = e.place_rank;
    if (name === '' || name.length > MAX_NAME) continue;
    if (!(Math.abs(lat) <= 90) || !(Math.abs(lng) <= 180)) continue;
    if (typeof rank !== 'number' || !Number.isFinite(rank)) continue;
    hits.push({ name, lat, lng, zoom: zoomOf(rank) });
  }
  return hits;
}

/** The body of res as text, "invalid" past MAX_BYTES without reading the rest. */
async function readCapped(res: Response): Promise<string> {
  if (Number(res.headers.get('Content-Length')) > MAX_BYTES) {
    await res.body?.cancel().catch(() => {});
    throw new GeocodeError('invalid');
  }
  if (!res.body) return '';
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let size = 0;
  let text = '';
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.byteLength;
    if (size > MAX_BYTES) {
      await reader.cancel().catch(() => {});
      throw new GeocodeError('invalid');
    }
    text += decoder.decode(value, { stream: true });
  }
  return text + decoder.decode();
}

// One throttle and one cache per page: every search field of the page shares them.
let lastRequest = -Infinity;
let inFlight = false;
const cache = new Map<string, GeocodeHit[]>();

/** Milliseconds until the next request may go; 0 when it may go now. */
export function waitMs(now = Date.now()): number {
  return inFlight ? GAP_MS : Math.max(0, lastRequest + GAP_MS - now);
}

/** Forgets the throttle and the cache, as a reload of the page does (tests). */
export function resetGeocoder() {
  lastRequest = -Infinity;
  inFlight = false;
  cache.clear();
}

/**
 * Searches q (trimmed, 3–200 characters) at the geocoder. A search in the
 * cache answers without a request; else a request within a second of the
 * last one or while one runs fails with "busy" and sends nothing.
 */
export async function geocode(base: string, q: string, language: 'de' | 'en'): Promise<GeocodeHit[]> {
  const url = searchUrl(base, q.trim(), language);
  const known = cache.get(url);
  if (known) return known;
  if (waitMs() > 0) throw new GeocodeError('busy');
  inFlight = true;
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), TIMEOUT_MS);
  let data: unknown;
  try {
    // The ingress sends no-referrer; the policy wants a Referer, the
    // origin of the module's subdomain is enough. No cookies.
    const res = await fetch(url, { credentials: 'omit', referrerPolicy: 'strict-origin', signal: abort.signal });
    if (!res.ok) throw new GeocodeError('failed');
    data = JSON.parse(await readCapped(res));
  } catch (err) {
    throw err instanceof GeocodeError ? err : new GeocodeError('failed');
  } finally {
    clearTimeout(timer);
    // The second counts from the answer: never two requests within one.
    inFlight = false;
    lastRequest = Date.now();
  }
  const hits = parseHits(data);
  if (cache.size >= MAX_CACHED) cache.delete(cache.keys().next().value!);
  cache.set(url, hits);
  return hits;
}
