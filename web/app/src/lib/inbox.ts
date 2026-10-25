// The inbox of the signed-in member (/api/v1/inbox, docs/postfach.md):
// documents the club delivered with proof, the download and the consent to
// digital delivery with the state of its wizard.
import { apiCall } from './api';
import { ApiError } from './auth';
import type { ByLang } from './notifications';

const BASE = '/api/v1/inbox';

export const INBOX_PATH = '/postfach';
/** ?einwilligung starts the consent wizard (settings menu). */
export const CONSENT_PARAM = 'einwilligung';
/** The desk source of the wizard reminder; its card has "Not now". */
export const CONSENT_SOURCE = 'core.inbox-consent';

export type Prompt = 'open' | 'later' | 'dismissed';

export interface InboxDocument {
  /** ID of the delivery, also in /postfach/<id>. */
  id: string;
  source: string;
  kind: string;
  title: ByLang;
  filename: string;
  size: number;
  way: 'digital' | 'print';
  deliveredAt: Date;
  hintAt?: Date;
  openedAt?: Date;
}

export interface Consent {
  /** The account belongs to an active member, who may consent. */
  member: boolean;
  given: boolean;
  since?: Date;
  by?: 'self' | 'admin';
  prompt: Prompt;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function date(v: unknown): Date | undefined {
  if (typeof v !== 'string') return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

function byLang(v: unknown): ByLang | undefined {
  if (!isRecord(v)) return undefined;
  const out: ByLang = {};
  for (const [lang, s] of Object.entries(v)) {
    if (typeof s === 'string' && s !== '') out[lang] = s;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

function toDocument(v: unknown): InboxDocument | undefined {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.source !== 'string' || typeof v.filename !== 'string') return undefined;
  const title = byLang(v.title);
  const deliveredAt = date(v.deliveredAt);
  if (!title || !deliveredAt) return undefined;
  const d: InboxDocument = {
    id: v.id,
    source: v.source,
    kind: typeof v.kind === 'string' ? v.kind : '',
    title,
    filename: v.filename,
    size: typeof v.size === 'number' ? v.size : 0,
    way: v.way === 'print' ? 'print' : 'digital',
    deliveredAt,
  };
  const hintAt = date(v.hintAt);
  if (hintAt) d.hintAt = hintAt;
  const openedAt = date(v.openedAt);
  if (openedAt) d.openedAt = openedAt;
  return d;
}

/** Reads an answer of GET /api/v1/inbox; entries that do not fit are left out. */
export function parseInbox(body: unknown): InboxDocument[] {
  if (!isRecord(body) || !Array.isArray(body.items)) throw new ApiError(200, 'invalid_response');
  return body.items.map(toDocument).filter((d): d is InboxDocument => d !== undefined);
}

export async function listInbox(signal?: AbortSignal): Promise<InboxDocument[]> {
  return parseInbox(await apiCall('GET', BASE, undefined, signal));
}

/** Where the PDF downloads; the first complete download counts as opened. */
export function fileUrl(id: string): string {
  return `${BASE}/${encodeURIComponent(id)}/file`;
}

const PROMPTS: Prompt[] = ['open', 'later', 'dismissed'];

/** Reads an answer of GET or PUT /api/v1/inbox/consent. */
export function parseConsent(body: unknown): Consent {
  if (!isRecord(body) || typeof body.given !== 'boolean') throw new ApiError(200, 'invalid_response');
  const c: Consent = {
    member: body.member === true,
    given: body.given,
    prompt: PROMPTS.includes(body.prompt as Prompt) ? (body.prompt as Prompt) : 'open',
  };
  const since = date(body.since);
  if (since) c.since = since;
  if (body.by === 'self' || body.by === 'admin') c.by = body.by;
  return c;
}

export async function getConsent(signal?: AbortSignal): Promise<Consent> {
  return parseConsent(await apiCall('GET', `${BASE}/consent`, undefined, signal));
}

/** Gives or withdraws the consent to digital delivery. */
export async function setConsent(given: boolean): Promise<Consent> {
  return parseConsent(await apiCall('PUT', `${BASE}/consent`, { given }));
}

/** What the member chose in the wizard: remind later, no more hints, or start again. */
export async function setPrompt(prompt: Prompt): Promise<Consent> {
  return parseConsent(await apiCall('PUT', `${BASE}/consent`, { prompt }));
}
