import { useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { keys, useDonations } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { formatDay } from '@/lib/format';
import { addressOf, type AddressFields, EMPTY_ADDRESS, LIMITS } from '@/lib/limits';
import { formatCents } from '@/lib/money';
import { isOpen, openYears } from '@/lib/receipts';
import { useOnline } from '@/lib/online';
import type { Address, Donation, Donor, IssueInput, Receipt, ReceiptSubject } from '@/types';
import { Field } from './field';
import { Modal } from './modal';
import { HelpLink } from './page';
import { PrintError } from './print-dialog';
import { focusFirstError } from './yes-no';

/**
 * What to issue: a receipt of one donation, the collective receipt of a
 * donor and year, or the replacement of a revoked receipt (one open
 * donation or a year of the same donor, chosen in the dialog).
 */
export type IssueTarget =
  | { kind: 'single'; donation: Donation; donor: Donor; name: string }
  | { kind: 'collective'; donor: Donor; name: string; year: number }
  | { kind: 'replace'; receipt: Receipt; donor: Donor; name: string };

type Step = 'choose' | 'preview' | 'address' | 'issue';

const ADDRESS_FIELDS: (keyof AddressFields)[] = ['street', 'postcode', 'city', 'country'];

/**
 * Issues a receipt in two steps: (1) the preview, opened as page in a new
 * window; on 409 address_missing for a member the form of the address,
 * then the preview again; (2) the boxes R14 and "preview checked", then
 * the receipt in a new window and its number as message. The address typed
 * by hand lives in the state of this dialog only and goes with closing;
 * for an external it is never sent (the server takes the donor's).
 */
export function IssueDialog({ target, onClose, onDone }: { target: IssueTarget | null; onClose: () => void; onDone: (message: string) => void }) {
  return target ? <IssueSteps key={targetKey(target)} target={target} onClose={onClose} onDone={onDone} /> : null;
}

function targetKey(t: IssueTarget): string {
  if (t.kind === 'single') return `single-${t.donation.id}`;
  if (t.kind === 'collective') return `collective-${t.donor.id}-${t.year}`;
  return `replace-${t.receipt.id}`;
}

function IssueSteps({ target, onClose, onDone }: { target: IssueTarget; onClose: () => void; onDone: (message: string) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const heading = useRef<HTMLHeadingElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const replacing = target.kind === 'replace';
  const donations = useDonations(null, replacing ? target.donor.id : undefined);
  const open = useMemo(() => (replacing ? (donations.data ?? []).filter(isOpen) : []), [replacing, donations.data]);
  const years = useMemo(() => openYears(open), [open]);
  const [step, setStep] = useState<Step>(replacing ? 'choose' : 'preview');
  const [mode, setMode] = useState<'single' | 'collective'>('single');
  const [donationId, setDonationId] = useState('');
  const [year, setYear] = useState('');
  const [choiceMissing, setChoiceMissing] = useState(false);
  const [fields, setFields] = useState<AddressFields>(EMPTY_ADDRESS);
  const [recipient, setRecipient] = useState<Address | null>(null);
  const [problems, setProblems] = useState<Partial<Record<keyof AddressFields, string>>>({});
  const [liability, setLiability] = useState(false);
  const [checked, setChecked] = useState(false);
  const [boxMissing, setBoxMissing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const external = target.donor.kind === 'external';

  // After every change of step the focus goes to the heading, in the
  // form of the address to its first field.
  const moved = useRef(false);
  useEffect(() => {
    if (!moved.current) {
      moved.current = true;
      return;
    }
    if (step === 'address') formRef.current?.querySelector<HTMLElement>('input')?.focus();
    else heading.current?.focus();
  }, [step]);

  const subject = (): ReceiptSubject | null => {
    if (target.kind === 'single') return { donation_id: target.donation.id };
    if (target.kind === 'collective') return { donor_id: target.donor.id, year: target.year };
    if (mode === 'single') return donationId ? { donation_id: donationId } : null;
    return year ? { donor_id: target.donor.id, year: Number(year) } : null;
  };
  // The one donation of a single receipt (also as replacement); a gift in kind gets SINGLE_IN_KIND.
  const single = target.kind === 'single' ? target.donation : target.kind === 'replace' && mode === 'single' ? open.find((x) => x.id === donationId) : undefined;
  const inKind = single?.kind === 'IN_KIND';
  const input = (with_: Address | null = recipient): IssueInput => ({
    subject: subject()!,
    ...(inKind ? { kind: 'SINGLE_IN_KIND' as const } : {}),
    ...(with_ && !external ? { recipient: with_ } : {}),
    ...(target.kind === 'replace' ? { replaces_id: target.receipt.id } : {}),
  });

  const fail = (e: unknown) => {
    if (e instanceof ApiError && e.code === 'address_missing' && !external) {
      setError(null);
      setStep('address');
      return;
    }
    setError(e);
  };

  const preview = async (with_: Address | null) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await openPrintout(() => api.previewReceipt(input(with_)));
      setStep('issue');
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  };

  const issue = async () => {
    if (busy) return;
    if (!liability || !checked) {
      setBoxMissing(true);
      focusFirstError(formRef.current);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const page = await openPrintout(() => api.issueReceipt(input()));
      await Promise.all([qc.invalidateQueries({ queryKey: keys.donations }), qc.invalidateQueries({ queryKey: keys.receipts })]);
      const hints = page.hints.filter((h) => i18n.exists(`hint.${h}`)).map((h) => t(`hint.${h}`));
      onDone([t('issue.done', { number: page.number ?? '' }), ...hints].join(' '));
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (step === 'choose') {
      if (!subject()) {
        setChoiceMissing(true);
        focusFirstError(formRef.current);
        return;
      }
      setStep('preview');
    } else if (step === 'preview') void preview(recipient);
    else if (step === 'address') {
      const { address, problems: p } = addressOf(fields);
      const missing = address === null && Object.keys(p).length === 0 ? { street: 'issue.address.required' } : {};
      const all = { ...p, ...missing };
      setProblems(all);
      if (Object.keys(all).length > 0) {
        focusFirstError(formRef.current);
        return;
      }
      setRecipient(address);
      void preview(address);
    } else void issue();
  };

  const title =
    target.kind === 'single'
      ? t(inKind ? 'issue.titleInKind' : 'issue.titleSingle')
      : target.kind === 'collective'
        ? t('issue.titleCollective')
        : t(inKind && step !== 'choose' ? 'issue.titleReplaceInKind' : 'issue.titleReplace', { number: target.receipt.number });
  const label = (d: Donation): string => {
    const values = { date: formatDay(d.received_on, lang), amount: formatCents(d.amount_cents, lang) };
    if (d.kind === 'IN_KIND') return t('issue.singleInKind', { ...values, description: d.in_kind?.description ?? t('inKind.locked') });
    return t('issue.single', values);
  };
  const what = (): string => {
    if (single) return label(single);
    if (target.kind === 'collective') return t('issue.collective', { year: target.year });
    return mode === 'collective' && year ? t('issue.collective', { year }) : '';
  };
  const stepLine = step === 'choose' ? t('issue.stepChoose') : step === 'issue' ? t('issue.stepIssue') : t('issue.stepPreview');
  const submitLabel = step === 'choose' ? t('issue.next') : step === 'issue' ? t('issue.submit') : t('issue.preview');
  const nothingOpen = step === 'choose' && donations.isSuccess && open.length === 0;
  const err = (k: keyof AddressFields) => (problems[k] ? t(problems[k]) : undefined);

  return (
    <Modal open labelledBy={`${id}-title`} describedBy={`${id}-step`} onClose={onClose}>
      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <h2 ref={heading} id={`${id}-title`} tabIndex={-1} data-autofocus="" className="text-headline-small outline-none">
            {title}
          </h2>
          <p id={`${id}-step`} className="text-body-medium text-on-surface-variant">
            {stepLine}
          </p>
        </div>
        <dl className="text-body-large grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
          <dt className="text-on-surface-variant">{t('issue.donor')}</dt>
          <dd className="break-words">{target.name}</dd>
          {step !== 'choose' && (
            <>
              <dt className="text-on-surface-variant">{t('issue.what')}</dt>
              <dd className="break-words">{what()}</dd>
            </>
          )}
          {recipient && step !== 'address' && (
            <>
              <dt className="text-on-surface-variant">{t('issue.address.label')}</dt>
              <dd className="break-words">{[recipient.street, `${recipient.postcode} ${recipient.city}`, recipient.country ?? 'DE'].join(', ')}</dd>
            </>
          )}
        </dl>

        {step === 'choose' &&
          (nothingOpen ? (
            <p className="text-body-medium text-on-surface-variant">{t('issue.nothingOpen')}</p>
          ) : (
            <>
              <fieldset className="flex flex-col gap-1">
                <legend className="text-label-large mb-1">{t('issue.mode')}</legend>
                {(['single', 'collective'] as const).map((m) => (
                  <label key={m} className="text-body-large flex min-h-12 items-center gap-3">
                    <input
                      type="radio"
                      name={`${id}-mode`}
                      className="accent-primary size-5"
                      checked={mode === m}
                      onChange={() => {
                        setMode(m);
                        setChoiceMissing(false);
                      }}
                    />
                    {t(`issue.mode_${m}`)}
                  </label>
                ))}
              </fieldset>
              {mode === 'single' ? (
                <Field label={t('issue.donation')} error={choiceMissing ? t('issue.choiceMissing') : undefined}>
                  <Select value={donationId} onChange={(e) => (setDonationId(e.target.value), setChoiceMissing(false))}>
                    <option value="">{t('member.choose')}</option>
                    {open.map((d) => (
                      <option key={d.id} value={d.id}>
                        {label(d)}
                      </option>
                    ))}
                  </Select>
                </Field>
              ) : (
                <Field label={t('issue.year')} error={choiceMissing ? t('issue.choiceMissing') : undefined}>
                  <Select value={year} onChange={(e) => (setYear(e.target.value), setChoiceMissing(false))}>
                    <option value="">{t('member.choose')}</option>
                    {years.map((y) => (
                      <option key={y} value={y}>
                        {y}
                      </option>
                    ))}
                  </Select>
                </Field>
              )}
            </>
          ))}

        {step === 'preview' && <p className="text-body-medium text-on-surface-variant">{t('issue.previewText')}</p>}

        {step === 'address' && (
          <fieldset className="flex flex-col gap-3">
            <legend className="text-label-large mb-1">{t('issue.address.title')}</legend>
            <p className="text-body-small text-on-surface-variant">{t('issue.address.hint')}</p>
            {ADDRESS_FIELDS.map((k) => (
              <Field key={k} label={t(`donors.form.${k}`)} hint={k === 'country' ? t('donors.form.countryHint') : undefined} error={err(k)}>
                <Input
                  value={fields[k]}
                  onChange={(e) => {
                    setFields({ ...fields, [k]: e.target.value });
                    setProblems({ ...problems, [k]: undefined });
                  }}
                  autoComplete="off"
                  maxLength={k === 'country' ? 2 : k === 'postcode' ? LIMITS.postcode : LIMITS.addressPart}
                  className={k === 'country' ? 'max-w-24' : undefined}
                />
              </Field>
            ))}
          </fieldset>
        )}

        {step === 'issue' && (
          <div className="flex flex-col gap-2">
            <p className="text-body-medium text-on-surface-variant">{t('issue.issueText')}</p>
            <p className="text-body-large">{t('issue.liabilityPlain')}</p>
            {(
              [
                ['liability', liability, setLiability, t('issue.liability')],
                ['checked', checked, setChecked, t('issue.checked')],
              ] as const
            ).map(([k, value, set, label]) => {
              const missing = boxMissing && !value;
              return (
                <div key={k} className="flex flex-col gap-1">
                  <label className="text-body-large flex min-h-12 items-start gap-3">
                    <input
                      type="checkbox"
                      className="accent-primary mt-1 size-5 shrink-0"
                      checked={value}
                      onChange={(e) => set(e.target.checked)}
                      aria-invalid={missing ? true : undefined}
                      aria-describedby={missing ? `${id}-${k}-error` : undefined}
                    />
                    <span>{label}</span>
                  </label>
                  {missing && (
                    <p id={`${id}-${k}-error`} className="text-body-small text-error ms-8">
                      {t('issue.boxMissing')}
                    </p>
                  )}
                </div>
              );
            })}
          </div>
        )}

        <PrintError error={error} context="issue" extra={external && error instanceof ApiError && error.code === 'address_missing' ? t('issue.externalAddress') : undefined} />
        <HelpLink href="/hilfe/spenden-bestaetigungen#ausstellen" className="-ms-3 self-start" />
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={onClose}>
            {t('action.cancel')}
          </Button>
          {recipient && (step === 'preview' || step === 'issue') && (
            <Button type="button" variant="outline" onClick={() => setStep('address')} disabled={busy}>
              {t('issue.address.change')}
            </Button>
          )}
          {step === 'issue' && (
            <Button type="button" variant="outline" onClick={() => void preview(recipient)} disabled={busy || !online}>
              {t('issue.previewAgain')}
            </Button>
          )}
          {!nothingOpen && (
            <Button type="submit" disabled={busy || !online || (step === 'choose' && !donations.isSuccess)}>
              {submitLabel}
            </Button>
          )}
        </div>
      </form>
    </Modal>
  );
}
