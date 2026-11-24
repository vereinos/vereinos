import { useQueryClient } from '@tanstack/react-query';
import { TriangleAlert } from 'lucide-react';
import { type FormEvent, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useMandates, useMembers } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { inAmount, inDays, RETURN_FEE, returnBounds } from '@/lib/limits';
import { nameOf } from '@/lib/members';
import { formatCents, parseEuro } from '@/lib/money';
import { useOnline } from '@/lib/online';
import { type CollectionItem, NO_FEE_REASONS, RETURN_EFFECTS, RETURN_REASONS, type ReturnInput, type ReturnReason } from '@/types';
import { DialogError } from './collect';
import { Field } from './field';
import { MemberPicker } from './member-picker';
import { Modal } from './modal';
import { HelpLink } from './page';
import { Loading } from './states';

const HELP = '/hilfe/beitraege-einzug#ruecklastschrift';

/** "AM04 – Konto nicht gedeckt": the code with its short text; an unknown code alone. */
export function returnReasonText(t: (key: string) => string, code: string): { code: string; text: string } {
  return { code, text: (RETURN_REASONS as readonly string[]).includes(code) ? t(`returns.reason.${code}`) : code };
}

/**
 * "Rücklastschrift erfassen" for one item of a booked collection: the day
 * (collection day to today), the reason code with what follows, and
 * optionally the bank fee as R8 has it: only with the box, never with
 * MD01, owed by a payer of the mandate. With a fee it waits for the
 * mandates (who pays). It sends once; a 409 reloads the collection
 * (onConflict) and the dialog stays open with its text.
 */
export function ReturnDialog({
  item,
  collectionDate,
  today,
  onDone,
  onConflict,
  onClose,
}: {
  item: CollectionItem;
  collectionDate: string;
  today: string;
  onDone: (withFee: boolean) => void;
  onConflict: () => void;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const mandates = useMandates();
  const members = useMembers();
  const bounds = returnBounds(collectionDate, today);
  const range = { min: formatDay(bounds.min, lang), max: formatDay(bounds.max, lang) };
  const amounts = { minAmount: formatCents(RETURN_FEE.min, lang), maxAmount: formatCents(RETURN_FEE.max, lang) };

  const [day, setDay] = useState(today);
  const [reason, setReason] = useState<ReturnReason | ''>('');
  const [fee, setFee] = useState('');
  const [actual, setActual] = useState(false);
  const [chosen, setChosen] = useState('');
  const [errors, setErrors] = useState<{ day?: string; reason?: string; fee?: string }>({});
  const [busy, setBusy] = useState(false);
  const sending = useRef(false);
  const [error, setError] = useState<{ error: unknown; context?: string } | null>(null);

  const payers = mandates.data?.find((m) => m.reference === item.mandate_reference)?.payers ?? [];
  const feeAllowed = reason !== '' && !NO_FEE_REASONS.includes(reason);
  const withFee = feeAllowed && fee.trim() !== '';
  const member = payers.length === 1 ? payers[0]! : chosen;
  const nameOfMember = (m: string) => (members.data ? (nameOf(members.byId, m) ?? t('member.deleted')) : m);

  // Why "Buchen" is off, in the order to fix it; the first is shown and described.
  const blocked = !online
    ? t('collect.offline')
    : withFee && !actual
      ? t('returns.feeActualFirst')
      : withFee && !mandates.data
        ? t('returns.mandatesFirst')
        : withFee && !member
          ? t('returns.feeMemberFirst')
          : null;

  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (blocked || sending.current) return;
    const found: typeof errors = {};
    if (!inDays(day, bounds)) found.day = t('form.dayRange', range);
    if (reason === '') found.reason = t('returns.reasonMissing');
    const cents = withFee ? parseEuro(fee) : null;
    if (withFee && !inAmount(cents, RETURN_FEE)) found.fee = t('form.amountRange', amounts);
    setErrors(found);
    if (Object.keys(found).length > 0 || reason === '') return;
    const body: ReturnInput = { returned_on: day, reason };
    if (withFee && cents !== null) Object.assign(body, { fee_cents: cents, fee_actual: true, fee_member: member });

    sending.current = true;
    setBusy(true);
    setError(null);
    try {
      await api.returnItem(item.id, body);
      await Promise.all([
        qc.invalidateQueries({ queryKey: keys.collections }),
        qc.invalidateQueries({ queryKey: keys.mandates }),
        qc.invalidateQueries({ queryKey: keys.history }),
        qc.invalidateQueries({ queryKey: keys.openItems }),
      ]);
      onDone(withFee);
    } catch (err) {
      sending.current = false;
      setBusy(false);
      // The server names no field: the bounds of day and fee were checked here, so with a fee it is the member.
      setError({ error: err, context: withFee ? 'fee_member' : 'returned_on' });
      if (err instanceof ApiError && err.status === 409) onConflict();
    }
  };

  const effect = reason === '' ? null : RETURN_EFFECTS[reason];
  const blockedId = `${id}-blocked`;

  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-text`} onClose={onClose}>
      <form noValidate onSubmit={(e) => void send(e)} className="flex flex-col gap-4">
        <h2 id={`${id}-title`} className="text-headline-small">
          {t('returns.title')}
        </h2>
        <p id={`${id}-text`} className="text-body-medium text-on-surface-variant">
          {t('returns.intro', {
            reference: item.mandate_reference,
            iban: item.iban,
            amount: formatCents(item.amount_cents, lang),
            day: formatDay(collectionDate, lang),
          })}
        </p>
        <p className="text-body-medium">{t('returns.irreversible')}</p>
        <Field label={t('returns.day')} hint={t('form.dayHint', range)} error={errors.day}>
          <Input type="date" value={day} min={bounds.min} max={bounds.max} onChange={(e) => setDay(e.target.value)} data-autofocus />
        </Field>
        <Field label={t('returns.reasonLabel')} error={errors.reason}>
          <Select value={reason} onChange={(e) => setReason(e.target.value as ReturnReason | '')}>
            <option value="">{t('returns.reasonChoose')}</option>
            {RETURN_REASONS.map((r) => (
              <option key={r} value={r}>
                {t('returns.option', { code: r, text: t(`returns.reason.${r}`), effect: t(`returns.effect.${RETURN_EFFECTS[r]}`) })}
              </option>
            ))}
          </Select>
        </Field>
        {effect === 'invalid' && (
          <div role="note" className="bg-error-container text-on-error-container flex items-start gap-3 rounded-medium p-3">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            <p className="text-body-medium">
              <span className="sr-only">{t('returns.warning')}: </span>
              <strong className="text-title-small block">{t('returns.effect.invalid')}</strong>
              {t('returns.effectText.invalid')}
            </p>
          </div>
        )}
        {effect && effect !== 'invalid' && <p className="text-body-medium text-on-surface-variant">{t(`returns.effectText.${effect}`)}</p>}

        {reason !== '' && !feeAllowed && <p className="text-body-medium text-on-surface-variant">{t('returns.feeNone')}</p>}
        {feeAllowed && (
          <fieldset className="border-outline-variant flex flex-col gap-3 rounded-medium border p-3">
            <legend className="text-title-small px-1">{t('returns.feeTitle')}</legend>
            <p className="text-body-small text-on-surface-variant">{t('returns.feeHint')}</p>
            <Field label={t('returns.feeAmount')} hint={t('form.amountHint', amounts)} error={errors.fee} className="sm:max-w-xs">
              <Input value={fee} onChange={(e) => setFee(e.target.value)} inputMode="decimal" autoComplete="off" />
            </Field>
            <label className="text-body-large flex min-h-12 items-start gap-3">
              <input type="checkbox" className="accent-primary mt-1 size-5 shrink-0" checked={actual} onChange={(e) => setActual(e.target.checked)} />
              <span>{t('returns.feeActual')}</span>
            </label>
            {withFee && mandates.isPending && <Loading />}
            {withFee && !mandates.data && mandates.isError && (
              <div role="alert" className="flex flex-col items-start gap-2">
                <p className="text-body-medium">{t('returns.mandatesError')}</p>
                <Button type="button" variant="outline" onClick={() => void mandates.refetch()}>
                  {t('action.retry')}
                </Button>
              </div>
            )}
            {withFee && payers.length === 1 && <p className="text-body-medium">{t('returns.feeMemberOne', { name: nameOfMember(payers[0]!) })}</p>}
            {withFee && payers.length > 1 && (
              <fieldset className="flex flex-col">
                <legend className="text-title-small mb-1">{t('returns.feeMember')}</legend>
                {payers.map((p) => (
                  <label key={p} className="text-body-large flex min-h-12 items-center gap-3">
                    <input type="radio" name={`${id}-member`} className="accent-primary size-5 shrink-0" checked={chosen === p} onChange={() => setChosen(p)} />
                    <span>{nameOfMember(p)}</span>
                  </label>
                ))}
              </fieldset>
            )}
            {withFee && payers.length === 0 && mandates.data && (
              <div className="flex flex-col gap-2">
                <p className="text-body-medium text-on-surface-variant">{t('returns.feeMemberNoPayer')}</p>
                <MemberPicker label={t('returns.feeMemberPick')} members={members.data ?? []} value={chosen} onChange={setChosen} />
              </div>
            )}
          </fieldset>
        )}

        <DialogError error={error?.error} context={error?.context} />
        <p>
          <HelpLink href={HELP} label={t('returns.help')} className="-ms-3" />
        </p>
        {blocked && (
          <p id={blockedId} className="text-body-medium text-on-surface-variant">
            {blocked}
          </p>
        )}
        <div className="flex flex-col-reverse gap-2 sm:flex-row sm:flex-wrap sm:justify-end">
          <Button type="button" variant="ghost" className="w-full sm:w-auto" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          <Button type="submit" className="w-full sm:w-auto" disabled={busy || blocked !== null} aria-describedby={blocked ? blockedId : undefined}>
            {t('returns.send')}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
