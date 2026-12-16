import { type Account, type Area, type Entry, type FestkasseInput } from '@/types';
import { parseEuro } from './money';
import { CODE, validName } from './setup';

/** The form "Festkasse öffnen" as typed. */
export interface FestForm {
  name: string;
  code: string;
  area: Area;
  from: string;
  amount: string;
  day: string;
}

export type FestErrors = Partial<Record<keyof FestForm, string>>;

/** The first free code F1, F2, … among the accounts (active or not: a code is never given twice). */
export function suggestCode(accounts: readonly Pick<Account, 'code'>[]): string {
  const taken = new Set(accounts.map((a) => a.code));
  for (let n = 1; n < 10_000; n++) {
    if (!taken.has(`F${n}`)) return `F${n}`;
  }
  return '';
}

/** The accounts the change money may come from: every active account. */
export function changeSources<A extends Pick<Account, 'active'>>(accounts: readonly A[]): A[] {
  return accounts.filter((a) => a.active);
}

/** The problems of the form as i18n keys; an amount of 0 is fine (the account only). */
export function festErrors(f: FestForm, today: string): FestErrors {
  const e: FestErrors = {};
  if (!validName(f.name)) e.name = 'accounts.form.nameInvalid';
  if (!CODE.test(f.code)) e.code = 'accounts.form.codeInvalid';
  const cents = f.amount.trim() === '' ? 0 : parseEuro(f.amount);
  if (cents === null) e.amount = 'form.amountInvalid';
  if (cents !== null && cents > 0 && !f.from) e.from = 'festkasse.fromMissing';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(f.day) || f.day > today) e.day = 'festkasse.dayInvalid';
  return e;
}

/** The body of POST /api/festkassen for a form without errors. */
export function festInput(f: FestForm): FestkasseInput {
  return {
    code: f.code,
    name: f.name.trim(),
    default_area: f.area,
    from_account_id: f.from,
    amount_cents: f.amount.trim() === '' ? 0 : (parseEuro(f.amount) ?? 0),
    booked_on: f.day,
  };
}

/**
 * The account a cash box goes back to on closing: the source of the last
 * transfer into it (the change money came from there), if it is an active
 * other account; else the first other active cash box, else the first
 * other active account; null without one.
 */
export function closeTarget(
  box: Pick<Account, 'id'>,
  accounts: readonly Pick<Account, 'id' | 'kind' | 'active'>[],
  entries: readonly Pick<Entry, 'kind' | 'pair_account_id' | 'reverses_id' | 'number'>[],
): string | null {
  const others = accounts.filter((a) => a.active && a.id !== box.id);
  const last = [...entries]
    .filter((e) => e.kind === 'TRANSFER_IN' && e.reverses_id === null && e.pair_account_id !== null)
    .sort((a, b) => b.number - a.number)[0];
  if (last && others.some((a) => a.id === last.pair_account_id)) return last.pair_account_id;
  return (others.find((a) => a.kind === 'CASH') ?? others[0])?.id ?? null;
}

/** LateCashDays of the server (retention.go): a cash entry written more days after its day is late. */
export const LATE_CASH_DAYS = 1;

/**
 * Whether the return of a cash box closed today on the day of its count
 * is a late entry on the box: written more than LATE_CASH_DAYS after it.
 */
export function closeIsLate(countedOn: string, today: string): boolean {
  const limit = new Date(`${countedOn}T00:00:00Z`);
  if (Number.isNaN(limit.getTime())) return false;
  limit.setUTCDate(limit.getUTCDate() + LATE_CASH_DAYS);
  return today > limit.toISOString().slice(0, 10);
}

/** The codes of a refused closing whose way out is to count the box (again, today). */
export const RECOUNT_CODES: readonly string[] = ['not_counted', 'count_stale', 'target_counted', 'count_new_year', 'year_closed'];
