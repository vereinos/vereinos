import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useMe } from '@/api/hooks';
import { api } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { inDays, LIMITS, receivedBounds, validText } from '@/lib/limits';
import { parseEuro } from '@/lib/money';
import { type Donation, type DonationInput, METHODS, type Method } from '@/types';
import { DonorPicker, type NamedDonor } from './donor-picker';
import { Field } from './field';
import { FormDialog } from './form-dialog';
import { focusFirstError, YesNo } from './yes-no';

interface Draft {
  donor: string;
  day: string;
  amount: string;
  method: Method | '';
  earmark: string;
  consideration: boolean | null;
  obligation: boolean | null;
}

/**
 * Enters a donation with the questions of Prüfpunkt R11, none answered
 * beforehand: "Gegenleistung" always, "Pflichtzahlung" only for a member.
 * The answers cannot be changed later; a correction is a cancellation and
 * a new entry. onNewDonor leaves for entering a new donor.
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
  const fresh = (): Draft => ({ donor: initialDonor ?? '', day: today, amount: '', method: '', earmark: '', consideration: null, obligation: null });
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
  const bounds = receivedBounds(today || '2000-01-01');
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const close = () => {
    create.reset();
    onClose();
  };
  const submit = () => {
    const p: Record<string, string> = {};
    if (!chosen) p.donor = 'donation.form.donorMissing';
    if (!inDays(draft.day, bounds)) p.day = 'donation.form.dayInvalid';
    const cents = parseEuro(draft.amount);
    if (cents === null || cents < 1) p.amount = 'donation.form.amountInvalid';
    if (!draft.method) p.method = 'donation.form.methodMissing';
    if (draft.earmark.trim() !== '' && !validText(draft.earmark, LIMITS.earmark)) p.earmark = 'donation.form.earmarkInvalid';
    if (draft.consideration === null) p.consideration = 'donation.form.unanswered';
    if (isMember && draft.obligation === null) p.obligation = 'donation.form.unanswered';
    setProblems(p);
    if (Object.keys(p).length > 0 || !chosen || cents === null || !draft.method || draft.consideration === null) {
      focusFirstError(formRef.current);
      return;
    }
    const body: DonationInput = {
      donor_id: chosen.id,
      received_on: draft.day,
      amount_cents: cents,
      method: draft.method,
      earmark: draft.earmark.trim() === '' ? null : draft.earmark.trim(),
      consideration: draft.consideration,
    };
    if (isMember && draft.obligation !== null) body.member_obligation = draft.obligation;
    create.mutate(body, {
      onSuccess: (d) => {
        create.reset();
        onDone(d);
      },
    });
  };
  const err = (k: string) => (problems[k] ? t(problems[k], { min: formatDay(bounds.min, i18n.language), max: formatDay(bounds.max, i18n.language) }) : undefined);

  return (
    <FormDialog
      open={open}
      title={t('donation.title')}
      submit={t('donation.submit')}
      busy={create.isPending}
      error={create.error}
      onSubmit={submit}
      onClose={close}
    >
      <div ref={formRef} className="flex flex-col gap-4">
        <DonorPicker label={t('donation.form.donor')} donors={offered} value={draft.donor} onChange={(v) => set('donor', v)} error={err('donor')} />
        <Button type="button" variant="outline" className="self-start" onClick={onNewDonor}>
          {t('donation.newDonor')}
        </Button>
        <Field label={t('donation.form.day')} error={err('day')}>
          <Input type="date" value={draft.day} min={bounds.min} max={bounds.max} onChange={(e) => set('day', e.target.value)} />
        </Field>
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
        <Field label={t('donation.form.earmark')} hint={t('donation.form.earmarkHint')} error={err('earmark')}>
          <Input value={draft.earmark} onChange={(e) => set('earmark', e.target.value)} autoComplete="off" maxLength={LIMITS.earmark} />
        </Field>
        <YesNo question={t('question.consideration')} hint={t('question.considerationHint')} value={draft.consideration} onChange={(v) => set('consideration', v)} error={err('consideration')} />
        {isMember && (
          <YesNo question={t('question.member_obligation')} hint={t('question.member_obligationHint')} value={draft.obligation} onChange={(v) => set('obligation', v)} error={err('obligation')} />
        )}
        <p className="text-body-small text-on-surface-variant">{t('donation.final')}</p>
      </div>
    </FormDialog>
  );
}
