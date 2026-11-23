import { useMutation, useQueryClient } from '@tanstack/react-query';
import type { TFunction } from 'i18next';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { Textarea } from '@vereinos/ui/components/textarea';
import { keys, useFeeTypes, useOpenItemsOfMember } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { AMOUNT, CORRECTION_AMOUNT, type DayBounds, dueOnBounds, inAmount, inDays, MAX_NOTE, paidOnBounds, validNote } from '@/lib/limits';
import { centsText, formatCents, parseEuro } from '@/lib/money';
import { periodLabel } from '@/lib/period';
import { MANUAL_METHODS, type ManualMethod, type OpenItem } from '@/types';
import { ActionDialog, type Question } from './action-dialog';
import { Field } from './field';

const HELP_PAYMENTS = '/hilfe/beitraege#zahlungen';
const HELP_CANCEL = '/hilfe/beitraege#storno';
const HELP_CREDIT = '/hilfe/beitraege#guthaben';

/**
 * A booking: once it worked, or the server refused it as no longer
 * possible (409, 422), the history and the Sollliste load anew; the
 * dialog stays open with the text then.
 */
type Send<V> = { (v: V): Promise<unknown> };

function useBooking<V>(fn: Send<V>, onDone: () => void) {
  const qc = useQueryClient();
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: keys.history }), qc.invalidateQueries({ queryKey: keys.openItems })]);
  return useMutation({
    mutationFn: fn,
    onSuccess: async () => {
      await refresh();
      onDone();
    },
    onError: (err) => {
      if (err instanceof ApiError && (err.status === 409 || err.status === 422)) void refresh();
    },
  });
}

/** The texts of the bounds: days and amounts in the language of the page. */
function useBounds() {
  const { i18n } = useTranslation();
  const lang = i18n.language;
  return {
    days: (b: DayBounds) => ({ min: formatDay(b.min, lang), max: formatDay(b.max, lang) }),
    amounts: (b: { min: number; max: number }) => ({ minAmount: formatCents(b.min, lang), maxAmount: formatCents(b.max, lang) }),
  };
}

/** What a dialog needs to know of the item it books on. */
export interface Target {
  /** "Anna Ahorn, Erwachsene 2027": who and what, for the questions. */
  label: string;
  /** Today in the time zone of the club. */
  today: string;
}

/** Zahlung erfassen: amount (the open amount), day (today), method, note; to the current charge of the item. */
export function PaymentDialog({ target, chargeId, openCents, onClose }: { target: Target; chargeId: string; openCents: number; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const bounds = useBounds();
  const dayBounds = paidOnBounds(target.today);
  const [amount, setAmount] = useState(centsText(Math.min(Math.max(openCents, AMOUNT.min), AMOUNT.max), lang));
  const [day, setDay] = useState(target.today);
  const [method, setMethod] = useState<ManualMethod>('TRANSFER');
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const book = useBooking(api.createPayment, onClose);
  const values = { ...bounds.days(dayBounds), ...bounds.amounts(AMOUNT), note: MAX_NOTE };
  const cents = parseEuro(amount);

  const check = (): Question[] | null => {
    book.reset();
    const found: Record<string, string> = {};
    if (!inAmount(cents, AMOUNT)) found.amount = t('form.amountRange', bounds.amounts(AMOUNT));
    if (!inDays(day, dayBounds)) found.day = t('form.dayRange', bounds.days(dayBounds));
    if (!validNote(note.trim())) found.note = t('form.noteInvalid', { max: MAX_NOTE });
    setErrors(found);
    if (Object.keys(found).length > 0 || cents === null) return null;
    const questions: Question[] = [];
    if (day > target.today) questions.push({ text: t('pay.future', { day: formatDay(day, lang) }), confirm: t('pay.futureConfirm') });
    questions.push({
      text: t('pay.confirmText', {
        amount: formatCents(cents, lang),
        method: t(`pay.methodPhrase.${method}`),
        day: formatDay(day, lang),
        item: target.label,
      }),
      confirm: t('pay.confirm'),
    });
    return questions;
  };

  return (
    <ActionDialog
      title={t('pay.title')}
      next={t('action.next')}
      help={HELP_PAYMENTS}
      busy={book.isPending}
      error={book.error}
      errorContext="payment"
      errorValues={values}
      check={check}
      onSend={() => cents !== null && book.mutate({ charge_id: chargeId, amount_cents: cents, paid_on: day, method, note: note.trim() || null })}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{target.label}</p>
      <Field label={t('pay.amount')} hint={t('form.amountHint', bounds.amounts(AMOUNT))} error={errors.amount}>
        <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('pay.day')} hint={t('form.dayHint', bounds.days(dayBounds))} error={errors.day}>
        <Input type="date" value={day} min={dayBounds.min} max={dayBounds.max} onChange={(e) => setDay(e.target.value)} />
      </Field>
      <Field label={t('pay.method')}>
        <Select value={method} onChange={(e) => setMethod(e.target.value as ManualMethod)}>
          {MANUAL_METHODS.map((m) => (
            <option key={m} value={m}>
              {t(`method.${m}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Field label={t('pay.note')} hint={t('pay.noteHint', { count: [...note.trim()].length, max: MAX_NOTE })} error={errors.note}>
        <Textarea value={note} onChange={(e) => setNote(e.target.value)} rows={2} autoComplete="off" />
      </Field>
    </ActionDialog>
  );
}

/** Stornieren: no fields, only the question. */
export function CancelDialog({ chargeId, text, onClose }: { chargeId: string; text: string; onClose: () => void }) {
  const { t } = useTranslation();
  const book = useBooking(api.cancelCharge, onClose);
  return (
    <ActionDialog
      title={t('cancel.title')}
      next={t('cancel.confirm')}
      tone="destructive"
      help={HELP_CANCEL}
      busy={book.isPending}
      error={book.error}
      errorContext="cancel"
      check={() => [{ text, confirm: t('cancel.confirm') }]}
      onSend={() => book.mutate(chargeId)}
      onClose={onClose}
    />
  );
}

/** Korrigieren: a new amount from 0 and, if wanted, a new due day; a cancellation and a new charge without reduction follow. */
export function CorrectDialog({
  target,
  chargeId,
  period,
  amountCents,
  dueOn,
  onClose,
}: {
  target: Target;
  chargeId: string;
  period: string;
  amountCents: number;
  dueOn: string;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const bounds = useBounds();
  const dayBounds = dueOnBounds(period) ?? { min: '2000-01-01', max: dueOn };
  const [amount, setAmount] = useState(centsText(amountCents, lang));
  const [due, setDue] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const book = useBooking((v: { amount_cents: number; due_on?: string }) => api.correctCharge(chargeId, v), onClose);
  const cents = parseEuro(amount);

  const check = (): Question[] | null => {
    book.reset();
    const found: Record<string, string> = {};
    if (!inAmount(cents, CORRECTION_AMOUNT)) found.amount = t('form.amountRange', bounds.amounts(CORRECTION_AMOUNT));
    if (due && !inDays(due, dayBounds)) found.due = t('form.dayRange', bounds.days(dayBounds));
    setErrors(found);
    if (Object.keys(found).length > 0 || cents === null) return null;
    return [
      {
        text: t('correct.confirmText', { item: target.label, amount: formatCents(cents, lang), day: formatDay(due || dueOn, lang) }),
        confirm: t('correct.confirm'),
      },
    ];
  };

  return (
    <ActionDialog
      title={t('correct.title')}
      next={t('action.next')}
      tone="destructive"
      help={HELP_CANCEL}
      busy={book.isPending}
      error={book.error}
      errorContext="correct"
      errorValues={{ ...bounds.days(dayBounds), ...bounds.amounts(CORRECTION_AMOUNT) }}
      check={check}
      onSend={() => cents !== null && book.mutate(due ? { amount_cents: cents, due_on: due } : { amount_cents: cents })}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t('correct.intro')}</p>
      <Field label={t('correct.amount')} hint={t('form.amountHint', bounds.amounts(CORRECTION_AMOUNT))} error={errors.amount}>
        <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('correct.due')} hint={t('correct.dueHint', { day: formatDay(dueOn, lang), ...bounds.days(dayBounds) })} error={errors.due}>
        <Input type="date" value={due} min={dayBounds.min} max={dayBounds.max} onChange={(e) => setDue(e.target.value)} />
      </Field>
    </ActionDialog>
  );
}

/** The label of an open item as a target of an offset: fee type, period and what is open. */
function targetLabel(it: OpenItem, feeTypes: Map<string, string>, t: TFunction, lang: string) {
  return t('offset.targetOption', {
    feeType: feeTypes.get(it.fee_type_id) ?? t('charges.unknownFeeType'),
    period: periodLabel(it.period, t, lang),
    amount: formatCents(it.balance_cents, lang),
  });
}

/** Verrechnen: credit of this item to an open item of the same member, dated today. */
export function OffsetDialog({
  target,
  member,
  fromChargeId,
  creditCents,
  onClose,
}: {
  target: Target;
  member: string;
  fromChargeId: string;
  creditCents: number;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const bounds = useBounds();
  const feeTypes = useFeeTypes();
  const open = useOpenItemsOfMember(member, true);
  const items = (open.data?.items ?? []).filter((it) => it.current_charge_id !== null && it.balance_cents > 0);
  const names = new Map((feeTypes.data ?? []).map((f) => [f.id, f.name]));
  const [to, setTo] = useState('');
  const [amount, setAmount] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const book = useBooking(api.offset, onClose);
  const chosen = items.find((it) => it.current_charge_id === to) ?? items[0];
  const max = chosen ? Math.min(creditCents, chosen.balance_cents, AMOUNT.max) : 0;
  const shown = amount ?? (chosen ? centsText(max, lang) : '');
  const cents = parseEuro(shown);
  const amountBounds = { min: AMOUNT.min, max: Math.max(max, AMOUNT.min) };

  const check = (): Question[] | null => {
    book.reset();
    if (!chosen) return null;
    const found: Record<string, string> = {};
    if (!inAmount(cents, amountBounds)) found.amount = t('form.amountRange', bounds.amounts(amountBounds));
    setErrors(found);
    if (Object.keys(found).length > 0 || cents === null) return null;
    return [
      {
        text: t('offset.confirmText', { amount: formatCents(cents, lang), from: target.label, to: targetLabel(chosen, names, t, lang), day: formatDay(target.today, lang) }),
        confirm: t('offset.confirm'),
      },
    ];
  };

  return (
    <ActionDialog
      title={t('offset.title')}
      next={t('action.next')}
      help={HELP_CREDIT}
      busy={book.isPending}
      error={book.error}
      errorContext="offset"
      errorValues={bounds.amounts(AMOUNT)}
      disabled={!chosen}
      check={check}
      onSend={() => chosen?.current_charge_id && cents !== null && book.mutate({ from_charge_id: fromChargeId, to_charge_id: chosen.current_charge_id, amount_cents: cents })}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t('offset.intro', { credit: formatCents(creditCents, lang), day: formatDay(target.today, lang) })}</p>
      <p className="text-body-medium text-on-surface-variant">{t('credit.difference')}</p>
      {open.isPending ? (
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('state.loading')}
        </p>
      ) : items.length === 0 ? (
        <p className="text-body-medium">{t('offset.none')}</p>
      ) : (
        <>
          <Field label={t('offset.target')}>
            <Select
              value={chosen?.current_charge_id ?? ''}
              onChange={(e) => {
                setTo(e.target.value);
                setAmount(null);
              }}
              data-autofocus
            >
              {items.map((it) => (
                <option key={it.current_charge_id} value={it.current_charge_id ?? ''}>
                  {targetLabel(it, names, t, lang)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('offset.amount')} hint={t('form.amountHint', bounds.amounts(amountBounds))} error={errors.amount}>
            <Input value={shown} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" autoComplete="off" />
          </Field>
        </>
      )}
    </ActionDialog>
  );
}

/** Erstatten: at most the credit, paid out on a day (today). */
export function RefundDialog({ target, chargeId, creditCents, onClose }: { target: Target; chargeId: string; creditCents: number; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const bounds = useBounds();
  const dayBounds = paidOnBounds(target.today);
  const amountBounds = { min: AMOUNT.min, max: Math.min(creditCents, AMOUNT.max) };
  const [amount, setAmount] = useState(centsText(amountBounds.max, lang));
  const [day, setDay] = useState(target.today);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const book = useBooking(api.refund, onClose);
  const cents = parseEuro(amount);

  const check = (): Question[] | null => {
    book.reset();
    const found: Record<string, string> = {};
    if (!inAmount(cents, amountBounds)) found.amount = t('form.amountRange', bounds.amounts(amountBounds));
    if (!inDays(day, dayBounds)) found.day = t('form.dayRange', bounds.days(dayBounds));
    setErrors(found);
    if (Object.keys(found).length > 0 || cents === null) return null;
    const questions: Question[] = [];
    if (day > target.today) questions.push({ text: t('pay.future', { day: formatDay(day, lang) }), confirm: t('pay.futureConfirm') });
    questions.push({ text: t('refund.confirmText', { amount: formatCents(cents, lang), day: formatDay(day, lang), item: target.label }), confirm: t('refund.confirm') });
    return questions;
  };

  return (
    <ActionDialog
      title={t('refund.title')}
      next={t('action.next')}
      help={HELP_CREDIT}
      busy={book.isPending}
      error={book.error}
      errorContext="refund"
      errorValues={{ ...bounds.days(dayBounds), ...bounds.amounts(AMOUNT) }}
      check={check}
      onSend={() => cents !== null && book.mutate({ charge_id: chargeId, amount_cents: cents, paid_on: day })}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t('refund.intro', { credit: formatCents(creditCents, lang), item: target.label })}</p>
      <p className="text-body-medium text-on-surface-variant">{t('credit.difference')}</p>
      <Field label={t('refund.amount')} hint={t('form.amountHint', bounds.amounts(amountBounds))} error={errors.amount}>
        <Input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" autoComplete="off" data-autofocus />
      </Field>
      <Field label={t('refund.day')} hint={t('form.dayHint', bounds.days(dayBounds))} error={errors.day}>
        <Input type="date" value={day} min={dayBounds.min} max={dayBounds.max} onChange={(e) => setDay(e.target.value)} />
      </Field>
    </ActionDialog>
  );
}
