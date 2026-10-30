import { describe, expect, it } from 'vitest';
import type { Action } from '@/types';
import { hasFrames, isEditable, toActionInput } from './actions';

const at = (over: Partial<Action> & Pick<Action, 'type' | 'details'>): Action => ({
  id: 'x1',
  hiveId: 'h1',
  inspectionId: 'i1',
  date: '2026-10-25T12:00:00.000Z',
  createdByUserName: 'Bernd Helfer',
  ...over,
});

describe('toActionInput', () => {
  it('a feeding sends what was entered and nothing the module derives', () => {
    const a = at({
      type: 'FEEDING',
      notes: 'für den Winter',
      details: {
        type: 'FEEDING',
        feedType: 'Syrup 3:2',
        feedTypeId: 'SYRUP_3_2',
        amount: 2.5,
        unit: 'L',
        concentration: '3:2',
        enteredAmount: 2.5,
        enteredUnit: 'l',
        amountG: 3275,
        density: 1.31,
        sugarContent: 61.5,
        sugarG: 2014.1,
        waterAddedMl: 200,
      },
    });
    expect(toActionInput(a)).toEqual({
      type: 'FEEDING',
      notes: 'für den Winter',
      details: {
        type: 'FEEDING',
        feedType: 'Syrup 3:2',
        feedTypeId: 'SYRUP_3_2',
        amount: 2.5,
        unit: 'l',
        concentration: '3:2',
        enteredAmount: 2.5,
        enteredUnit: 'l',
        waterAddedMl: 200,
      },
    });
  });

  it('a small amount comes back in the unit it was entered in', () => {
    const a = at({
      type: 'FEEDING',
      details: { type: 'FEEDING', feedType: 'Mein Sirup', feedTypeId: 'u1', amount: 750, unit: 'ml', enteredAmount: 0.75, enteredUnit: 'l' },
    });
    expect(toActionInput(a).details).toMatchObject({ amount: 0.75, unit: 'l' });
  });

  it('an old feeding without entered values keeps amount and unit', () => {
    const a = at({ type: 'FEEDING', details: { type: 'FEEDING', feedType: 'Zucker', amount: 2, unit: 'kg' } });
    expect(toActionInput(a)).toEqual({ type: 'FEEDING', details: { type: 'FEEDING', feedType: 'Zucker', amount: 2, unit: 'kg' } });
  });

  it('a status change goes without fromStatus, a treatment without withdrawalPeriodDays', () => {
    expect(
      toActionInput(at({ type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', fromStatus: 'ACTIVE', toStatus: 'DEAD' } })),
    ).toEqual({ type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', toStatus: 'DEAD' } });
    expect(
      toActionInput(
        at({
          type: 'TREATMENT',
          details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml', withdrawalPeriodDays: 0 },
        }),
      ),
    ).toEqual({ type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml' } });
  });

  it('only input fields: no id, hive, inspection, date or author', () => {
    const input = toActionInput(at({ type: 'NOTE', notes: 'Wabe gebrochen', details: { type: 'NOTE', content: 'Wabe gebrochen' } }));
    expect(Object.keys(input).sort()).toEqual(['details', 'notes', 'type']);
    expect(toActionInput(at({ type: 'FRAME', details: { type: 'FRAME', quantity: -2 } }))).toEqual({
      type: 'FRAME',
      details: { type: 'FRAME', quantity: -2 },
    });
  });

  it('does not change the action it reads', () => {
    const a = at({ type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', fromStatus: 'ACTIVE', toStatus: 'SOLD' } });
    toActionInput(a);
    expect(a.details).toHaveProperty('fromStatus', 'ACTIVE');
  });

  it('kinds to read pass unchanged', () => {
    const d = { type: 'MAINTENANCE', component: 'COVER', status: 'REPLACED' };
    expect(toActionInput(at({ type: 'MAINTENANCE', details: d }))).toEqual({ type: 'MAINTENANCE', details: d });
    expect(toActionInput(at({ type: 'OTHER', details: { type: 'OTHER' } }))).toEqual({ type: 'OTHER', details: { type: 'OTHER' } });
  });
});

describe('kinds', () => {
  it.each([
    ['FEEDING', true],
    ['FRAME', true],
    ['MAINTENANCE', true],
    ['NOTE', true],
    ['STATUS_CHANGE', true],
    ['TREATMENT', false],
    ['SPLIT', false],
    ['BOX_CONFIGURATION', false],
    ['OTHER', false],
  ])('%s editable: %s', (type, want) => {
    expect(isEditable(type)).toBe(want);
  });

  it('hasFrames', () => {
    expect(hasFrames([{ type: 'NOTE' }, { type: 'FRAME' }])).toBe(true);
    expect(hasFrames([{ type: 'FEEDING' }])).toBe(false);
  });
});
