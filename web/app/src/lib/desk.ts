// The desk, the start page (/api/v1/desk, docs/schreibtisch.md): entries of
// the sections from the sources of the core, and the tiles of the account.
// Tiles are, for now, the modules the account may see and the tile "For me"
// with the pages for every member (both from GET /api/v1/topbar).
import { moduleName, parseTopbar, type ModuleEntry, type SelfServiceEntry } from '@vereinos/topbar/data';
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/desk';
const TOPBAR = '/api/v1/topbar';

export const SECTIONS = ['today', 'new', 'tiles', 'wizards'] as const;
export type Section = (typeof SECTIONS)[number];

/** How a tile draws its data (tiles section only). */
export const TILE_KINDS = ['count', 'list', 'event'] as const;
export type TileKind = (typeof TILE_KINDS)[number];

/** At most this many rows of a list tile are shown. */
export const MAX_ROWS = 5;

/** An i18n key below desk.text (core sources only) or texts by language. */
export type DeskText = { key: string } | { byLang: Record<string, string> };

export interface DeskItem {
  source: string;
  id: string;
  title: DeskText;
  text?: DeskText;
  /** A core path ("/…") or an absolute http(s) URL; checked again here. */
  url: string;
  at?: Date;
  count?: number;
  step?: { done: number; total: number };
  /** Tiles only: how to draw the entry. */
  kind?: TileKind;
  /** Tiles only, kind list: the rows, each with its own optional link. */
  rows?: DeskRow[];
}

export interface DeskRow {
  title: DeskText;
  url?: string;
}

export interface TileSetting {
  id: string;
  hidden: boolean;
}

export interface Desk {
  sections: Record<Section, DeskItem[]>;
  /** Sections at least one source is registered for. */
  active: Section[];
  /** Keys of the sources that did not answer this time. */
  unavailable: string[];
  /** Sections of those sources. */
  unavailableSections: Section[];
  tiles: TileSetting[];
}

const ID = /^[a-z0-9][a-z0-9.-]{0,63}$/;

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** A core path (not "//") or an absolute http(s) URL; anything else is undefined. */
export function safeHref(raw: unknown): string | undefined {
  if (typeof raw !== 'string' || raw === '' || /[\s\\]/.test(raw)) return undefined;
  if (raw.startsWith('/')) return raw.startsWith('//') ? undefined : raw;
  try {
    const u = new URL(raw);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : undefined;
  } catch {
    return undefined;
  }
}

function toText(v: unknown): DeskText | undefined {
  if (!isRecord(v)) return undefined;
  if (typeof v.key === 'string' && v.key !== '') return { key: v.key };
  if (!isRecord(v.byLang)) return undefined;
  const byLang: Record<string, string> = {};
  for (const [lang, s] of Object.entries(v.byLang)) {
    if (typeof s === 'string' && s !== '') byLang[lang] = s;
  }
  return Object.keys(byLang).length > 0 ? { byLang } : undefined;
}

const count = (v: unknown) => (typeof v === 'number' && Number.isInteger(v) && v >= 0 ? v : undefined);

function toItem(v: unknown): DeskItem | undefined {
  if (!isRecord(v) || typeof v.source !== 'string' || typeof v.id !== 'string') return undefined;
  const title = toText(v.title);
  const url = safeHref(v.url);
  if (!title || !url) return undefined;
  const item: DeskItem = { source: v.source, id: v.id, title, url };
  const text = toText(v.text);
  if (text) item.text = text;
  if (typeof v.at === 'string') {
    const at = new Date(v.at);
    if (!Number.isNaN(at.getTime())) item.at = at;
  }
  const n = count(v.count);
  if (n !== undefined) item.count = n;
  if (isRecord(v.step)) {
    const done = count(v.step.done);
    const total = count(v.step.total);
    if (done !== undefined && total !== undefined && total > 0 && done <= total) item.step = { done, total };
  }
  if (TILE_KINDS.includes(v.kind as TileKind)) item.kind = v.kind as TileKind;
  const rows = toRows(v.rows);
  if (rows.length > 0) item.rows = rows;
  return item;
}

/** The rows of a list tile with a title; a link that is not safe is left out. */
function toRows(v: unknown): DeskRow[] {
  const out: DeskRow[] = [];
  for (const r of Array.isArray(v) ? v : []) {
    const title = isRecord(r) ? toText(r.title) : undefined;
    if (!isRecord(r) || !title) continue;
    const row: DeskRow = { title };
    const url = safeHref(r.url);
    if (url) row.url = url;
    out.push(row);
  }
  return out.slice(0, MAX_ROWS);
}

const isSection = (v: unknown): v is Section => SECTIONS.includes(v as Section);

/** Reads an answer of GET /api/v1/desk; entries that do not fit are left out. */
export function parseDesk(body: unknown): Desk {
  if (!isRecord(body) || !isRecord(body.sections)) throw new ApiError(200, 'invalid_response');
  const sections = { today: [], new: [], tiles: [], wizards: [] } as Record<Section, DeskItem[]>;
  for (const s of SECTIONS) {
    const list = body.sections[s];
    for (const v of Array.isArray(list) ? list : []) {
      const item = toItem(v);
      if (item) sections[s].push(item);
    }
  }
  const sectionList = (v: unknown) => (Array.isArray(v) ? v.filter(isSection) : []);
  const tiles: TileSetting[] = [];
  for (const v of Array.isArray(body.tiles) ? body.tiles : []) {
    if (isRecord(v) && typeof v.id === 'string' && ID.test(v.id)) tiles.push({ id: v.id, hidden: v.hidden === true });
  }
  return {
    sections,
    active: sectionList(body.active),
    unavailable: Array.isArray(body.unavailable) ? body.unavailable.filter((k) => typeof k === 'string') : [],
    unavailableSections: sectionList(body.unavailableSections),
    tiles,
  };
}

/** The IANA time zone of the browser, for the "today" of the account. */
export function timeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? '';
  } catch {
    return '';
  }
}

export async function getDesk(signal?: AbortSignal): Promise<Desk> {
  const tz = timeZone();
  const url = tz ? `${BASE}?tz=${encodeURIComponent(tz)}` : BASE;
  return parseDesk(await apiCall('GET', url, undefined, signal));
}

/** Replaces the tile list of the account; returns what the core stored. */
export async function saveTiles(tiles: TileSetting[]): Promise<TileSetting[]> {
  const body = await apiCall('PUT', `${BASE}/tiles`, { tiles: tiles.map(({ id, hidden }) => ({ id, hidden })) });
  return parseDesk({ sections: {}, tiles: isRecord(body) ? body.tiles : [] }).tiles;
}

/** ID of the tile "For me": the pages of the modules for every member (provides.self_service). */
export const SELF_SERVICE_TILE = 'core.selfservice';

/** What the desk takes from the top bar: the modules the account may see and its pages for members, in the order of the bar. */
export interface DeskModules {
  modules: ModuleEntry[];
  selfService: SelfServiceEntry[];
}

export async function getModules(signal?: AbortSignal): Promise<DeskModules> {
  const data = parseTopbar(await apiCall('GET', TOPBAR, undefined, signal));
  if (!data) throw new ApiError(200, 'invalid_response');
  return { modules: data.modules, selfService: data.selfService };
}

export interface Tile {
  id: string;
  name: string;
  url: string;
  hidden: boolean;
  /** From a tiles source with the same ID. */
  count?: number;
  text?: DeskText;
  /** Data a module sent for the tile (source core.tiles), if any. */
  data?: TileData;
}

/** What a tile with data shows; url is where the tile leads. */
export type TileData =
  | { kind: 'count'; title: DeskText; count: number; url: string }
  /** title and url may be empty: the tile "For me" has neither a line of text nor a link of its own. */
  | { kind: 'list'; title: DeskText; rows: DeskRow[]; url: string }
  | { kind: 'event'; title: DeskText; at: Date; url: string };

/** The tile data of an entry, if its kind has what it needs. */
export function tileData(d: DeskItem): TileData | undefined {
  const base = { title: d.title, url: d.url };
  switch (d.kind) {
    case 'count':
      return d.count !== undefined ? { ...base, kind: 'count', count: d.count } : undefined;
    case 'list':
      return d.rows && d.rows.length > 0 ? { ...base, kind: 'list', rows: d.rows } : undefined;
    case 'event':
      return d.at ? { ...base, kind: 'event', at: d.at } : undefined;
    default:
      return undefined;
  }
}

/** The tile "For me" named name: a list of at most MAX_ROWS pages for members; undefined without pages. */
export function selfServiceTile(entries: SelfServiceEntry[], name: string): Tile | undefined {
  const rows: DeskRow[] = entries.slice(0, MAX_ROWS).map((e) => ({ title: { byLang: e.name }, url: e.url }));
  if (rows.length === 0) return undefined;
  return { id: SELF_SERVICE_TILE, name, url: '', hidden: false, data: { kind: 'list', title: { byLang: {} }, rows, url: '' } };
}

/**
 * The tiles in the order of the account: stored ones first, as stored;
 * modules without a stored place visible at the end, in the order of the
 * bar, then the tile "For me" (self). Stored IDs of modules that are gone,
 * and that of "For me" without pages, are left out (and drop out on the
 * next save).
 */
export function mergeTiles(modules: ModuleEntry[], settings: TileSetting[], data: DeskItem[], lang: string, self?: Tile): Tile[] {
  const byId = new Map(modules.map((m) => [m.id, m]));
  const extra = new Map(data.map((d) => [d.id, d]));
  const out: Tile[] = [];
  const seen = new Set<string>();
  const add = (m: ModuleEntry, hidden: boolean) => {
    seen.add(m.id);
    const tile: Tile = { id: m.id, name: moduleName(m, lang), url: m.url, hidden };
    const d = extra.get(m.id);
    const td = d && tileData(d);
    if (td) tile.data = td;
    else {
      if (d?.count !== undefined) tile.count = d.count;
      if (d?.text) tile.text = d.text;
    }
    out.push(tile);
  };
  for (const s of settings) {
    if (self && s.id === self.id && !seen.has(self.id)) {
      seen.add(self.id);
      out.push({ ...self, hidden: s.hidden });
      continue;
    }
    const m = byId.get(s.id);
    if (m && !seen.has(m.id)) add(m, s.hidden);
  }
  for (const m of modules) {
    if (!seen.has(m.id)) add(m, false);
  }
  if (self && !seen.has(self.id)) out.push(self);
  return out;
}

/** The text in lang, else English, German or any; keys go through t. */
export function deskText(text: DeskText, lang: string, t: (key: string) => string): string {
  if ('key' in text) return t(`desk.text.${text.key}`);
  const byLang = text.byLang;
  return byLang[lang] || byLang.en || byLang.de || Object.values(byLang).find(Boolean) || '';
}
