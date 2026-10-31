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

/** Today and later days as YYYY-MM-DD in the time zone of the browser. */
export function day(offset = 0, timeZone = 'Europe/Berlin'): string {
  const d = new Date(Date.now() + offset * 86_400_000);
  return d.toLocaleDateString('sv-SE', { timeZone });
}
