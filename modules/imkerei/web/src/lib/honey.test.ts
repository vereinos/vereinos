import { describe, expect, it } from 'vitest';
import { ApiError } from '@/lib/api';
import type { HarvestListItem, JarType, StockItem } from '@/types';
import {
  defaultBestBefore,
  defaultLabelFormat,
  fillingKg,
  fillingPreview,
  formatFillWeight,
  harvestsKg,
  honeyErrorKey,
  labelsUrl,
  labelTextOk,
  lotCandidates,
  rateWater,
  validLotNumber,
} from './honey';

const harvest = (over: Partial<HarvestListItem>): HarvestListItem => ({
  id: 'hv',
  apiaryId: 'a1',
  date: '2026-07-15T10:00:00.000Z',
  status: 'COMPLETED',
  totalWeight: 10,
  totalWeightUnit: 'kg',
  honeyType: null,
  waterContent: null,
  waterContentRating: null,
  honeyLotId: null,
  honeyLotNumber: null,
  inLot: false,
  withdrawalConflicts: [],
  createdAt: '2026-07-15T10:00:00.000Z',
  hiveCount: 1,
  totalFrames: 1,
  ...over,
});

describe('lotCandidates', () => {
  it('takes completed harvests in no lot at own apiaries only', () => {
    const list = [
      harvest({ id: 'own' }),
      harvest({ id: 'draft', status: 'DRAFT' }),
      harvest({ id: 'stored', inLot: true }),
      harvest({ id: 'shared', apiaryId: 'a2' }),
      harvest({ id: 'unknown', apiaryId: 'a3' }),
    ];
    const roles: Record<string, 'OWNER' | 'EDITOR'> = { a1: 'OWNER', a2: 'EDITOR' };
    expect(lotCandidates(list, (id) => roles[id]).map((h) => h.id)).toEqual(['own']);
  });
});

describe('harvestsKg', () => {
  it('sums kg and g to grams, without weight nothing', () => {
    expect(harvestsKg([harvest({ totalWeight: 12.5 }), harvest({ totalWeight: 800, totalWeightUnit: 'g' }), harvest({ totalWeight: undefined })])).toBe(13.3);
  });
});

describe('validLotNumber', () => {
  it.each([
    ['2026-FT-01', true],
    [' L 1/2 ', true],
    ['Ä_1.x', true],
    ['', false],
    ['-1', false],
    ['a'.repeat(40), true],
    ['a'.repeat(41), false],
    ['a#1', false],
  ])('%j → %s', (v, want) => {
    expect(validLotNumber(v)).toBe(want);
  });
});

describe('defaultBestBefore', () => {
  it('is two years later, 29 February to 1 March', () => {
    expect(defaultBestBefore('2026-08-01')).toBe('2028-08-01');
    expect(defaultBestBefore('2028-02-29')).toBe('2030-03-01');
  });
});

describe('rateWater', () => {
  it.each([
    [null, 'Raps', null],
    [18, 'Raps', 'ok'],
    [18.1, 'Raps', 'aboveQualityMark'],
    [20.1, 'Raps', 'aboveLimit'],
    [21.4, 'Heidehonig', 'ok'],
    [23, 'Heather', 'aboveQualityMark'],
    [23.1, 'Heide', 'aboveLimit'],
  ] as const)('%s %% %s → %s', (w, type, want) => {
    expect(rateWater(w, type)).toBe(want);
  });
});

const item = (id: string, quantity: number): StockItem =>
  ({ id, name: id, category: 'PACKAGING', unit: 'pcs', quantity, archived: false }) as StockItem;

const jar = (id: string, g: number, parts: [string, number, boolean?][]): JarType => ({
  id,
  kind: 'jar',
  name: id,
  fillWeightG: g,
  archived: false,
  inUse: false,
  createdAt: '',
  updatedAt: '',
  components: parts.map(([itemId, quantity, itemArchived = false]) => ({ itemId, itemName: itemId, unit: 'pcs', quantity, itemArchived })),
});

describe('fillingPreview', () => {
  const jars = [jar('big', 500, [['glass', 1], ['lid', 1], ['old', 1, true]]), jar('small', 250, [['lid', 1], ['label', 2]])];
  const items = [item('glass', 20), item('lid', 5)];

  it('sums the parts per item against the stock; short or unknown is a warning; archived parts are skipped', () => {
    const lines = [
      { jarTypeId: 'big', jarCount: 10 },
      { jarTypeId: 'small', jarCount: 4 },
      { jarTypeId: '', jarCount: 3 },
      { jarTypeId: 'small', jarCount: 0 },
    ];
    expect(fillingPreview(lines, jars, items)).toEqual([
      { itemId: 'glass', name: 'glass', unit: 'pcs', needed: 10, available: 20, short: false },
      { itemId: 'lid', name: 'lid', unit: 'pcs', needed: 14, available: 5, short: true },
      { itemId: 'label', name: 'label', unit: 'pcs', needed: 8, available: null, short: true },
    ]);
    expect(fillingKg(lines, jars)).toBe(6);
  });
});

describe('labelsUrl', () => {
  it('carries the choice in the query, the extra line only when given', () => {
    const base = { filling: 'f1', format: '63x38' as const, count: 12, skip: 3, origin: ' Deutschland ', extra: ' ' };
    expect(labelsUrl('lot 1', base)).toBe('/api/honey/lots/lot%201/labels?filling=f1&format=63x38&count=12&skip=3&origin=Deutschland');
    expect(labelsUrl('l', { ...base, extra: 'Kühl & trocken' })).toContain('&extra=K%C3%BChl+%26+trocken');
  });
});

describe('labelTextOk', () => {
  it('refuses control and bidi characters and too long texts', () => {
    expect(labelTextOk('Deutschland', 60)).toBe(true);
    expect(labelTextOk('', 60)).toBe(true);
    expect(labelTextOk('x'.repeat(61), 60)).toBe(false);
    expect(labelTextOk('a\nb', 60)).toBe(false);
    expect(labelTextOk('Deutsch\u202eland', 60)).toBe(false);
    expect(labelTextOk('a\u2066b', 60)).toBe(false);
  });
});

describe('honeyErrorKey', () => {
  it.each([
    [new ApiError(409, { message: 'A lot with this number already exists' }), 'honey.error.lotNumberTaken'],
    [new ApiError(409, { message: 'withdrawal_unconfirmed' }), 'honey.error.unconfirmed'],
    [new ApiError(400, { message: 'Harvests must be completed, from your own apiaries and in no other lot' }), 'honey.error.harvests'],
    [new ApiError(400, { message: 'something else' }), 'honey.error.invalid'],
    [new ApiError(409, { message: 'other' }), 'honey.error.conflict'],
    [new ApiError(0), 'honey.error.offline'],
    [new ApiError(404), 'honey.error.notFound'],
    [new ApiError(500), 'honey.error.save'],
    [new Error('x'), 'honey.error.save'],
  ])('%#', (error, key) => {
    expect(honeyErrorKey(error)).toBe(key);
  });
});

describe('formatFillWeight', () => {
  it.each([
    [500, 'de', '500 g'],
    [999, 'en', '999 g'],
    [1000, 'de', '1 kg'],
    [2500, 'de', '2,5 kg'],
    [2500, 'en', '2.5 kg'],
    [12000, 'de', '12 kg'],
    [1005, 'de', '1,005 kg'],
    [40000, 'en', '40 kg'],
  ])('%i g in %s is %s', (g, lang, want) => {
    expect(formatFillWeight(g, lang)).toBe(want);
  });
});

describe('defaultLabelFormat', () => {
  it('is the large sheet for buckets and hobbocks, else the one chosen last', () => {
    window.localStorage.setItem('imkerei.honey-label-format', '70x42');
    expect(defaultLabelFormat('bucket')).toBe('105x74');
    expect(defaultLabelFormat('hobbock')).toBe('105x74');
    expect(defaultLabelFormat('jar')).toBe('70x42');
    expect(defaultLabelFormat('bottle')).toBe('70x42');
    expect(defaultLabelFormat(undefined)).toBe('70x42');
  });
});
