import {
  type Action,
  type ActionDetails,
  type ActionInput,
  EDITABLE_ACTION_TYPES,
  type EditableActionType,
  getBuiltinFeedType,
} from '@/types';
import { formatNumber } from './format';

/** Whether this UI may change or delete an action of this kind. */
export function isEditable(type: string): type is EditableActionType {
  return (EDITABLE_ACTION_TYPES as readonly string[]).includes(type);
}

/** What the module derives or copies and never takes back from this UI. */
const FEEDING_DERIVED = ['density', 'sugarContent', 'amountG', 'sugarG'];

/**
 * An action as read, made into what a PATCH of its inspection sends back:
 * only input fields. A feeding sends what was entered (amount and unit from
 * enteredAmount and enteredUnit; the answer shows them converted to L or
 * ml) and nothing the module derives; a status change no fromStatus (the
 * module keeps it); a treatment no withdrawalPeriodDays or withdrawalUntil, and quantity and
 * unit from enteredQuantity and enteredUnit (the answer shows them rounded,
 * 2.5 ml as 3 ml). With the same
 * fields the module keeps the action with its id and author
 * (modules/imkerei/internal/api/ui_echo_test.go).
 */
export function toActionInput(a: Action): ActionInput {
  const details: ActionDetails = { ...(a.details ?? { type: a.type }) };
  switch (a.type) {
    case 'FEEDING':
      if (details.enteredAmount !== undefined) details.amount = details.enteredAmount;
      if (details.enteredUnit !== undefined) details.unit = details.enteredUnit;
      for (const k of FEEDING_DERIVED) delete details[k];
      break;
    case 'STATUS_CHANGE':
      delete details.fromStatus;
      break;
    case 'TREATMENT':
      if (details.enteredQuantity !== undefined) details.quantity = details.enteredQuantity;
      if (details.enteredUnit !== undefined) details.unit = details.enteredUnit;
      delete details.withdrawalPeriodDays;
      delete details.withdrawalUntil;
      break;
  }
  return a.notes === undefined ? { type: a.type, details } : { type: a.type, notes: a.notes, details };
}

/** Sorted keys, so the order of the fields does not count. */
function canonical(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(canonical);
  if (v && typeof v === 'object') {
    return Object.fromEntries(
      Object.keys(v)
        .sort()
        .map((k) => [k, canonical((v as Record<string, unknown>)[k])]),
    );
  }
  return v;
}

/** Whether two actions have the same kind, notes and details. */
export function sameAction(a: ActionInput, b: ActionInput): boolean {
  return JSON.stringify(canonical(a)) === JSON.stringify(canonical(b));
}

/**
 * Whether the actions of a form hold a treatment that is new or changed
 * against start (the actions it began with, by key). Treatments need the
 * network; unchanged ones may wait in the offline queue with the rest.
 */
export function hasNewTreatment(items: { key: string; input: ActionInput }[], start: ReadonlyMap<string, ActionInput>): boolean {
  return items.some((i) => {
    if (i.input.type !== 'TREATMENT') return false;
    const before = start.get(i.key);
    return !before || !sameAction(before, i.input);
  });
}

/** Whether an inspection put frames on the boxes, which deleting it may take back. */
export function hasFrames(actions: { type: string }[]): boolean {
  return actions.some((a) => a.type === 'FRAME');
}

type T = (key: string | string[], o?: Record<string, unknown>) => string;

const str = (v: unknown) => (typeof v === 'string' ? v : '');

/** The name of a feed: built-in ones in the language of the page, others as written. */
export function feedName(d: ActionDetails, t: T): string {
  const builtin = getBuiltinFeedType(str(d.feedTypeId));
  return builtin ? t(`feedType.${builtin.id}`) : str(d.feedType);
}

/** A short line about an action; details stay in the server's words only where they are names. */
export function actionSummary(a: Pick<Action, 'type' | 'details'>, t: T, lang: string): string {
  const d = a.details ?? { type: a.type };
  const num = (v: unknown) => (typeof v === 'number' ? formatNumber(v, lang, 2) : '');
  const unit = (v: unknown) => (v === 'l' ? 'L' : str(v));
  switch (a.type) {
    case 'FEEDING':
      return t('actionSummary.feeding', { amount: num(d.amount), unit: unit(d.unit), feed: feedName(d, t) });
    case 'FRAME': {
      const n = typeof d.quantity === 'number' ? d.quantity : 0;
      return t(n < 0 ? 'actionSummary.framesRemoved' : 'actionSummary.framesAdded', { count: Math.abs(n) });
    }
    case 'MAINTENANCE':
      return t('actionSummary.maintenance', {
        component: t(`maintenance.component.${str(d.component)}`),
        status: t(`maintenance.status.${str(d.status)}`),
      });
    case 'NOTE':
      return str(d.content);
    case 'STATUS_CHANGE': {
      const to = str(d.toStatus);
      if (!to) return '';
      const from = str(d.fromStatus);
      return from
        ? t('actionSummary.statusFromTo', { from: t(`hiveStatus.${from}`), to: t(`hiveStatus.${to}`) })
        : t(`hiveStatus.${to}`);
    }
    case 'TREATMENT': {
      // The quantity as entered where the answer has it: 2.5 ml, not the 3 ml the module rounds it to.
      const entered = typeof d.enteredQuantity === 'number';
      const quantity = entered ? d.enteredQuantity : d.quantity;
      const u = entered ? d.enteredUnit : d.unit;
      const base =
        typeof quantity === 'number'
          ? t('actionSummary.treatment', {
              amount: entered ? formatNumber(quantity, lang, 3) : num(quantity),
              unit: u === 'pcs' ? t('unit.pcs') : unit(u),
              product: str(d.product),
            })
          : str(d.product);
      const lot = str(d.lotNumber);
      return lot ? `${base} ${t('actionSummary.lot', { lot })}` : base;
    }
    case 'BOX_CONFIGURATION':
      return typeof d.totalBoxes === 'number'
        ? t('actionSummary.boxes', { count: d.totalBoxes, frames: typeof d.totalFrames === 'number' ? d.totalFrames : 0 })
        : '';
    case 'HARVEST':
      return typeof d.amount === 'number' ? t('actionSummary.harvest', { amount: num(d.amount), unit: str(d.unit) }) : '';
    case 'SPLIT':
      return typeof d.framesMoved === 'number' ? t('actionSummary.split', { count: d.framesMoved }) : '';
    default:
      return '';
  }
}
