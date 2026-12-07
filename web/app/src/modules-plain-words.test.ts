import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';

/** Words for the person who runs the server, not for the club. */
const TECHNICAL = /supervisor|docker|digest|schnappschuss|snapshot|sudo|\/etc\/|vos-core /i;

/** Only the folded part for the person who runs the server may name them. */
const SERVER_ONLY = 'modules.server.';

function texts(value: unknown, path: string): [string, string][] {
  if (typeof value === 'string') return [[path, value]];
  if (value && typeof value === 'object') return Object.entries(value).flatMap(([k, v]) => texts(v, `${path}.${k}`));
  return [];
}

describe.each([
  ['de', de],
  ['en', en],
] as const)('module texts in %s', (_, locale) => {
  it('keep commands, paths and the technical words in the server part', () => {
    const shown = texts(locale.modules, 'modules').filter(([key]) => !key.startsWith(SERVER_ONLY));
    expect(shown.length).toBeGreaterThan(100);
    expect(shown.filter(([, text]) => TECHNICAL.test(text))).toEqual([]);
    expect(texts(locale.modules.server, 'modules.server').some(([, text]) => TECHNICAL.test(text))).toBe(true);
  });
});
