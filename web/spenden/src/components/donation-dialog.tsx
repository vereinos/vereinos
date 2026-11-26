import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMe } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { errorKey } from '@/lib/errors';
import { formatDay } from '@/lib/format';
import { inDays, LIMITS, receivedBounds, validText } from '@/lib/limits';
import { parseEuro } from '@/lib/money';
import {
  type Donation,
  type DonationInput,
  type DonationKind,
  DONATION_KINDS,
  type InKind,
  METHODS,
  type Method,
  type MoneyInput,
  VALUATION_BASES,
  type ValuationBasis,
} from '@/types';
import { DonorPicker, type NamedDonor } from './donor-picker';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { HelpLink } from './page';
import { Choice, focusFirstError, YesNo } from './yes-no';

interface Draft {
  kind: DonationKind | null;
  donor: string;
  day: string;
  amount: string;
  method: Method | '';
  earmark: string;
  consideration: boolean | null;
  obligation: boolean | null;
  // A gift in kind only.
  business: boolean | null;
  notService: boolean;
  description: string;
  age: string;
  condition: string;
  underYear: boolean | null;
  price: string;
  basis: ValuationBasis | '';
  note: string;
  documents: boolean | null;
}

/** The fields of the form a 400 of the server names, and the text of its "invalid" there. */
const SERVER_FIELDS: Record<string, { field: keyof Draft; invalid: string }> = {
  amount_cents: { field: 'amount', invalid: 'donation.form.amountInvalid' },
  received_on: { field: 'day', invalid: 'donation.form.dayInvalid' },
  earmark: { field: 'earmark', invalid: 'donation.form.earmarkInvalid' },
  'in_kind.description': { field: 'description', invalid: 'inKind.descriptionInvalid' },
  'in_kind.age': { field: 'age', invalid: 'inKind.ageInvalid' },
  'in_kind.condition': { field: 'condition', invalid: 'inKind.conditionInvalid' },
  'in_kind.business_assets': { field: 'business', invalid: 'donation.form.unanswered' },
  'in_kind.held_under_year': { field: 'underYear', invalid: 'donation.form.unanswered' },
  'in_kind.purchase_price_cents': { field: 'price', invalid: 'inKind.priceInvalid' },
  'in_kind.valuation_basis': { field: 'basis', invalid: 'inKind.basisMissing' },
  'in_kind.valuation_note': { field: 'note', invalid: 'inKind.noteInvalid' },
  'in_kind.valuation_present': { field: 'documents', invalid: 'donation.form.unanswered' },
  'in_kind.not_service': { field: 'notService', invalid: 'inKind.notServiceMissing' },
};

/** The field of the form and its text for a failed save that names one; null otherwise. */
function serverField(error: unknown): { field: keyof Draft; text: string } | null {
  if (!(error instanceof ApiError) || !error.detail.field) return null;
  const f = SERVER_FIELDS[error.detail.field];
  if (!f) return null;
  return { field: f.field, text: error.code === 'invalid' ? f.invalid : errorKey(error) };
}

/**
 * Enters a donation of money or a gift in kind, as one step that cannot be
 * changed later (a correction is a cancellation and a new entry), so a
 * form in stages rather than a wizard with "Später". First the kind, none
 * chosen beforehand; for an item the questions on its origin, time and
 * use, the purchase price and the documents of the value, each notice at
 * its question before anything is saved. Then the questions of Prüfpunkt
 * R11, none answered beforehand: "Gegenleistung" always, "Pflichtzahlung"
 * only for a member. Fields not shown are not sent. onNewDonor leaves for
 * entering a new donor.
 */
export function DonationDialog({
  open,
  donors,
  initialDonor,
  onClose,
  onNewDonor,
  onDone,
}: {
  open: boolean;
  donors: readonly NamedDonor[];
  initialDonor?: string;
  onClose: () => void;
  onNewDonor: () => void;
  onDone: (created: Donation) => void;
}) {
  const { t, i18n } = useTranslation();
  const today = useMe().data?.today ?? '';
  const formRef = useRef<HTMLDivElement>(null);
  const fresh = (): Draft => ({
    kind: null,
    donor: initialDonor ?? '',
    day: today,
    amount: '',
    method: '',
    earmark: '',
    consideration: null,
    obligation: null,
    business: null,
    notService: false,
    description: '',
    age: '',
    condition: '',
    underYear: null,
    price: '',
    basis: '',
    note: '',
    documents: null,
  });
  const [draft, setDraft] = useState<Draft>(fresh);
  const [wasOpen, setWasOpen] = useState(false);
  const [problems, setProblems] = useState<Record<string, string>>({});
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setDraft(fresh());
      setProblems({});
    }
  }
  const create = useChange((d: DonationInput) => api.createDonation(d), [keys.donations, keys.donors]);
  const offered = donors.filter((d) => !d.donor.blocked);
  const chosen = offered.find((d) => d.donor.id === draft.donor)?.donor;
  const isMember = chosen?.kind === 'member';
  const inKind = draft.kind === 'IN_KIND';
  const bounds = receivedBounds(today || '2000-01-01');
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const close = () => {
    create.reset();
    onClose();
  };

  /** The details of the item and the problems of its fields; null details while one is wrong. */
  const itemOf = (value: number | null, p: Record<string, string>): InKind | null => {
    if (draft.business === null) p.business = 'donation.form.unanswered';
    if (!draft.notService) p.notService = 'inKind.notServiceMissing';
    if (!validText(draft.description, LIMITS.inKindDescription)) p.description = 'inKind.descriptionInvalid';
    if (!validText(draft.age, LIMITS.inKindAge)) p.age = 'inKind.ageInvalid';
    if (!validText(draft.condition, LIMITS.inKindCondition)) p.condition = 'inKind.conditionInvalid';
    if (draft.underYear === null) p.underYear = 'donation.form.unanswered';
    const price = draft.underYear ? parseEuro(draft.price) : null;
    if (draft.underYear && (price === null || price < 1)) p.price = 'inKind.priceInvalid';
    if (price !== null && value !== null && value > price) p.amount = 'error.code.value_above_cost';
    if (!draft.basis) p.basis = 'inKind.basisMissing';
    const note = draft.note.trim();
    if ((draft.basis === 'OTHER' || note !== '') && !validText(draft.note, LIMITS.valuationNote)) p.note = 'inKind.noteInvalid';
    if (draft.documents === null) p.documents = 'donation.form.unanswered';
    if (Object.keys(p).length > 0 || draft.business === null || draft.underYear === null || !draft.basis || draft.documents === null) return null;
    return {
      description: draft.description.trim(),
      age: draft.age.trim(),
      condition: draft.condition.trim(),
      ...(note !== '' ? { valuation_note: note } : {}),
      business_assets: draft.business,
      held_under_year: draft.underYear,
      ...(price !== null ? { purchase_price_cents: price } : {}),
      valuation_basis: draft.basis,
      valuation_present: draft.documents,
      not_service: true,
    };
  };

  const submit = () => {
    const p: Record<string, string> = {};
    if (draft.kind === null) p.kind = 'donation.form.kindMissing';
    if (!chosen) p.donor = 'donation.form.donorMissing';
    if (!inDays(draft.day, bounds)) p.day = 'donation.form.dayInvalid';
    const cents = parseEuro(draft.amount);
    if (draft.kind !== null && (cents === null || cents < 1)) p.amount = inKind ? 'donation.form.valueInvalid' : 'donation.form.amountInvalid';
    if (draft.kind === 'MONEY' && !draft.method) p.method = 'donation.form.methodMissing';
    const item = inKind ? itemOf(cents, p) : null;
    if (draft.earmark.trim() !== '' && !validText(draft.earmark, LIMITS.earmark)) p.earmark = 'donation.form.earmarkInvalid';
    if (draft.consideration === null) p.consideration = 'donation.form.unanswered';
    if (isMember && draft.obligation === null) p.obligation = 'donation.form.unanswered';
    setProblems(p);
    if (Object.keys(p).length > 0 || !chosen || cents === null || draft.consideration === null || (inKind ? !item : !draft.method)) {
      focusFirstError(formRef.current);
      return;
    }
    const earmark = draft.earmark.trim() === '' ? null : draft.earmark.trim();
    const money: MoneyInput = { donor_id: chosen.id, received_on: draft.day, amount_cents: cents, method: draft.method as Method, earmark, consideration: draft.consideration };
    if (isMember && draft.obligation !== null) money.member_obligation = draft.obligation;
    const { method: _method, ...rest } = money;
    const body: DonationInput = item ? { kind: 'IN_KIND', ...rest, in_kind: item } : money;
    create.mutate(body, {
      onSuccess: (d) => {
        create.reset();
        onDone(d);
      },
      onError: (e) => {
        const at = serverField(e);
        if (!at) return;
        setProblems({ [at.field]: at.text });
        focusFirstError(formRef.current);
      },
    });
  };
  const err = (k: keyof Draft) => (problems[k] ? t(problems[k], { min: formatDay(bounds.min, i18n.language), max: formatDay(bounds.max, i18n.language) }) : undefined);
  const shownError = serverField(create.error) ? null : create.error;

  return (
    <FormDialog open={open} title={t('donation.title')} submit={t('donation.submit')} busy={create.isPending} error={shownError} onSubmit={submit} onClose={close}>
      <div ref={formRef} className="flex flex-col gap-4">
        <Choice
          legend={t('donation.form.kind')}
          options={DONATION_KINDS.map((k) => ({ value: k, label: t(`donation.kind.${k}`) }))}
          value={draft.kind}
          onChange={(v) => set('kind', v)}
          error={err('kind')}
        />
        <DonorPicker label={t('donation.form.donor')} donors={offered} value={draft.donor} onChange={(v) => set('donor', v)} error={err('donor')} />
        <Button type="button" variant="outline" className="self-start" onClick={onNewDonor}>
          {t('donation.newDonor')}
        </Button>
        <Field label={t('donation.form.day')} error={err('day')}>
          <Input type="date" value={draft.day} min={bounds.min} max={bounds.max} onChange={(e) => set('day', e.target.value)} />
        </Field>
        {inKind ? (
          <>
            <YesNo
              question={t('inKind.business')}
              hint={t('inKind.businessHint')}
              notice={draft.business ? t('inKind.businessNotice') : undefined}
              value={draft.business}
              onChange={(v) => set('business', v)}
              error={err('business')}
            />
            <NotService checked={draft.notService} onChange={(v) => set('notService', v)} error={err('notService')} />
            <Field label={t('inKind.description')} hint={t('inKind.descriptionHint')} error={err('description')}>
              <Input value={draft.description} onChange={(e) => set('description', e.target.value)} autoComplete="off" maxLength={LIMITS.inKindDescription} />
            </Field>
            <Field label={t('inKind.age')} hint={t('inKind.ageHint')} error={err('age')}>
              <Input value={draft.age} onChange={(e) => set('age', e.target.value)} autoComplete="off" maxLength={LIMITS.inKindAge} />
            </Field>
            <Field label={t('inKind.condition')} hint={t('inKind.conditionHint')} error={err('condition')}>
              <Input value={draft.condition} onChange={(e) => set('condition', e.target.value)} autoComplete="off" maxLength={LIMITS.inKindCondition} />
            </Field>
            <YesNo
              question={t('inKind.underYear')}
              hint={t('inKind.underYearHint')}
              notice={draft.underYear ? t('inKind.underYearNotice') : undefined}
              value={draft.underYear}
              onChange={(v) => set('underYear', v)}
              error={err('underYear')}
            />
            {draft.underYear && (
              <Field label={t('inKind.price')} hint={t('donation.form.amountHint')} error={err('price')}>
                <Input inputMode="decimal" value={draft.price} onChange={(e) => set('price', e.target.value)} autoComplete="off" />
              </Field>
            )}
            <Field label={t('donation.form.value')} hint={t('donation.form.valueHint')} error={err('amount')}>
              <Input inputMode="decimal" value={draft.amount} onChange={(e) => set('amount', e.target.value)} autoComplete="off" />
            </Field>
            <Field label={t('inKind.basis')} error={err('basis')}>
              <Select value={draft.basis} onChange={(e) => set('basis', e.target.value as ValuationBasis | '')}>
                <option value="">{t('donation.form.methodChoose')}</option>
                {VALUATION_BASES.map((b) => (
                  <option key={b} value={b}>
                    {t(`valuationBasis.${b}`)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t('inKind.note')} hint={t('inKind.noteHint')} error={err('note')}>
              <Input value={draft.note} onChange={(e) => set('note', e.target.value)} autoComplete="off" maxLength={LIMITS.valuationNote} />
            </Field>
            <YesNo
              question={t('inKind.documents')}
              hint={t('inKind.documentsHint')}
              notice={draft.documents === false ? t('inKind.documentsNotice') : undefined}
              value={draft.documents}
              onChange={(v) => set('documents', v)}
              error={err('documents')}
            />
          </>
        ) : draft.kind === 'MONEY' ? (
          <>
            <Field label={t('donation.form.amount')} hint={t('donation.form.amountHint')} error={err('amount')}>
              <Input inputMode="decimal" value={draft.amount} onChange={(e) => set('amount', e.target.value)} autoComplete="off" />
            </Field>
            <Field label={t('donation.form.method')} error={err('method')}>
              <Select value={draft.method} onChange={(e) => set('method', e.target.value as Method | '')}>
                <option value="">{t('donation.form.methodChoose')}</option>
                {METHODS.map((m) => (
                  <option key={m} value={m}>
                    {t(`method.${m}`)}
                  </option>
                ))}
              </Select>
            </Field>
          </>
        ) : null}
        <Field label={t('donation.form.earmark')} hint={t('donation.form.earmarkHint')} error={err('earmark')}>
          <Input value={draft.earmark} onChange={(e) => set('earmark', e.target.value)} autoComplete="off" maxLength={LIMITS.earmark} />
        </Field>
        <YesNo question={t('question.consideration')} hint={t('question.considerationHint')} value={draft.consideration} onChange={(v) => set('consideration', v)} error={err('consideration')} />
        {isMember && (
          <YesNo question={t('question.member_obligation')} hint={t('question.member_obligationHint')} value={draft.obligation} onChange={(v) => set('obligation', v)} error={err('obligation')} />
        )}
        <p className="text-body-small text-on-surface-variant">{t(inKind ? 'donation.finalInKind' : 'donation.final')}</p>
        {inKind && <HelpLink href="/hilfe/spenden-sachspende" label={t('inKind.help')} className="-ms-3 self-start" />}
      </div>
    </FormDialog>
  );
}

/** The box "Es ist eine Sache – keine Zeit und keine Nutzung", required, with what does not count under it. */
function NotService({ checked, onChange, error }: { checked: boolean; onChange: (v: boolean) => void; error?: string }) {
  const { t } = useTranslation();
  const id = useId();
  return (
    <div className="flex flex-col gap-1">
      <label className="text-body-large flex min-h-12 items-start gap-3">
        <input
          type="checkbox"
          className="accent-primary mt-1 size-5 shrink-0"
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
          aria-invalid={error ? true : undefined}
          aria-describedby={[`${id}-hint`, error ? `${id}-error` : ''].filter(Boolean).join(' ')}
        />
        <span>{t('inKind.notService')}</span>
      </label>
      <p id={`${id}-hint`} className="text-body-small text-on-surface-variant ms-8">
        {t('inKind.notServiceHint')}
      </p>
      {error && (
        <p id={`${id}-error`} className="text-body-small text-error ms-8">
          {error}
        </p>
      )}
    </div>
  );
}
