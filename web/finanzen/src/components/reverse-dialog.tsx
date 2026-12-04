import { Users } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Input } from '@vereinos/ui/components/input';
import { keys, useChange, useMe } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { useApprovalNotice } from '@/lib/approval-notice';
import { formatDay, isDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import type { Entry, ReverseResult } from '@/types';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';

/** The longest reason (the text of the reversal). */
export const MAX_REASON = 140;

/** The day a reversal of e starts with: today, or the last day of its year when that is over. */
function defaultDay(e: Entry, today: string): string {
  return today.startsWith(String(e.year)) ? today : `${e.year}-12-31`;
}

/** The context of a failed reversal: the other half not own (pair), a closed box in the ledger inbox (inbox), reverse otherwise. */
function errorContext(error: unknown, scopedPair: boolean, inbox: boolean): string {
  if (!(error instanceof ApiError)) return 'reverse';
  if (scopedPair && error.status === 404) return 'pair';
  if (inbox && error.code === 'cash_box_closed') return 'inbox';
  return 'reverse';
}

/**
 * Reverses an entry with a day (in the year of the original, not before
 * it, not after today) and a reason. Half of a transfer reverses the
 * pair, which the dialog says. The request goes out once. Booking through
 * a sub cash box, the UI does not know the account of the other half (an
 * entry does not name it, and the cash book keeps only the entries of the
 * account it shows): the dialog says why both must be own, and 404 says
 * the other half is not. With four eyes on (GET /api/me) it says a
 * second person must confirm and asks for "Storno beantragen"; onDone gets
 * the answer either way, an approval (202) also when the switch changed
 * after the dialog opened. defaultReason fills the reason, which stays
 * changeable (the guided reversal of the ledger inbox, F8-iii-b); there
 * (inbox) a closed cash box also says the proposal stays open.
 */
export function ReverseDialog({
  entry,
  today,
  defaultReason = '',
  inbox = false,
  onClose,
  onDone,
}: {
  entry: Entry;
  today: string;
  defaultReason?: string;
  inbox?: boolean;
  onClose: () => void;
  onDone: (result: ReverseResult) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const [day, setDay] = useState(() => defaultDay(entry, today));
  const [reason, setReason] = useState(() => defaultReason.slice(0, MAX_REASON));
  const [errors, setErrors] = useState<{ day?: string; reason?: string }>({});
  const sent = useRef(false);
  const formRef = useRef<HTMLDivElement>(null);
  const reverse = useChange((v: { day: string; reason: string }) => api.reverse(entry.id, v.day, v.reason), [keys.entries, keys.overview, keys.approvals, keys.me]);
  const fourEyes = useMe().data?.four_eyes === true;
  const notice = useApprovalNotice();
  const scopedPair = usePermissions().scoped && entry.transfer_pair_id !== null;
  const yearOver = `${entry.year}-12-31` < today;
  const last = yearOver ? `${entry.year}-12-31` : today;
  const submit = () => {
    if (sent.current) return;
    const next: { day?: string; reason?: string } = {};
    const r = reason.trim();
    if (!r) next.reason = t('reverse.reasonMissing');
    else if (r.length > MAX_REASON) next.reason = t('reverse.reasonLong', { max: MAX_REASON });
    if (!isDay(day)) next.day = t('form.dayInvalid');
    else if (day > today) next.day = t('form.dayFuture');
    else if (!day.startsWith(String(entry.year))) next.day = t('reverse.dayYear', { year: entry.year });
    else if (day < entry.booked_on) next.day = t('reverse.dayBefore', { date: formatDay(entry.booked_on, lang) });
    setErrors(next);
    if (next.day || next.reason) {
      window.setTimeout(() => (formRef.current?.querySelector('[aria-invalid="true"]') as HTMLElement | null)?.focus(), 0);
      return;
    }
    sent.current = true;
    reverse.mutate(
      { day, reason: r },
      {
        onSuccess: (answer) => onDone(answer),
        onError: () => {
          sent.current = false;
        },
      },
    );
  };
  return (
    <FormDialog
      open
      title={t('reverse.title', { number: entry.doc_no })}
      submit={t(fourEyes ? 'reverse.request' : 'reverse.submit')}
      busy={reverse.isPending}
      error={reverse.error}
      errorContext={errorContext(reverse.error, scopedPair, inbox)}
      onSubmit={submit}
      onClose={onClose}
    >
      <div ref={formRef} className="flex flex-col gap-3">
        <p className="text-body-medium text-on-surface-variant">
          {t('reverse.text', { date: formatDay(entry.booked_on, lang), amount: formatCents(entry.amount_cents, lang) })}
        </p>
        {entry.transfer_pair_id && <p className="text-body-medium">{t('reverse.pair')}</p>}
        {fourEyes && (
          <Alert>
            <Users aria-hidden="true" />
            <AlertDescription>{t('reverse.fourEyes', { notice })}</AlertDescription>
          </Alert>
        )}
        <HelpLink href="/hilfe/finanzen#storno" label={t('reverse.help')} className="-ms-3 self-start" />
        <Field label={t('reverse.day')} hint={yearOver ? t('reverse.dayLastOfYear', { year: entry.year }) : undefined} error={errors.day}>
          <Input
            type="date"
            value={day}
            min={entry.booked_on}
            max={last}
            onChange={(e) => {
              setDay(e.target.value);
              setErrors({ ...errors, day: undefined });
            }}
          />
        </Field>
        <Field label={t('reverse.reason')} hint={t('reverse.reasonHint')} error={errors.reason}>
          <Input
            value={reason}
            maxLength={MAX_REASON}
            autoComplete="off"
            onChange={(e) => {
              setReason(e.target.value);
              setErrors({ ...errors, reason: undefined });
            }}
          />
        </Field>
      </div>
    </FormDialog>
  );
}
