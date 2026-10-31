import { readFileSync } from 'node:fs';

type Tree = { [key: string]: string | Tree };

export type T = (key: string, vars?: Record<string, string | number>) => string;

/**
 * The German texts of a web package (a module surface or the top bar),
 * read from web/<package>/src/locales/de.json, so the flows never copy
 * texts. The only thing taken from those packages.
 */
export function texts(pkg: string): T {
  const file = new URL(`../../${pkg}/src/locales/de.json`, import.meta.url);
  const tree = JSON.parse(readFileSync(file, 'utf8')) as Tree;
  return (key, vars = {}) => {
    let node: string | Tree | undefined = tree;
    for (const part of key.split('.')) node = typeof node === 'object' ? node[part] : undefined;
    if (typeof node !== 'string') throw new Error(`de.json of ${pkg} has no text ${key}`);
    // i18next writes {{name}}, the top bar {name}.
    return node.replace(/\{\{(\w+)\}\}|\{(\w+)\}/g, (_, a?: string, b?: string) => {
      const name = a ?? b ?? '';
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
