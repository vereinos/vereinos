import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Input } from '@vereinos/ui/components/input';
import { cn } from '@vereinos/ui/lib/utils';
import { useMe } from '@/api/hooks';
import { formatDay } from '@/lib/format';
import { RESERVES_HELP } from '@/lib/help';
import { formatCents } from '@/lib/money';
import { checkMove, chars, MAX_REF, type MoveErrors, type MoveForm } from '@/lib/reserves';
import { amountKeyboard } from '@/lib/setup';
import { BUDGET_BODIES, type ReserveInYear, type ReserveMoveInput, type ReserveMoveKind } from '@/types';
import { Check } from './check';
import { Choice } from './choice';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';

/**
 * An allocation to or a release from a reserve in the year of the page:
 * amount, day and body of the decision, an optional reference and the box
 * that makes the entry final; "Eintragen" stays off until it is ticked.
 */
export function ReserveMoveDialog({
  reserve,
  kind,
  year,
  busy,
  error,
  onClose,
  onRecord,
}: {
  reserve: ReserveInYear;
  kind: ReserveMoveKind;
  year: number;
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onRecord: (input: ReserveMoveInput) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const today = useMe().data?.today ?? '';
  const [form, setForm] = useState<MoveForm>({ amount: '', day: today, body: '', ref: '', confirmed: false });
  // The state as the dialog opened: a reload meanwhile does not move the limit under the person's eyes.
  const [closing] = useState(reserve.closing_cents);
  const [errors, setErrors] = useState<MoveErrors>({});
  const set = (patch: Partial<MoveForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setErrors((e) => {
      const next = { ...e };
      for (const k of Object.keys(patch)) delete next[k as keyof MoveErrors];
      return next;
    });
  };
  const min = `${year}-01-01`;
  const submit = () => {
    if (!form.confirmed) return;
    const checked = checkMove(form, kind, year, today, closing, lang);
    if ('errors' in checked) {
      setErrors(checked.errors);
      return;
    }
    onRecord(checked.input);
  };
  const values = { max: MAX_REF, min: formatDay(min, lang), closing: formatCents(closing, lang), year };
  const err = (k: keyof MoveErrors) => (errors[k] ? t(errors[k]!, values) : undefined);
  const n = chars(form.ref);
  const release = kind === 'RELEASE';
  return (
    <FormDialog
      open
      title={t(release ? 'reserves.move.releaseTitle' : 'reserves.move.allocateTitle', { name: reserve.name })}
      submit={t('reserves.move.submit')}
      busy={busy}
      disabled={!form.confirmed}
      error={error}
      errorContext="reserve"
      hold
      onSubmit={submit}
      onClose={onClose}
    >
      <p className="text-body-medium text-on-surface-variant">{t(release ? 'reserves.move.releaseText' : 'reserves.move.allocateText')}</p>
      <HelpLink href={`${RESERVES_HELP}#beschluss`} label={t('reserves.move.help')} className="-ms-3 self-start" />
      <dl className="text-body-medium flex flex-col gap-1">
        <div className="flex flex-wrap gap-x-2">
          <dt className="text-on-surface-variant">{t('reserves.move.year')}</dt>
          <dd>{year}</dd>
        </div>
        {release && (
          <div className="flex flex-wrap gap-x-2">
            <dt className="text-on-surface-variant">{t('reserves.figures.closing')}</dt>
            <dd className="whitespace-nowrap tabular-nums">{formatCents(closing, lang)}</dd>
          </div>
        )}
      </dl>
      <Field label={t('form.amount')} hint={t('reserves.move.amountHint')} error={err('amount')}>
        <Input className="w-full max-w-56" value={form.amount} {...amountKeyboard('CASH')} autoComplete="off" onChange={(e) => set({ amount: e.target.value })} />
      </Field>
      <Field label={t('budget.adopt.day')} error={err('day')}>
        <Input type="date" className="w-full max-w-56" min={min} max={today || undefined} value={form.day} onChange={(e) => set({ day: e.target.value })} />
      </Field>
      <Choice
        legend={t('budget.adopt.body')}
        value={form.body}
        onChange={(v) => set({ body: v })}
        options={BUDGET_BODIES.map((v) => ({ value: v, label: t(`budget.body.${v}`) }))}
        error={err('body')}
      />
      <Field label={t('budget.adopt.ref')} hint={t('budget.adopt.refHint', { max: MAX_REF })} error={err('ref')}>
        <Input autoComplete="off" value={form.ref} onChange={(e) => set({ ref: e.target.value })} />
      </Field>
      <p aria-live="polite" className={cn('text-body-small text-end tabular-nums', n > MAX_REF ? 'text-error' : 'text-on-surface-variant')}>
        {t('budget.adopt.counter', { n, max: MAX_REF })}
      </p>
      <Check label={t('reserves.move.confirm')} checked={form.confirmed} onChange={(v) => set({ confirmed: v })} />
    </FormDialog>
  );
}
