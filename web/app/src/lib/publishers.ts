// The publishers of modules the club subscribed to (Verwaltung → Module →
// Anbieter): GET, POST and DELETE /api/v1/modules/publishers. Every call
// needs core.modules.manage; POST and DELETE also a freshly confirmed
// session (403 reauth_required) and never come from a web terminal.
import { apiCall } from './api';
import { isPublisher, PUBLISHER_VEREINOS } from './modules';

const PUBLISHERS = '/api/v1/modules/publishers';

/** Results of a fetch of a catalog; each has a text under modules.publishers.result.<code>. */
export const FETCH_RESULTS = ['ok', 'unchanged', 'unreachable', 'too_large', 'invalid_signature', 'invalid_catalog'] as const;
export type FetchResult = (typeof FETCH_RESULTS)[number];

/** The first fetch after adding: a result, or "pending" when it has not ended yet. */
export type FirstFetch = FetchResult | 'pending';

/** browser: subscribed here; server: entered on the server, cannot end here. */
export type PublisherSource = 'browser' | 'server';

export interface Publisher {
  publisher: string;
  source: PublisherSource;
  /** The address of the catalog; "" for one entered on the server. */
  url: string;
  /** SHA256:<base64> of its key. */
  fingerprint: string;
  /** When its valid catalog was issued; null without one. */
  issued: string | null;
  lastFetchAt: string | null;
  /** "" before the first fetch and for one entered on the server. */
  lastFetchResult: FetchResult | '';
  /** Its installed modules. */
  modules: { id: string; name: Record<string, string> }[];
}

/** The longest address the core takes. */
export const MAX_URL = 512;

const isString = (v: unknown): v is string => typeof v === 'string';
const isNullableString = (v: unknown): v is string | null => v === null || isString(v);

function toPublisher(v: unknown): Publisher {
  const p = (v ?? {}) as Record<string, unknown>;
  const mods = p.modules;
  if (
    !isPublisher(p.publisher) ||
    p.publisher === PUBLISHER_VEREINOS ||
    (p.source !== 'browser' && p.source !== 'server') ||
    !isString(p.url) ||
    !isString(p.fingerprint) ||
    !isNullableString(p.issued) ||
    !isNullableString(p.last_fetch_at) ||
    !(p.last_fetch_result === '' || (FETCH_RESULTS as readonly unknown[]).includes(p.last_fetch_result)) ||
    !Array.isArray(mods)
  ) {
    throw new Error('invalid publisher');
  }
  return {
    publisher: p.publisher,
    source: p.source,
    url: p.url,
    fingerprint: p.fingerprint,
    issued: p.issued,
    lastFetchAt: p.last_fetch_at,
    lastFetchResult: p.last_fetch_result as FetchResult | '',
    modules: mods.map((m) => {
      const x = (m ?? {}) as Record<string, unknown>;
      if (!isString(x.id) || typeof x.name !== 'object' || x.name === null) throw new Error('invalid module');
      return { id: x.id, name: x.name as Record<string, string> };
    }),
  };
}

export function toPublishers(body: unknown): Publisher[] {
  const list = ((body ?? {}) as Record<string, unknown>).publishers;
  if (!Array.isArray(list)) throw new Error('invalid publishers');
  return list.map(toPublisher);
}

/** The publishers; 503 supervisor_off or supervisor_unavailable without supervisor. */
export async function getPublishers(signal?: AbortSignal): Promise<Publisher[]> {
  return toPublishers(await apiCall('GET', PUBLISHERS, undefined, signal));
}

/**
 * Subscribes to the catalog of a publisher and waits for its first fetch
 * (at most about 20 seconds, then "pending"). 400 invalid_publisher,
 * invalid_url, invalid_key; 409 publisher_exists, too_many_publishers.
 */
export async function addPublisher(publisher: string, url: string, key: string): Promise<{ publisher: Publisher; firstFetch: FirstFetch }> {
  const body = (await apiCall('POST', PUBLISHERS, { publisher, url, key }, undefined, 45_000)) as Record<string, unknown> | null;
  const first = body?.first_fetch;
  if (first !== 'pending' && !(FETCH_RESULTS as readonly unknown[]).includes(first)) throw new Error('invalid answer');
  return { publisher: toPublisher(body?.publisher), firstFetch: first as FirstFetch };
}

/** Ends the subscription; 409 server_managed, 404 not_found. */
export async function removePublisher(publisher: string): Promise<void> {
  await apiCall('DELETE', `${PUBLISHERS}/${encodeURIComponent(publisher)}`);
}

/** Fetches the catalog of a subscription now; the result, or "pending" after about 20 seconds. 404 not_found. */
export async function fetchPublisherNow(publisher: string): Promise<FirstFetch> {
  const body = (await apiCall('POST', `${PUBLISHERS}/${encodeURIComponent(publisher)}/fetch`, undefined, undefined, 45_000)) as Record<string, unknown> | null;
  const result = body?.result;
  if (result !== 'pending' && !(FETCH_RESULTS as readonly unknown[]).includes(result)) throw new Error('invalid answer');
  return result as FirstFetch;
}

/**
 * Fetches the catalogs of the subscriptions whose last fetch is missing or
 * at least 15 minutes ago (the core decides); per publisher the result or
 * "pending". Empty when none was due.
 */
export async function refreshPublishers(): Promise<Record<string, FirstFetch>> {
  const body = (await apiCall('POST', `${PUBLISHERS}/refresh`, undefined, undefined, 45_000)) as Record<string, unknown> | null;
  const results = body?.results;
  if (typeof results !== 'object' || results === null || Array.isArray(results)) throw new Error('invalid answer');
  const out: Record<string, FirstFetch> = {};
  for (const [p, r] of Object.entries(results)) {
    if (r !== 'pending' && !(FETCH_RESULTS as readonly unknown[]).includes(r)) throw new Error('invalid answer');
    out[p] = r as FirstFetch;
  }
  return out;
}

/** The steps of the assistant "Add publisher" a draft can resume at. */
export type DraftStep = 'explain' | 'details' | 'confirm';

/**
 * What "Later" keeps of the assistant in this browser: short name,
 * address and key are public details of the publisher, nothing secret.
 * replaces is the subscription the person added in the assistant and is
 * correcting, with the fingerprint it had then: adding again ends it
 * first, but only while it still has that fingerprint.
 */
export interface PublisherDraft {
  step: DraftStep;
  name: string;
  url: string;
  key: string;
  replaces?: { publisher: string; fingerprint: string };
}

const DRAFT_KEY = 'vos.modulePublishers.draft';

function storage(): Storage | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined; // blocked, e.g. by privacy settings
  }
}

const isReplaces = (v: unknown): v is { publisher: string; fingerprint: string } =>
  typeof v === 'object' &&
  v !== null &&
  typeof (v as Record<string, unknown>).publisher === 'string' &&
  typeof (v as Record<string, unknown>).fingerprint === 'string';

/**
 * The draft "Later" kept for account, or null. A draft of another account
 * (someone else signed in here meanwhile) is dropped, never used.
 */
export function loadPublisherDraft(account: string | undefined): PublisherDraft | null {
  try {
    const raw = storage()?.getItem(DRAFT_KEY);
    if (!raw) return null;
    const d = JSON.parse(raw) as Record<string, unknown>;
    if (
      !account ||
      d.account !== account ||
      (d.step !== 'explain' && d.step !== 'details' && d.step !== 'confirm') ||
      typeof d.name !== 'string' ||
      typeof d.url !== 'string' ||
      typeof d.key !== 'string' ||
      (d.replaces !== undefined && !isReplaces(d.replaces))
    ) {
      clearPublisherDraft();
      return null;
    }
    const replaces = isReplaces(d.replaces) ? { publisher: d.replaces.publisher, fingerprint: d.replaces.fingerprint } : undefined;
    return { step: d.step, name: d.name, url: d.url, key: d.key, ...(replaces ? { replaces } : {}) };
  } catch {
    return null;
  }
}

/** Keeps d for account; without an account nothing is kept. */
export function savePublisherDraft(d: PublisherDraft, account: string | undefined): void {
  if (!account) return;
  try {
    storage()?.setItem(DRAFT_KEY, JSON.stringify({ account, ...d }));
  } catch {
    // full or blocked: "Later" then only lasts while the page is open
  }
}

export function clearPublisherDraft(): void {
  try {
    storage()?.removeItem(DRAFT_KEY);
  } catch {
    // blocked: nothing was kept
  }
}

/** Why name cannot be the short name of a publisher, or null. */
export function publisherNameProblem(name: string): 'empty' | 'vereinos' | 'form' | null {
  if (name === '') return 'empty';
  if (name.startsWith(PUBLISHER_VEREINOS)) return 'vereinos';
  return isPublisher(name) ? null : 'form';
}

/** Why url cannot be the address of a catalog, or null: https only, no user data, query or fragment. */
export function catalogUrlProblem(url: string): 'empty' | 'https' | 'form' | null {
  if (url === '') return 'empty';
  let u: URL;
  try {
    u = new URL(url);
  } catch {
    return 'form';
  }
  if (u.protocol !== 'https:') return 'https';
  if (url.length > MAX_URL || u.username || u.password || u.search || url.includes('?') || url.includes('#') || /\s/.test(url) || !u.hostname) {
    return 'form';
  }
  return null;
}

/** The key blob of "ssh-ed25519 <base64> [comment, may have several words]" on one line, or null. */
export function keyBlob(key: string): Uint8Array<ArrayBuffer> | null {
  const line = key.trim();
  if (/[\r\n]/.test(line)) return null;
  const f = line.split(/\s+/);
  if (f.length < 2 || f[0] !== 'ssh-ed25519' || !/^[A-Za-z0-9+/]+={0,2}$/.test(f[1] ?? '')) return null;
  let bin: string;
  try {
    bin = atob(f[1] ?? '');
  } catch {
    return null;
  }
  const blob = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  // string "ssh-ed25519" (4 + 11 bytes) and the 32-byte key (4 + 32 bytes).
  const head = [0, 0, 0, 11, ...Array.from('ssh-ed25519', (c) => c.charCodeAt(0)), 0, 0, 0, 32];
  if (blob.length !== head.length + 32 || head.some((b, i) => blob[i] !== b)) return null;
  return blob;
}

/** SHA256:<base64 without padding> of a key blob, as ssh-keygen -l shows it. */
export async function fingerprintOf(blob: Uint8Array<ArrayBuffer>): Promise<string> {
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', blob));
  return `SHA256:${btoa(String.fromCharCode(...digest)).replace(/=+$/, '')}`;
}

/** The fingerprint in groups of four after "SHA256:", easier to compare by reading aloud. */
export function fingerprintGroups(fp: string): string {
  const body = fp.startsWith('SHA256:') ? fp.slice('SHA256:'.length) : fp;
  return `SHA256: ${(body.match(/.{1,4}/g) ?? []).join(' ')}`;
}
