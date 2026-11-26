/** Contract topbar.v1 (sdk/contracts/topbar.v1.json), as the bar uses it. */
import { isLanguage, type Language } from '@vereinos/ui/lib/languages';
import { isNavIcon, type NavIcon } from './nav-icons';

/**
 * Event the bar fires after every successful load, with detail { groups }
 * (also empty); <vos-nav group> listens for it on the document.
 */
export const GROUPS_EVENT = 'vos-topbar-groups';

export const COUNTER_KEYS = ['notifications', 'inbox', 'chat'] as const;
export type CounterKey = (typeof COUNTER_KEYS)[number];

export interface Count {
  unread: number;
  url: string;
}

export interface ModuleEntry {
  id: string;
  name: Record<string, string>;
  url: string;
}

/** A page of a menu group: a page of one module, possibly on another host. */
export interface GroupPage {
  module: string;
  label: Record<string, string>;
  icon?: NavIcon;
  url: string;
}

/** A menu group of the core (provides.group of the modules, sdk/topbar.md). */
export interface GroupEntry {
  id: string;
  name: Record<string, string>;
  url: string;
  pages: GroupPage[];
}

/** A page of a module for every member (provides.self_service, sdk/topbar.md): shown under "For me". */
export interface SelfServiceEntry {
  module: string;
  name: Record<string, string>;
  url: string;
}

export interface TopbarData {
  displayName: string;
  /** The language the account chose in the core; missing while it chose none or sent an unknown code. */
  language?: Language;
  coreUrl: string;
  modules: ModuleEntry[];
  /** Menu groups: one tile instead of their modules; empty when the core sends none. */
  groups: GroupEntry[];
  /** Pages for every member, under "For me"; empty when the core sends none. */
  selfService: SelfServiceEntry[];
  /** The administration area of the core; only for accounts with an administration right. */
  admin?: { url: string };
  /** A guest account: the bar shows only its modules and the menu of a guest. */
  guest: boolean;
  counters: Partial<Record<CounterKey, Count>>;
}

/** An absolute http(s) URL, normalized, or undefined for anything else. */
export function safeUrl(raw: unknown): string | undefined {
  if (typeof raw !== 'string') return undefined;
  try {
    const u = new URL(raw);
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.href : undefined;
  } catch {
    return undefined;
  }
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

const ID = /^[a-z][a-z0-9-]{1,31}$/;

/** The string values of a record; undefined unless one of them is a German or English text. */
function texts(v: unknown): Record<string, string> | undefined {
  if (!isRecord(v)) return undefined;
  const out: Record<string, string> = {};
  for (const [lang, value] of Object.entries(v)) {
    if (typeof value === 'string') out[lang] = value;
  }
  return out.de?.trim() || out.en?.trim() ? out : undefined;
}

/** The menu groups of an answer: a page with an invalid address, label or symbol is left out, a group without a valid page as well. */
function parseGroups(raw: unknown): GroupEntry[] {
  const out: GroupEntry[] = [];
  for (const g of Array.isArray(raw) ? raw : []) {
    if (!isRecord(g) || typeof g.id !== 'string' || !ID.test(g.id)) continue;
    const name = texts(g.name);
    const url = safeUrl(g.url);
    if (!name || !url) continue;
    const pages: GroupPage[] = [];
    for (const p of Array.isArray(g.pages) ? g.pages : []) {
      if (!isRecord(p) || typeof p.module !== 'string' || !ID.test(p.module)) continue;
      const label = texts(p.label);
      const pageUrl = safeUrl(p.url);
      if (!label || !pageUrl) continue;
      if (p.icon !== undefined && !(typeof p.icon === 'string' && isNavIcon(p.icon))) continue;
      pages.push({ module: p.module, label, ...(p.icon !== undefined ? { icon: p.icon as NavIcon } : {}), url: pageUrl });
    }
    if (pages.length > 0) out.push({ id: g.id, name, url, pages });
  }
  return out;
}

/** The pages for every member: an entry with an invalid address, module or without a German or English name is left out. */
function parseSelfService(raw: unknown): SelfServiceEntry[] {
  const out: SelfServiceEntry[] = [];
  for (const e of Array.isArray(raw) ? raw : []) {
    if (!isRecord(e) || typeof e.module !== 'string' || !ID.test(e.module)) continue;
    const name = texts(e.name);
    const url = safeUrl(e.url);
    if (name && url) out.push({ module: e.module, name, url });
  }
  return out;
}

/**
 * Reads an answer of GET /api/v1/topbar. Entries that do not fit the
 * contract are left out, unknown counter keys ignored; undefined if the
 * answer as a whole does not fit.
 */
export function parseTopbar(body: unknown): TopbarData | undefined {
  if (!isRecord(body) || !isRecord(body.account) || typeof body.account.displayName !== 'string') return undefined;
  const modules: ModuleEntry[] = [];
  for (const m of Array.isArray(body.modules) ? body.modules : []) {
    if (!isRecord(m) || typeof m.id !== 'string' || !isRecord(m.name)) continue;
    const url = safeUrl(m.url);
    if (!url) continue;
    const name: Record<string, string> = {};
    for (const [lang, value] of Object.entries(m.name)) {
      if (typeof value === 'string') name[lang] = value;
    }
    modules.push({ id: m.id, name, url });
  }
  const counters: TopbarData['counters'] = {};
  if (isRecord(body.counters)) {
    for (const key of COUNTER_KEYS) {
      const c = body.counters[key];
      const url = isRecord(c) ? safeUrl(c.url) : undefined;
      if (isRecord(c) && url && typeof c.unread === 'number' && Number.isFinite(c.unread)) {
        counters[key] = { unread: Math.max(0, Math.floor(c.unread)), url };
      }
    }
  }
  const adminUrl = isRecord(body.admin) ? safeUrl(body.admin.url) : undefined;
  const language = body.account.language;
  return {
    displayName: body.account.displayName,
    ...(isLanguage(language) ? { language } : {}),
    coreUrl: typeof body.coreUrl === 'string' ? body.coreUrl : '',
    modules,
    groups: parseGroups(body.groups),
    selfService: parseSelfService(body.selfService),
    ...(adminUrl ? { admin: { url: adminUrl } } : {}),
    guest: body.account.guest === true,
    counters,
  };
}

/** Name of a module in lang, else English, German, any, or the ID. */
export function moduleName(m: ModuleEntry, lang: string): string {
  return localized(m.name, lang) || m.id;
}

/** Text of a name or label of the core in lang, else English, German or any. */
export function localized(texts: Record<string, string>, lang: string): string {
  return texts[lang] || texts.en || texts.de || Object.values(texts).find(Boolean) || '';
}

/** Badge text: the count, from 100 on "99+". */
export function badge(unread: number): string {
  return unread > 99 ? '99+' : String(unread);
}

/** Up to two initials of a display name. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const first = words[0];
  if (!first) return '';
  const last = words.length > 1 ? words[words.length - 1] : undefined;
  const letter = (w: string) => Array.from(w)[0] ?? '';
  return (letter(first) + (last ? letter(last) : '')).toLocaleUpperCase();
}
