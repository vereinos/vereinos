import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';

// The text guide of the tooltips (docs/architektur.md §7): one sentence or
// two, at most 12 words (checked with some slack: 14), a full stop at the
// end, and the same placeholders in both languages.
const MAX_WORDS = 14;

function flatten(value: unknown, path = ''): [string, string][] {
  if (typeof value === 'string') return [[path, value]];
  if (value && typeof value === 'object') {
    return Object.entries(value).flatMap(([k, v]) => flatten(v, path ? `${path}.${k}` : k));
  }
  return [];
}

const placeholders = (text: string) => [...text.matchAll(/\{\{\s*(\w+)\s*\}\}/g)].map((m) => m[1]).sort();
const words = (text: string) => text.split(/\s+/).filter((w) => /[\p{L}\p{N}{]/u.test(w)).length;

const hints = { de: new Map(flatten(de.hint)), en: new Map(flatten(en.hint)) };

describe('hint texts', () => {
  it('exist in both languages with the same keys', () => {
    expect(hints.de.size).toBeGreaterThanOrEqual(18);
    expect([...hints.en.keys()].sort()).toEqual([...hints.de.keys()].sort());
  });

  for (const [lang, texts] of Object.entries(hints)) {
    for (const [key, text] of texts) {
      it(`${lang} hint.${key} is short and ends with a full stop`, () => {
        expect(words(text), text).toBeLessThanOrEqual(MAX_WORDS);
        expect(text.endsWith('.'), text).toBe(true);
      });
    }
  }

  for (const [key, text] of hints.de) {
    it(`hint.${key} has the same placeholders in de and en`, () => {
      expect(placeholders(hints.en.get(key) ?? '')).toEqual(placeholders(text));
    });
  }
});
