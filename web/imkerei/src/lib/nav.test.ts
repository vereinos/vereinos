import { describe, expect, it } from 'vitest';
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
    ['print only', [PRINT], []],
    ['read and print (nothing more yet)', [READ, PRINT], ['/apiaries', '/hives', '/feed-types', '/treatment-products']],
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
    ['/apiariesx', null],
    ['/hivesx', null],
    ['/inspections', null],
    ['/unknown', null],
  ])('%s → %s', (path, want) => {
    expect(activeItem(path)).toBe(want);
  });
});
