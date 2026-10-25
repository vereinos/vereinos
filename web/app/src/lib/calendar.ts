// Calendar of the signed-in account (/api/v1/calendar, docs/kalender.md):
// the events modules report, the sources for the filters and the secret
// iCal link.
import { apiCall } from './api';
import { ApiError } from './auth';
import { safeHref } from './desk';
import type { ByLang } from './notifications';

const BASE = '/api/v1/calendar';

export const CALENDAR_PATH = '/kalender';
/** Query parameters of the page: the source filter (deep link for modules) and a day of the week shown. */
export const SOURCE_PARAM = 'quelle';
export const DATE_PARAM = 'datum';

export interface CalendarEvent {
  id: string;
  source: string;
  title: ByLang;
  text?: ByLang;
  location?: string;
  /** A core path or an absolute http(s) URL; checked again here. */
  url?: string;
  allDay: boolean;
  /** Timed events. */
  start?: Date;
  end?: Date;
  /** All-day events: first day and the day after the last (YYYY-MM-DD). */
  startDate?: string;
  endDate?: string;
}

export interface CalendarSource {
  id: string;
  name: ByLang;
}

export interface CalendarPage {
  events: CalendarEvent[];
  sources: CalendarSource[];
  more: boolean;
}

export interface Feed {
  active: boolean;
  createdAt?: Date;
  /** Only right after creating it: the link cannot be shown again. */
  url?: string;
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

const DATE = /^\d{4}-\d{2}-\d{2}$/;

function toDate(v: unknown): Date | undefined {
  if (typeof v !== 'string') return undefined;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? undefined : d;
}

function toEvent(v: unknown): CalendarEvent | undefined {
  if (!isRecord(v) || typeof v.id !== 'string' || typeof v.source !== 'string') return undefined;
  const title = byLang(v.title);
  if (!title) return undefined;
  const e: CalendarEvent = { id: v.id, source: v.source, title, allDay: v.allDay === true };
  if (e.allDay) {
    if (typeof v.startDate !== 'string' || !DATE.test(v.startDate) || typeof v.endDate !== 'string' || !DATE.test(v.endDate)) return undefined;
    e.startDate = v.startDate;
    e.endDate = v.endDate;
  } else {
    const start = toDate(v.start);
    const end = toDate(v.end);
    if (!start || !end) return undefined;
    e.start = start;
    e.end = end;
  }
  const text = byLang(v.text);
  if (text) e.text = text;
  if (typeof v.location === 'string' && v.location !== '') e.location = v.location;
  const url = safeHref(v.url);
  if (url) e.url = url;
  return e;
}

/** Reads an answer of GET /api/v1/calendar; entries that do not fit are left out. */
export function parseCalendar(body: unknown): CalendarPage {
  if (!isRecord(body) || !Array.isArray(body.events)) throw new ApiError(200, 'invalid_response');
  const events = body.events.map(toEvent).filter((e): e is CalendarEvent => e !== undefined);
  const sources: CalendarSource[] = [];
  for (const s of Array.isArray(body.sources) ? body.sources : []) {
    if (isRecord(s) && typeof s.id === 'string') sources.push({ id: s.id, name: byLang(s.name) ?? {} });
  }
  return { events, sources, more: body.more === true };
}

/** The time zone of the browser, so "a day" is the day of the account. */
export function browserZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
  } catch {
    return '';
  }
}

/** Local calendar day as YYYY-MM-DD. */
export function isoDay(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** YYYY-MM-DD as local midnight, or undefined. */
export function parseDay(s: string | null): Date | undefined {
  if (!s || !DATE.test(s)) return undefined;
  const [y, m, d] = s.split('-').map(Number) as [number, number, number];
  const date = new Date(y, m - 1, d);
  return date.getFullYear() === y && date.getMonth() === m - 1 && date.getDate() === d ? date : undefined;
}

export function addDays(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);
}

/** Monday of the week of d (ISO 8601), local midnight. */
export function weekStart(d: Date): Date {
  return addDays(d, -((d.getDay() + 6) % 7));
}

/** Whether e takes place on the local day that starts at day. */
export function onDay(e: CalendarEvent, day: Date): boolean {
  if (e.allDay) {
    const key = isoDay(day);
    return (e.startDate ?? '') <= key && key < (e.endDate ?? '');
  }
  const next = addDays(day, 1);
  return !!e.start && !!e.end && e.start < next && e.end > day;
}

/** Events of the days [from, to) (local days), in the time zone of the browser. */
export async function listEvents(from: Date, to: Date, signal?: AbortSignal): Promise<CalendarPage> {
  const q = new URLSearchParams({ from: isoDay(from), to: isoDay(to) });
  const tz = browserZone();
  if (tz) q.set('tz', tz);
  return parseCalendar(await apiCall('GET', `${BASE}?${q}`, undefined, signal));
}

export function parseFeed(body: unknown): Feed {
  if (!isRecord(body) || typeof body.active !== 'boolean') throw new ApiError(200, 'invalid_response');
  const f: Feed = { active: body.active };
  const created = toDate(body.createdAt);
  if (created) f.createdAt = created;
  if (typeof body.url === 'string' && /^https?:\/\//.test(body.url)) f.url = body.url;
  return f;
}

export async function getFeed(signal?: AbortSignal): Promise<Feed> {
  return parseFeed(await apiCall('GET', `${BASE}/feed`, undefined, signal));
}

/** Makes a new link; an older one stops working at once. */
export async function createFeed(): Promise<Feed> {
  return parseFeed(await apiCall('POST', `${BASE}/feed`));
}

export async function deleteFeed(): Promise<void> {
  await apiCall('DELETE', `${BASE}/feed`);
}
