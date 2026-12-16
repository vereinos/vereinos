import { useQueryClient } from '@tanstack/react-query';
import { ChevronDown, ChevronRight } from 'lucide-react';
import { type FormEvent, useEffect, useId, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { keys, useMe } from '@/api/hooks';
import { Field } from '@/components/field';
import { LockNote, useIssueLock } from '@/components/issue-lock';
import { PageHeader } from '@/components/page';
import { PrintError } from '@/components/print-dialog';
import { ChangeError, NoAccessPage } from '@/components/states';
import { focusFirstError } from '@/components/yes-no';
import { api, ApiError } from '@/lib/api';
import { errorKey } from '@/lib/errors';
import { addressOf, type AddressFields, EMPTY_ADDRESS, LIMITS } from '@/lib/limits';
import { formatCents } from '@/lib/money';
import { useNamedDonors } from '@/lib/named-donors';
import { useOnline } from '@/lib/online';
import { blocks } from '@/lib/receipts';
import { usePermissions } from '@/lib/rights';
import { type Address, MAX_PRINT, MAX_RUN_CALLS, type RunIssued, type RunNote, type RunPreview, type RunResult } from '@/types';
import { donationYears } from './donations';

/** The year-end run of a year (spenden.bestaetigen): preview, issue, result. */
export function RunPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const today = useMe().data?.today ?? '';
  const [params, setParams] = useSearchParams();
  const years = donationYears(today);
  const asked = Number(params.get('year'));
  const year = years.includes(asked) ? asked : years[1]!;
  if (!may.confirm) return <NoAccessPage text={t('run.noAccess')} />;
  return <RunFlow key={year} year={year} years={years} onYear={(y) => setParams(new URLSearchParams({ year: String(y) }), { replace: true })} />;
}

type Step = 'preview' | 'issue' | 'running' | 'result';

/** What the parts of a run gave together. */
export interface RunTotals {
  issued: RunIssued[];
  /** Code by donor: a donor skipped by one part and issued by a later one is not skipped. */
  skipped: Map<string, string>;
  warnings: RunNote[];
  remaining: number;
  stopped?: string;
}

const NO_TOTALS: RunTotals = { issued: [], skipped: new Map(), warnings: [], remaining: 0 };

/** Adds one part of a run to what the parts before gave. */
export function addPart(acc: RunTotals, part: RunResult): RunTotals {
  const ids = new Set(acc.issued.map((r) => r.id));
  const issued = [...acc.issued, ...part.issued.filter((r) => !ids.has(r.id))].sort((a, b) => a.number.localeCompare(b.number));
  const skipped = new Map(acc.skipped);
  for (const s of part.skipped) skipped.set(s.donor_id, s.code);
  for (const r of issued) skipped.delete(r.donor_id);
  const seen = new Set(acc.warnings.map((w) => `${w.donor_id} ${w.code}`));
  const warnings = [...acc.warnings, ...part.warnings.filter((w) => !seen.has(`${w.donor_id} ${w.code}`))];
  return { issued, skipped, warnings, remaining: part.remaining, stopped: part.stopped };
}

const ADDRESS_FIELDS: (keyof AddressFields)[] = ['street', 'postcode', 'city', 'country'];

// The addresses typed by hand live in the state of this component only:
// never in the query cache, storage or the URL; leaving the page drops them.
function RunFlow({ year, years, onYear }: { year: number; years: number[]; onYear: (y: number) => void }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const online = useOnline();
  const qc = useQueryClient();
  const id = useId();
  const lock = useIssueLock();
  const { byId } = useNamedDonors();
  const heading = useRef<HTMLHeadingElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const alive = useRef(true);
  const halt = useRef(false);
  const running = useRef(false);
  const [step, setStep] = useState<Step>('preview');
  const [preview, setPreview] = useState<RunPreview | null>(null);
  const [fields, setFields] = useState<Record<string, AddressFields>>({});
  const [problems, setProblems] = useState<Record<string, Partial<Record<keyof AddressFields, string>>>>({});
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const [manual, setManual] = useState<Record<string, Address>>({});
  const [liability, setLiability] = useState(false);
  const [checked, setChecked] = useState(false);
  const [boxMissing, setBoxMissing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [call, setCall] = useState(0);
  const [halting, setHalting] = useState(false);
  const [totals, setTotals] = useState<RunTotals>(NO_TOTALS);
  const [printed, setPrinted] = useState<ReadonlySet<number>>(new Set());
  const [printError, setPrintError] = useState<unknown>(null);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  // After every change of step the focus goes to the heading of the step.
  const moved = useRef(false);
  useEffect(() => {
    if (!moved.current) {
      moved.current = true;
      return;
    }
    heading.current?.focus();
  }, [step]);

  const external = (donorId: string) => byId.get(donorId)?.donor.kind === 'external';
  const nameOf = (donorId: string) => preview?.missing.find((m) => m.donor_id === donorId)?.name ?? byId.get(donorId)?.name ?? t('donors.member');
  const reason = (code: string) => t(errorKey(new ApiError(409, code), 'issue'));

  const reset = () => {
    setStep('preview');
    setPreview(null);
    setFields({});
    setProblems({});
    setExpanded(new Set());
    setManual({});
    setLiability(false);
    setChecked(false);
    setBoxMissing(false);
    setError(null);
    setTotals(NO_TOTALS);
    setPrinted(new Set());
    setPrintError(null);
  };

  const loadPreview = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const p = await api.runPreview(year);
      if (!alive.current) return;
      setPreview(p);
      setFields({});
      setProblems({});
      setExpanded(new Set());
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };

  const toIssue = () => {
    if (!preview) return;
    const bad: Record<string, Partial<Record<keyof AddressFields, string>>> = {};
    const hand: Record<string, Address> = {};
    for (const m of preview.missing) {
      if (external(m.donor_id)) continue;
      const { address, problems: p } = addressOf(fields[m.donor_id] ?? EMPTY_ADDRESS);
      if (Object.keys(p).length > 0) bad[m.donor_id] = p;
      else if (address) hand[m.donor_id] = address;
    }
    setProblems(bad);
    if (Object.keys(bad).length > 0) {
      setExpanded(new Set([...expanded, ...Object.keys(bad)]));
      focusFirstError(formRef.current);
      return;
    }
    setManual(hand);
    setStep('issue');
  };

  const runParts = async () => {
    if (running.current) return;
    running.current = true;
    halt.current = false;
    setHalting(false);
    setError(null);
    setStep('running');
    let acc: RunTotals = { ...totals, stopped: undefined };
    for (let n = 1; n <= MAX_RUN_CALLS; n++) {
      setCall(n);
      let part: RunResult;
      try {
        part = await api.run(year, manual);
      } catch (e) {
        if (!alive.current) return;
        setError(e);
        break;
      }
      if (!alive.current) return;
      acc = addPart(acc, part);
      setTotals(acc);
      if (part.stopped || part.remaining === 0 || halt.current) break;
    }
    running.current = false;
    await Promise.all([qc.invalidateQueries({ queryKey: keys.receipts }), qc.invalidateQueries({ queryKey: keys.donations })]);
    if (alive.current) setStep('result');
  };

  const issue = () => {
    if (!liability || !checked) {
      setBoxMissing(true);
      focusFirstError(formRef.current);
      return;
    }
    void runParts();
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (step === 'preview') {
      if (preview && preview.donors > 0) toIssue();
      else void loadPreview();
    } else if (step === 'issue') issue();
  };

  const print = async (index: number, ids: string[]) => {
    setPrintError(null);
    try {
      await openPrintout(() => api.printReceipts(ids));
      setPrinted((p) => new Set([...p, index]));
    } catch (e) {
      setPrintError(e);
    }
  };

  const setField = (donorId: string, k: keyof AddressFields, v: string) => {
    setFields({ ...fields, [donorId]: { ...(fields[donorId] ?? EMPTY_ADDRESS), [k]: v } });
    setProblems({ ...problems, [donorId]: { ...problems[donorId], [k]: undefined } });
  };

  const stepLine = step === 'preview' ? t('run.step1') : step === 'result' ? t('run.step3') : t('run.step2');
  const counts = (values: string[], key: string) =>
    [...values.reduce((m, v) => m.set(v, (m.get(v) ?? 0) + 1), new Map<string, number>())].map(([v, count]) => (
      <li key={`${key}-${v}`}>{t('run.readyKind', { count, what: t(`${key}.${v}`) })}</li>
    ));
  const issueLocked = lock !== null;
  const lockId = `${id}-lock`;
  const filled = Object.keys(manual).length;
  const skippedNow = preview ? preview.skipped.length + preview.missing.length - filled : 0;

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={t('run.title')}
        crumbs={[{ label: t('receipts.title'), to: '/receipts' }, { label: t('run.title') }]}
        subtitle={t('run.intro')}
        help="/hilfe/spenden-bestaetigungen#jahreslauf"
      />
      {lock && <LockNote id={lockId} lock={lock} />}
      <form ref={formRef} noValidate onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t('run.year')} className="max-w-48">
          <Select value={String(year)} disabled={step !== 'preview'} onChange={(e) => onYear(Number(e.target.value))}>
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </Select>
        </Field>
        <h2 ref={heading} tabIndex={-1} className="text-title-large outline-none">
          {stepLine}
        </h2>

        {step === 'preview' && !preview && <p className="text-body-medium text-on-surface-variant">{t('run.previewText')}</p>}

        {step === 'preview' && preview && (
          <>
            <dl className="text-body-large grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
              <dt className="text-on-surface-variant">{t('run.donors')}</dt>
              <dd className="tabular-nums">{preview.donors}</dd>
              <dt className="text-on-surface-variant">{t('run.donations')}</dt>
              <dd className="tabular-nums">{preview.donations}</dd>
              <dt className="text-on-surface-variant">{t('run.total')}</dt>
              <dd className="tabular-nums">{formatCents(preview.total_cents, lang)}</dd>
            </dl>
            {preview.donors === 0 ? (
              <p className="text-body-medium text-on-surface-variant">{t('run.nothing', { year })}</p>
            ) : (
              <>
                <section aria-labelledby={`${id}-ready`} className="flex flex-col gap-1">
                  <h3 id={`${id}-ready`} className="text-title-medium">
                    {t('run.ready')} ({preview.ready.length})
                  </h3>
                  {preview.ready.length === 0 ? (
                    <p className="text-body-medium text-on-surface-variant">{t('run.readyNone')}</p>
                  ) : (
                    <ul className="text-body-medium list-inside list-disc">
                      {counts(
                        preview.ready.map((r) => r.kind),
                        'receiptKind',
                      )}
                      {counts(
                        preview.ready.map((r) => r.address_source),
                        'addressSource',
                      )}
                    </ul>
                  )}
                </section>
                {preview.missing.length > 0 && (
                  <section aria-labelledby={`${id}-missing`} className="flex flex-col gap-2">
                    <h3 id={`${id}-missing`} className="text-title-medium">
                      {t('run.missing')} ({preview.missing.length})
                    </h3>
                    <p className="text-body-medium text-on-surface-variant">{t('run.missingText')}</p>
                    <ul className="flex flex-col gap-2">
                      {preview.missing.map((m) => {
                        const ext = external(m.donor_id);
                        const open = expanded.has(m.donor_id);
                        const f = fields[m.donor_id] ?? EMPTY_ADDRESS;
                        const isFilled = [f.street, f.postcode, f.city].some((v) => v.trim() !== '');
                        const err = (k: keyof AddressFields) => {
                          const p = problems[m.donor_id]?.[k];
                          return p ? t(p) : undefined;
                        };
                        return (
                          <li key={m.donor_id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-3">
                            {ext ? (
                              <>
                                <span className="text-body-large break-words">{m.name}</span>
                                <p className="text-body-medium text-on-surface-variant">
                                  {t('run.missingExternal')}{' '}
                                  <Link to={`/donor?id=${encodeURIComponent(m.donor_id)}`} className="text-primary font-medium underline underline-offset-4">
                                    {t('run.toDonor', { name: m.name })}
                                  </Link>
                                </p>
                              </>
                            ) : (
                              <>
                                <Button
                                  type="button"
                                  variant="ghost"
                                  className="h-auto min-h-12 justify-start whitespace-normal text-start"
                                  aria-expanded={open}
                                  aria-controls={`${id}-form-${m.donor_id}`}
                                  onClick={() => {
                                    const next = new Set(expanded);
                                    if (open) next.delete(m.donor_id);
                                    else next.add(m.donor_id);
                                    setExpanded(next);
                                  }}
                                >
                                  {open ? <ChevronDown aria-hidden="true" /> : <ChevronRight aria-hidden="true" />}
                                  <span className="break-words">{m.name}</span>
                                  <span className="text-on-surface-variant">– {isFilled ? t('run.missingFilled') : t('run.missingEmpty')}</span>
                                </Button>
                                <fieldset id={`${id}-form-${m.donor_id}`} hidden={!open} className="flex flex-col gap-3">
                                  <legend className="sr-only">{m.name}</legend>
                                  {ADDRESS_FIELDS.map((k) => (
                                    <Field key={k} label={t(`donors.form.${k}`)} hint={k === 'country' ? t('donors.form.countryHint') : undefined} error={err(k)}>
                                      <Input
                                        value={f[k]}
                                        onChange={(e) => setField(m.donor_id, k, e.target.value)}
                                        autoComplete="off"
                                        maxLength={k === 'country' ? 2 : k === 'postcode' ? LIMITS.postcode : LIMITS.addressPart}
                                        className={k === 'country' ? 'max-w-24' : undefined}
                                      />
                                    </Field>
                                  ))}
                                </fieldset>
                              </>
                            )}
                          </li>
                        );
                      })}
                    </ul>
                  </section>
                )}
                {preview.skipped.length > 0 && (
                  <section aria-labelledby={`${id}-skipped`} className="flex flex-col gap-1">
                    <h3 id={`${id}-skipped`} className="text-title-medium">
                      {t('run.skipped')} ({preview.skipped.length})
                    </h3>
                    <ul className="text-body-medium list-inside list-disc">
                      {preview.skipped.map((s) => (
                        <li key={s.donor_id}>{t('run.skippedItem', { name: nameOf(s.donor_id), reason: reason(s.code) })}</li>
                      ))}
                    </ul>
                  </section>
                )}
              </>
            )}
          </>
        )}

        {step === 'issue' && preview && (
          <div className="flex flex-col gap-2">
            <p className="text-body-large">{t('run.summary', { count: preview.ready.length + filled, manual: filled, skipped: skippedNow })}</p>
            <p className="text-body-medium text-on-surface-variant">{t('run.issueText')}</p>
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

        <div role="status" aria-live="polite" className="text-body-large">
          {step === 'running' && t('run.running', { call, max: MAX_RUN_CALLS, count: totals.issued.length })}
          {step === 'result' && t('run.issued', { count: totals.issued.length })}
        </div>

        {step === 'result' && (
          <ResultView
            totals={totals}
            nameOf={nameOf}
            reason={reason}
            printed={printed}
            onPrint={(i, ids) => void print(i, ids)}
            onContinue={() => void runParts()}
            continuable={online && !issueLocked}
            failed={error !== null}
          />
        )}
        {step === 'result' && <PrintError error={printError} context="receipt" />}

        <ChangeError error={error} context="issue" />

        <div className="flex flex-wrap items-center gap-2">
          {step === 'preview' && (
            <Button type="submit" disabled={busy || !online || issueLocked} aria-describedby={issueLocked ? lockId : undefined}>
              {preview && preview.donors > 0 ? t('run.next') : t('run.preview')}
            </Button>
          )}
          {step === 'preview' && preview && (
            <Button type="button" variant="outline" onClick={() => void loadPreview()} disabled={busy || !online || issueLocked}>
              {t('run.preview')}
            </Button>
          )}
          {step === 'issue' && (
            <>
              <Button type="submit" disabled={!online || issueLocked} aria-describedby={issueLocked ? lockId : undefined}>
                {t('run.submit')}
              </Button>
              <Button type="button" variant="outline" onClick={() => setStep('preview')}>
                {t('run.back')}
              </Button>
            </>
          )}
          {(step === 'issue' || (step === 'preview' && preview)) && (
            <Button type="button" variant="ghost" onClick={reset}>
              {t('action.cancel')}
            </Button>
          )}
          {step === 'running' && (
            <Button
              type="button"
              variant="outline"
              disabled={halting}
              onClick={() => {
                halt.current = true;
                setHalting(true);
              }}
            >
              {t('run.stop')}
            </Button>
          )}
          {step === 'result' && (
            <Button asChild variant="outline">
              <Link to="/receipts">{t('run.toReceipts')}</Link>
            </Button>
          )}
        </div>
      </form>
    </section>
  );
}

/** The result: what was issued, the blocks to print, who was skipped and why, and a way to go on. */
function ResultView({
  totals,
  nameOf,
  reason,
  printed,
  onPrint,
  onContinue,
  continuable,
  failed,
}: {
  totals: RunTotals;
  nameOf: (donorId: string) => string;
  reason: (code: string) => string;
  printed: ReadonlySet<number>;
  onPrint: (index: number, ids: string[]) => void;
  onContinue: () => void;
  continuable: boolean;
  failed: boolean;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const parts = useMemo(() => blocks(totals.issued, MAX_PRINT), [totals.issued]);
  const hints = totals.warnings.filter((w) => i18n.exists(`hint.${w.code}`));
  const unfinished = totals.stopped !== undefined || totals.remaining > 0;
  return (
    <div className="flex flex-col gap-4">
      {(unfinished || failed) && (
        <div className="bg-surface-container-low border-outline-variant flex flex-col items-start gap-2 rounded-medium border p-4">
          {unfinished && (
            <p className="text-body-large">
              {totals.stopped ? t('run.stopped', { reason: reason(totals.stopped) }) : t('run.halted', { remaining: totals.remaining })}
            </p>
          )}
          <Button type="button" onClick={onContinue} disabled={!continuable}>
            {t('run.continue')}
          </Button>
        </div>
      )}
      {parts.length > 0 && (
        <section aria-labelledby={`${id}-print`} className="flex flex-col gap-2">
          <h3 id={`${id}-print`} className="text-title-medium">
            {t('receipts.print')}
          </h3>
          <p className="text-body-medium text-on-surface-variant">{t('run.printText')}</p>
          <ul className="flex flex-col gap-2">
            {parts.map((b, i) => (
              <li key={b[0]!.id} className="flex flex-wrap items-center gap-2">
                <Button type="button" variant="outline" onClick={() => onPrint(i, b.map((r) => r.id))}>
                  {t('run.printBlock', { from: b[0]!.number, to: b[b.length - 1]!.number, count: b.length })}
                </Button>
                {printed.has(i) && <Badge variant="secondary">{t('run.printed')}</Badge>}
              </li>
            ))}
          </ul>
        </section>
      )}
      {totals.skipped.size > 0 && (
        <section aria-labelledby={`${id}-skipped`} className="flex flex-col gap-1">
          <h3 id={`${id}-skipped`} className="text-title-medium">
            {t('run.skipped')} ({totals.skipped.size})
          </h3>
          <ul className="text-body-medium list-inside list-disc">
            {[...totals.skipped].map(([donor, code]) => (
              <li key={donor}>{t('run.skippedItem', { name: nameOf(donor), reason: reason(code) })}</li>
            ))}
          </ul>
        </section>
      )}
      {hints.length > 0 && (
        <section aria-labelledby={`${id}-hints`} className="flex flex-col gap-1">
          <h3 id={`${id}-hints`} className="text-title-medium">
            {t('run.hints')}
          </h3>
          <ul className="text-body-medium list-inside list-disc">
            {hints.map((w) => (
              <li key={`${w.donor_id} ${w.code}`}>{t('run.skippedItem', { name: nameOf(w.donor_id), reason: t(`hint.${w.code}`) })}</li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
