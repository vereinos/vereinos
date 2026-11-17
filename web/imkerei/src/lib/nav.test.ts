import { describe, expect, it } from 'vitest';
import de from '@/locales/de.json';
import en from '@/locales/en.json';
import { activeItem, helpOnly, navItems } from './nav';

const READ = 'imkerei.staende.lesen';
const WRITE = 'imkerei.staende.schreiben';
const PRINT = 'imkerei.nachweise.drucken';
const HELP = 'imkerei.helfen';

describe('navItems', () => {
  it.each([
    ['nothing', [], []],
    ['read', [READ], ['/', '/apiaries', '/hives', '/inventory', '/harvests', '/feed-types']],
    ['read and write', [READ, WRITE], ['/', '/apiaries', '/hives', '/inventory', '/harvests', '/honey', '/feed-types']],
    ['write only', [WRITE], ['/honey']],
    ['print only', [PRINT], ['/medicine-records']],
    ['read and print', [READ, PRINT], ['/', '/apiaries', '/hives', '/inventory', '/harvests', '/feed-types', '/medicine-records']],
    ['read, write and print', [READ, WRITE, PRINT], ['/', '/apiaries', '/hives', '/inventory', '/harvests', '/honey', '/feed-types', '/medicine-records']],
    ['write and print', [WRITE, PRINT], ['/honey', '/medicine-records']],
    ['help only', [HELP], ['/', '/apiaries']],
    ['read and help', [READ, HELP], ['/', '/apiaries', '/hives', '/inventory', '/harvests', '/feed-types']],
  ])('%s', (_, rights, want) => {
    expect(navItems(rights).map((i) => i.to)).toEqual(want);
  });

  it('carries label, symbol and rights', () => {
    expect(navItems([READ])).toEqual([
      { to: '/', labelKey: 'nav.overview', icon: 'home', rights: [READ, HELP] },
      { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', rights: [READ, HELP] },
      { to: '/hives', labelKey: 'nav.hives', icon: 'list', rights: [READ] },
      { to: '/inventory', labelKey: 'nav.inventory', icon: 'inventory', rights: [READ] },
      { to: '/harvests', labelKey: 'nav.harvests', icon: 'chart', rights: [READ] },
      { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'drop', rights: [READ] },
    ]);
    expect(navItems([READ, HELP])[0]!.labelKey).toBe('nav.overview');
    expect(navItems([HELP]).map((i) => i.labelKey)).toEqual(['nav.today', 'nav.apiaries']);
    expect(navItems([HELP, PRINT]).map((i) => i.labelKey)).toEqual(['nav.today', 'nav.apiaries', 'nav.medicineRecords']);
    expect(navItems([READ, PRINT]).at(-1)).toEqual({
      to: '/medicine-records',
      labelKey: 'nav.medicineRecords',
      icon: 'description',
      rights: [PRINT],
    });
  });
});

describe('helpOnly', () => {
  it.each([
    [[HELP], true],
    [[HELP, PRINT], true],
    [[READ, HELP], false],
    [[READ, WRITE], false],
    [[], false],
  ])('%j → %s', (rights, want) => {
    expect(helpOnly(rights)).toBe(want);
  });
});

describe('activeItem', () => {
  it.each([
    ['/', '/'],
    ['/x', null],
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
    ['/harvests', '/harvests'],
    ['/harvests/x', '/harvests'],
    ['/apiaries/a1/harvests/new', '/harvests'],
    ['/apiaries/a1/harvests', '/apiaries'],
    ['/harvestsx', null],
    ['/honey', '/honey'],
    ['/honey/lots/l1', '/honey'],
    ['/honey/jar-types', '/honey'],
    ['/honeyx', null],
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

describe('labels', () => {
  // <vos-nav> shows one text per entry, and the mobile bar cuts longer ones (sdk/nav.md).
  const lookup = (locale: object, key: string) =>
    key.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], locale);
  for (const [name, locale] of Object.entries({ de, en })) {
    it(`${name}: every menu label has at most 12 characters`, () => {
      const labels = navItems([READ, WRITE, PRINT]).map((i) => lookup(locale, i.labelKey));
      expect(labels.length).toBe(8);
      expect(labels.every((l) => typeof l === 'string')).toBe(true);
      expect(labels.filter((l) => [...(l as string)].length > 12)).toEqual([]);
    });
  }
});
