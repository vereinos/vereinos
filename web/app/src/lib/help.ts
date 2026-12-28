// The built-in help pages of the core (/api/v1/hilfe, package docs/hilfe):
// readable without sign-in, rendered to HTML by the core from the
// embedded Markdown. Section IDs are the same in every language, so a
// link like helpHref('domain', 'dns') works in every language. A Go test
// (docs/hilfe) checks every such link in the sources against the pages.
// The core takes every language code and falls back per page to English,
// then German; HelpPage.lang names the language it delivered.
import { apiCall } from './api';
import { ApiError } from './auth';

const BASE = '/api/v1/hilfe';

export const HELP_PATH = '/hilfe';

export const HELP_PAGES = ['abteilungen', 'am-computer', 'angemeldet-bleiben', 'backup', 'backup-ausser-haus', 'backup-wiederherstellen', 'beitraege', 'beitraege-einzug', 'domain', 'e-mail', 'gaeste', 'gruppen', 'imkerei', 'imkerei-helfer', 'imkerei-varroa', 'imkerei-wanderung', 'import', 'kalender', 'kern-update', 'ki', 'ki-anwendungen', 'konfiguration', 'mitglieder-angaben', 'mitteilungen', 'module', 'module-anbieter', 'module-faehigkeiten', 'person-einrichten', 'personen', 'personenseite', 'rollen', 'rundmail', 'spenden', 'supervisor', 'system', 'terminal', 'transport', 'transport-struktur', 'verarbeitungsverzeichnis', 'wer-darf-was'] as const;
export type HelpPageId = (typeof HELP_PAGES)[number];

/** Path of a help page, with a section as #fragment. */
export function helpHref(page: HelpPageId, section?: string): string {
  return `${HELP_PATH}/${page}${section ? `#${section}` : ''}`;
}

export interface HelpSummary {
  id: string;
  title: string;
}

export interface HelpHeading {
  id: string;
  title: string;
}

export interface HelpPage {
  id: string;
  lang: string;
  title: string;
  /** Rendered by the core without raw HTML; shown only in pages/help.tsx. */
  html: string;
  headings: HelpHeading[];
}

const isString = (v: unknown): v is string => typeof v === 'string';

function invalid(): never {
  throw new ApiError(200, 'invalid_response');
}

function toEntry(v: unknown): HelpSummary {
  const e = (v ?? {}) as Record<string, unknown>;
  if (!isString(e.id) || !isString(e.title)) invalid();
  return { id: e.id, title: e.title };
}

export function toHelpPage(body: unknown): HelpPage {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!isString(b.id) || !isString(b.lang) || !isString(b.title) || !isString(b.html) || !Array.isArray(b.headings)) {
    invalid();
  }
  return { id: b.id, lang: b.lang, title: b.title, html: b.html, headings: b.headings.map(toEntry) };
}

export function toHelpList(body: unknown): HelpSummary[] {
  const b = (body ?? {}) as Record<string, unknown>;
  if (!Array.isArray(b.pages)) invalid();
  return b.pages.map(toEntry);
}

/** One page; 404 for an unknown page. */
export async function getHelpPage(id: string, lang: string, signal?: AbortSignal): Promise<HelpPage> {
  const url = `${BASE}/${encodeURIComponent(id)}?lang=${encodeURIComponent(lang)}`;
  return toHelpPage(await apiCall('GET', url, undefined, signal));
}

/** All pages with their titles. */
export async function listHelp(lang: string, signal?: AbortSignal): Promise<HelpSummary[]> {
  return toHelpList(await apiCall('GET', `${BASE}?lang=${encodeURIComponent(lang)}`, undefined, signal));
}
