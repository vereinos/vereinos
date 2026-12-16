import { readFileSync } from 'node:fs';

type Tree = { [key: string]: string | Tree };

export type T = (key: string, vars?: Record<string, string | number>) => string;

/** The packages of the core surface under web/; every other one is a module. */
const CORE = new Set(['app', 'topbar', 'ui']);

/**
 * The texts of a web package (a module surface, the top bar or the core) in
 * lang, German by default, read from web/<package>/src/locales/<lang>.json
 * for the core and modules/<package>/web/src/locales/<lang>.json for a
 * module, so the flows never copy texts. The only thing taken from those
 * packages.
 */
export function texts(pkg: string, lang = 'de'): T {
  if (!/^[a-z]{2,3}(-[A-Za-z]+)?$/.test(lang)) throw new Error(`not a language code: ${lang}`);
  if (!/^[a-z][a-z0-9-]*$/.test(pkg)) throw new Error(`not a package: ${pkg}`);
  const dir = CORE.has(pkg) ? `../../${pkg}` : `../../../modules/${pkg}/web`;
  const file = new URL(`${dir}/src/locales/${lang}.json`, import.meta.url);
  const tree = JSON.parse(readFileSync(file, 'utf8')) as Tree;
  return (key, vars = {}) => {
    let node: string | Tree | undefined = tree;
    for (const part of key.split('.')) node = typeof node === 'object' ? node[part] : undefined;
    if (typeof node !== 'string') throw new Error(`${lang}.json of ${pkg} has no text ${key}`);
    return node.replace(/\{\{\s*(\w+)\s*\}\}/g, (_, name: string) => {
      const v = vars[name];
      if (v === undefined) throw new Error(`text ${key} needs ${name}`);
      return String(v);
    });
  };
}

/** A RegExp for names that start with text. */
export function startsWith(text: string): RegExp {
  return new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`);
}

/** The time zone of the browser (playwright.config.ts timezoneId). */
export const TIME_ZONE = 'Europe/Berlin';

/**
 * Today (offset 0) and later days as YYYY-MM-DD in the time zone of the
 * browser, as of now (ms since the epoch). Counted in calendar days, so a
 * change to or from summer time does not shift the result by a day.
 */
export function day(offset = 0, now = Date.now(), timeZone = TIME_ZONE): string {
  const today = new Date(now).toLocaleDateString('sv-SE', { timeZone });
  const [y, m, d] = today.split('-').map(Number) as [number, number, number];
  return new Date(Date.UTC(y, m - 1, d + offset)).toISOString().slice(0, 10);
}

/**
 * A RegExp for "today" that also holds if midnight passed a moment ago:
 * the surface may have computed its day just before midnight, the flow
 * checks just after. window is how far back that may be, in ms.
 */
export function todayPattern(window = 5 * 60_000, now = Date.now()): RegExp {
  const days = [...new Set([day(0, now - window), day(0, now)])];
  return new RegExp(`^(${days.join('|')})$`);
}
