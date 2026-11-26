import { describe, expect, it } from 'vitest';
import { bank } from '@/test/fake-server';
import { isArea } from '@/types';
import { bookBody, emptyForm } from './booking';
import source from './booking.ts?raw';

describe('isArea', () => {
  it.each([
    ['IDEELL', true],
    ['WGB', true],
    ['', false],
    ['ideell', false],
    ['XX', false],
    [null, false],
    [3, false],
  ])('%j → %s', (x, want) => {
    expect(isArea(x)).toBe(want);
  });
});

describe('bookBody', () => {
  it('throws for a line without an area instead of sending it', () => {
    const f = emptyForm('acc-cash', '2026-11-25', 'OUT');
    f.text = 'Beleg';
    f.lines[0] = { ...f.lines[0]!, amount: '5,00', categoryId: 'cat-unknown' };
    expect(() => bookBody(f, new Map(), bank({ default_area: null }))).toThrow(/no area/);
  });

  it('sends the area of the account when nothing else suggests one', () => {
    const f = emptyForm('acc-bank', '2026-11-25', 'IN');
    f.text = 'Beleg';
    f.lines[0] = { ...f.lines[0]!, amount: '5,00', categoryId: 'cat-unknown' };
    expect(bookBody(f, new Map(), bank()).lines).toEqual([{ area: 'IDEELL', category_id: 'cat-unknown', cost_center_id: null, amount_cents: 500 }]);
  });

  it('has no cast to Area', () => {
    expect(source).not.toMatch(/as Area\b/);
  });
});
