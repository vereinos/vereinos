// Notifications of the signed-in account (/api/v1/notifications,
// docs/benachrichtigungen.md): the list, marking as read and what the
// account wants to get from which module.
import { apiCall } from './api';
import { ApiError } from './auth';
import { safeHref } from './desk';

const BASE = '/api/v1/notifications';

export const NOTIFICATIONS_PATH = '/benachrichtigungen';
export const NOTIFICATION_SETTINGS_PATH = '/einstellungen/benachrichtigungen';
/** Entries per page of the list. */
export const PAGE_SIZE = 20;

export type Importance = 'low' | 'normal' | 'high';
export type ByLang = Record<string, string>;

export interface Notification {
  id: string;
  source: string;
  /** Name of the sending module by language; missing for the core. */
  sourceName?: ByLang;
  kind: string;
  importance: Importance;
  title: ByLang;
  text?: ByLang;
  /** A core path ("/…") or an absolute http(s) URL; checked again here. */
  url?: string;
  createdAt: Date;
  read: boolean;
}

export interface Page {
  items: Notification[];
  more: boolean;
}

export interface KindSetting {
  kind: string;
  name: ByLang;
  muted: boolean;
}

export interface SourceSetting {
  source: string;
  name: ByLang;
  muted: boolean;
  kinds: KindSetting[];
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function byLang(v: unknown): ByLang | undefined {
  if (!isRecord(v)) return undefined;
  const out: ByLang = {};
  for (const [lang, s] of Object.entries(v)) {
    if (typeof s === 'string' && s !== '') out[lang] = s;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

/** The text in lang, else English, German or any. */
export function inLang(text: ByLang, lang: string): string {
  return text[lang] || text.en || text.de || Object.values(text).find(Boolean) || '';
}

const IMPORTANCE: Importance[] = ['low', 'normal', 'high'];

function toNotification(v: unknown): Notification | undefined {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.source !== 'string' || typeof v.kind !== 'string') return undefined;
  const title = byLang(v.title);
  const createdAt = typeof v.createdAt === 'string' ? new Date(v.createdAt) : undefined;
  if (!title || !createdAt || Number.isNaN(createdAt.getTime())) return undefined;
  const n: Notification = {
    id: v.id,
    source: v.source,
    kind: v.kind,
    importance: IMPORTANCE.includes(v.importance as Importance) ? (v.importance as Importance) : 'normal',
    title,
    createdAt,
    read: v.read === true,
  };
  const sourceName = byLang(v.sourceName);
  if (sourceName) n.sourceName = sourceName;
  const text = byLang(v.text);
  if (text) n.text = text;
  const url = safeHref(v.url);
  if (url) n.url = url;
  return n;
}

/** Reads an answer of GET /api/v1/notifications; entries that do not fit are left out. */
export function parsePage(body: unknown): Page {
  if (!isRecord(body) || !Array.isArray(body.items)) throw new ApiError(200, 'invalid_response');
  const items = body.items.map(toNotification).filter((n): n is Notification => n !== undefined);
  return { items, more: body.more === true };
}

/** The newest notifications, or those older than before. */
export async function listNotifications(before?: string, signal?: AbortSignal): Promise<Page> {
  const q = new URLSearchParams({ limit: String(PAGE_SIZE) });
  if (before) q.set('before', before);
  return parsePage(await apiCall('GET', `${BASE}?${q}`, undefined, signal));
}

export async function markRead(id: string): Promise<void> {
  await apiCall('POST', `${BASE}/${encodeURIComponent(id)}/read`);
}

export async function markAllRead(): Promise<void> {
  await apiCall('POST', `${BASE}/read-all`);
}

/** Reads an answer of GET or PUT /api/v1/notifications/settings. */
export function parseSettings(body: unknown): SourceSetting[] {
  if (!isRecord(body) || !Array.isArray(body.sources)) throw new ApiError(200, 'invalid_response');
  const out: SourceSetting[] = [];
  for (const s of body.sources) {
    if (!isRecord(s) || typeof s.source !== 'string') continue;
    const kinds: KindSetting[] = [];
    for (const k of Array.isArray(s.kinds) ? s.kinds : []) {
      if (isRecord(k) && typeof k.kind === 'string') kinds.push({ kind: k.kind, name: byLang(k.name) ?? {}, muted: k.muted === true });
    }
    out.push({ source: s.source, name: byLang(s.name) ?? {}, muted: s.muted === true, kinds });
  }
  return out;
}

export async function getSettings(signal?: AbortSignal): Promise<SourceSetting[]> {
  return parseSettings(await apiCall('GET', `${BASE}/settings`, undefined, signal));
}

/** Stores the settings of one source; returns all settings as the core stored them. */
export async function saveSource(s: SourceSetting): Promise<SourceSetting[]> {
  const body = {
    sources: [{ source: s.source, muted: s.muted, kinds: s.kinds.map(({ kind, muted }) => ({ kind, muted })) }],
  };
  return parseSettings(await apiCall('PUT', `${BASE}/settings`, body));
}
