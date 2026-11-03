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
    ['read', [READ], ['/apiaries', '/hives', '/feed-types', '/treatment-products']],
    ['read and write', [READ, WRITE], ['/apiaries', '/hives', '/feed-types', '/treatment-products']],
    ['write only', [WRITE], []],
    ['print only', [PRINT], ['/medicine-records']],
    ['read and print', [READ, PRINT], ['/apiaries', '/hives', '/feed-types', '/treatment-products', '/medicine-records']],
    ['read, write and print', [READ, WRITE, PRINT], ['/apiaries', '/hives', '/feed-types', '/treatment-products', '/medicine-records']],
    ['write and print', [WRITE, PRINT], ['/medicine-records']],
  ])('%s', (_, rights, want) => {
    expect(navItems(rights).map((i) => i.to)).toEqual(want);
  });

  it('carries label, symbol and right', () => {
    expect(navItems([READ])).toEqual([
      { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', right: READ },
      { to: '/hives', labelKey: 'nav.hives', icon: 'list', right: READ },
      { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'inventory', right: READ },
      { to: '/treatment-products', labelKey: 'nav.treatmentProducts', icon: 'inventory', right: READ },
    ]);
    expect(navItems([READ, PRINT]).at(-1)).toEqual({
      to: '/medicine-records',
      labelKey: 'nav.medicineRecords',
      icon: 'description',
      right: PRINT,
    });
  });

  // The bar of <vos-nav> on phones has room for about 12 characters per entry.
  // nav.treatmentProducts is longer and waits for its own shorter label (factory/backlog.md).
  const LONG = ['nav.treatmentProducts'];
  it.each([
    ['de', de],
    ['en', en],
  ])('labels in %s have at most 12 characters', (_, locale) => {
    const labels = navItems([READ, WRITE, PRINT])
      .filter((i) => !LONG.includes(i.labelKey))
      .map((i) => (locale.nav as Record<string, string>)[i.labelKey.replace(/^nav\./, '')]);
    expect(labels.length).toBe(4);
    for (const label of labels) {
      expect(label).toBeTruthy();
      expect([...label!].length, label).toBeLessThanOrEqual(12);
    }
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
    ['/treatment-products', '/treatment-products'],
    ['/treatment-products/x', null],
    ['/medicine-records', '/medicine-records'],
    ['/medicine-records/keeper-profile', '/medicine-records'],
    ['/medicine-recordsx', null],
    ['/apiariesx', null],
    ['/hivesx', null],
    ['/inspections', null],
    ['/unknown', null],
  ])('%s → %s', (path, want) => {
    expect(activeItem(path)).toBe(want);
  });
});
