import { describe, expect, it } from 'vitest';
import type { Action, ActionInput } from '@/types';
import { actionSummary, hasFrames, hasNewTreatment, isEditable, sameAction, toActionInput } from './actions';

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
          details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml', withdrawalPeriodDays: 0, withdrawalUntil: '2026-08-08T10:00:00.000Z' },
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
    ['TREATMENT', true],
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

describe('treatments', () => {
  const treatment = (details: Record<string, unknown>, notes?: string): ActionInput => ({
    type: 'TREATMENT',
    ...(notes ? { notes } : {}),
    details: { type: 'TREATMENT', product: 'VarroMed', unit: 'ml', ...details },
  });

  it('sameAction ignores the order of the fields', () => {
    expect(sameAction(treatment({ quantity: 2, lotNumber: 'A' }), { type: 'TREATMENT', details: { lotNumber: 'A', unit: 'ml', quantity: 2, product: 'VarroMed', type: 'TREATMENT' } })).toBe(true);
    expect(sameAction(treatment({ quantity: 2 }), treatment({ quantity: 3 }))).toBe(false);
    expect(sameAction(treatment({}), treatment({}, 'Notiz'))).toBe(false);
  });

  it.each<[string, { key: string; input: ActionInput }[], boolean]>([
    ['nothing', [], false],
    ['an unchanged treatment', [{ key: 'x1', input: treatment({ quantity: 2 }) }], false],
    ['a new treatment', [{ key: 'new-0', input: treatment({ quantity: 2 }) }], true],
    ['a changed treatment', [{ key: 'x1', input: treatment({ quantity: 3 }) }], true],
    ['a changed note of a treatment', [{ key: 'x1', input: treatment({ quantity: 2 }, 'neu') }], true],
    ['a new note', [{ key: 'new-0', input: { type: 'NOTE', details: { type: 'NOTE', content: 'n' } } }], false],
  ])('hasNewTreatment: %s → %s', (_, items, want) => {
    expect(hasNewTreatment(items, new Map([['x1', treatment({ quantity: 2 })]]))).toBe(want);
  });

  it('the summary names amount, unit, product and lot', () => {
    const t = (key: string | string[], o?: Record<string, unknown>) =>
      key === 'actionSummary.treatment' ? `${o?.amount} ${o?.unit} ${o?.product}` : key === 'actionSummary.lot' ? `Ch. ${o?.lot}` : key === 'unit.pcs' ? 'Stk.' : String(key);
    expect(actionSummary({ type: 'TREATMENT', details: { type: 'TREATMENT', product: 'VarroMed', quantity: 2.5, unit: 'ml', lotNumber: 'AB12' } }, t, 'de')).toBe('2,5 ml VarroMed Ch. AB12');
    expect(actionSummary({ type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Apivar', quantity: 2, unit: 'pcs' } }, t, 'de')).toBe('2 Stk. Apivar');
    expect(actionSummary({ type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Milchsäure', quantity: null, unit: 'ml', lotNumber: 'X' } }, t, 'de')).toBe('Milchsäure Ch. X');
  });

  it('the summary takes the quantity as entered where the answer has it, else the one shown', () => {
    const t = (key: string | string[], o?: Record<string, unknown>) => (key === 'actionSummary.treatment' ? `${o?.amount} ${o?.unit} ${o?.product}` : String(key));
    const summary = (details: Record<string, unknown>) => actionSummary({ type: 'TREATMENT', details: { type: 'TREATMENT', product: 'VarroMed', ...details } }, t, 'de');
    expect(summary({ quantity: 3, unit: 'ml', enteredQuantity: 2.5, enteredUnit: 'ml' })).toBe('2,5 ml VarroMed');
    expect(summary({ quantity: 1.23, unit: 'L', enteredQuantity: 1.234, enteredUnit: 'l' })).toBe('1,234 L VarroMed');
    expect(summary({ quantity: 500, unit: 'ml', enteredQuantity: 0.5, enteredUnit: 'l' })).toBe('0,5 L VarroMed');
    expect(summary({ quantity: 3, unit: 'ml' })).toBe('3 ml VarroMed');
    expect(summary({ quantity: 1.234, unit: 'L' })).toBe('1,23 L VarroMed');
  });
});
