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
 * module keeps it); a treatment no withdrawalPeriodDays. With the same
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
      delete details.withdrawalPeriodDays;
      break;
  }
  return a.notes === undefined ? { type: a.type, details } : { type: a.type, notes: a.notes, details };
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
    case 'TREATMENT':
      return typeof d.quantity === 'number'
        ? t('actionSummary.treatment', { amount: num(d.quantity), unit: unit(d.unit), product: str(d.product) })
        : str(d.product);
    case 'BOX_CONFIGURATION':
      return typeof d.totalBoxes === 'number'
        ? t('actionSummary.boxes', { count: d.totalBoxes, frames: typeof d.totalFrames === 'number' ? d.totalFrames : 0 })
        : '';
    case 'SPLIT':
      return typeof d.framesMoved === 'number' ? t('actionSummary.split', { count: d.framesMoved }) : '';
    default:
      return '';
  }
}
