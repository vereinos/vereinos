import { describe, expect, it } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { activeItem, navItems } from './nav';

const READ = 'imkerei.staende.lesen';
const WRITE = 'imkerei.staende.schreiben';
const PRINT = 'imkerei.nachweise.drucken';

describe('navItems', () => {
  it.each([
    ['nothing', [], []],
    ['read', [READ], ['/apiaries', '/hives', '/feed-types', '/inventory']],
    ['read and write', [READ, WRITE], ['/apiaries', '/hives', '/feed-types', '/inventory']],
    ['write only', [WRITE], []],
    ['print only', [PRINT], []],
    ['read and print (nothing more yet)', [READ, PRINT], ['/apiaries', '/hives', '/feed-types', '/inventory']],
  ])('%s', (_, rights, want) => {
    expect(navItems(rights).map((i) => i.to)).toEqual(want);
  });

  it('carries label, symbol and right', () => {
    expect(navItems([READ])).toEqual([
      { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', right: READ },
      { to: '/hives', labelKey: 'nav.hives', icon: 'list', right: READ },
      { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'inventory', right: READ },
      { to: '/inventory', labelKey: 'nav.inventory', icon: 'inventory', right: READ },
    ]);
  });
});

describe('activeItem', () => {
  it.each([
    ['/', '/apiaries'],
    ['/apiaries', '/apiaries'],
    ['/apiaries/create', '/apiaries'],
    ['/apiaries/a1', '/apiaries'],
    ['/apiaries/a1/edit', '/apiaries'],
    ['/hives', '/hives'],
    ['/hives/create', '/hives'],
    ['/hives/h1', '/hives'],
    ['/hives/h1/boxes', '/hives'],
    ['/hives/h1/split', '/hives'],
    ['/hives/h1/inspections/create', '/hives'],
    ['/inspections/i1', '/hives'],
    ['/inspections/i1/edit', '/hives'],
    ['/feed-types', '/feed-types'],
    ['/feed-types/x', null],
    ['/inventory', '/inventory'],
    ['/inventory/x', null],
    ['/treatment-products', '/inventory'],
    ['/treatment-products/x', null],
    ['/apiariesx', null],
    ['/hivesx', null],
    ['/inspections', null],
    ['/unknown', null],
  ])('%s → %s', (path, want) => {
    expect(activeItem(path)).toBe(want);
  });
});

describe('labels', () => {
  // <vos-nav> shows one text per entry, and the mobile bar cuts longer ones (sdk/nav.md).
  const lookup = (locale: object, key: string) =>
    key.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], locale);
  for (const [name, locale] of Object.entries({ de, en })) {
    it(`${name}: every menu label has at most 12 characters`, () => {
      const labels = navItems([READ]).map((i) => lookup(locale, i.labelKey));
      expect(labels.every((l) => typeof l === 'string')).toBe(true);
      expect(labels.filter((l) => [...(l as string)].length > 12)).toEqual([]);
    });
  }
});
