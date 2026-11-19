import { describe, expect, it } from 'vitest';
import { api } from './lib/api';
import de from './locales/de.json';
import en from './locales/en.json';

// Acceptance rule (3c-ii): a filling books jars and parts against the stock
// and lots of the server, so it never goes offline: no command of
// lib/save.ts, nothing in the offline queue. Only the API client posts it.
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

const code = (source: string) => source.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');

/** A POST to …/fillings, as request('POST', `/api/honey/lots/${…}/fillings`) has it. */
const POST_FILLINGS = /['"]POST['"][\s\S]{0,120}\/fillings\b/;

describe('fillings go online only', () => {
  it('found the sources', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
    expect(code(sources['./lib/api.ts']!)).toMatch(POST_FILLINGS);
  });

  for (const file of ['./lib/save.ts', './lib/queue.ts', './lib/sync.ts', './lib/offline.ts']) {
    it(`${file} knows nothing of honey`, () => {
      expect(code(sources[file]!)).not.toMatch(/fillings|\/api\/honey/);
    });
  }

  for (const [file, content] of Object.entries(sources)) {
    if (file === './lib/api.ts') continue;
    it(`${file} does not POST a filling itself`, () => {
      expect(code(content)).not.toMatch(POST_FILLINGS);
    });
  }

  it('the API client posts a filling with request, not through a command', () => {
    expect(api).toHaveProperty('createFillings');
    expect(code(sources['./lib/api.ts']!)).toMatch(/createFillings:[^\n]*request<FillingResult>\('POST'/);
  });
});

describe('texts of the honey pages', () => {
  const lookup = (locale: object, key: string) =>
    key.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], locale);
  for (const [file, content] of Object.entries(sources)) {
    if (!file.startsWith('./pages/honey/') && file !== './lib/honey.ts') continue;
    it(`${file} uses only keys that exist in de and en`, () => {
      const keys = [...code(content).matchAll(/'((?:honey|harvest|inventory)\.[A-Za-z0-9_.]+)'/g)].map((m) => m[1]!);
      expect(keys.length).toBeGreaterThan(0);
      for (const locale of [de, en]) {
        expect(keys.filter((k) => lookup(locale, k) === undefined && lookup(locale, `${k}_one`) === undefined)).toEqual([]);
      }
    });
  }
});
