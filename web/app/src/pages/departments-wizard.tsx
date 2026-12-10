import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Plus, X } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Tooltip } from '@vereinos/ui/components/tooltip';
import { useDepartmentError } from '@/components/department-dialogs';
import { PageHeading } from '@/components/page-heading';
import { TextField } from '@/components/text-field';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import {
  createDepartment,
  createFeeType,
  DEPARTMENTS_PATH,
  saveDepartmentsWizard,
  type WizardState,
} from '@/lib/departments';
import { useApiError } from '@/lib/use-api-error';
import type { DepartmentsState } from './admin-departments';

const STEPS = 4;
const STEP_KEYS = ['ask', 'departments', 'feeTypes', 'summary'] as const;
const MAX_ROWS = 20;
const MAX_NAME = 64;

/** One department of the assistant; id and doneFees once the core has them. */
interface Entry {
  key: number;
  name: string;
  /** Fee types, separated by commas. */
  fees: string;
  id?: string;
  doneFees: string[];
}

const cardClass = 'flex flex-col items-start gap-3 rounded-large bg-surface-container-low p-4';

/** The fee types of an entry: split at commas, trimmed, each once. */
export function feeNames(fees: string): string[] {
  const out: string[] = [];
  for (const f of fees.split(',').map((s) => s.trim())) {
    if (f && !out.some((o) => o.toLocaleLowerCase() === f.toLocaleLowerCase())) out.push(f);
  }
  return out;
}

/**
 * Assistant "Set up departments": (1) does the club have departments,
 * (2) their names, with "Whole club" offered for a basic fee, (3) fee types
 * per department (can be skipped), (4) summary, then create. Every step
 * has "Later" (the start page of the administration keeps reminding) and
 * "Not now" (no reminder; the menu of the departments page starts it
 * again). If creating stops halfway, it says what exists already and
 * creates only the rest on the next try.
 */
export function DepartmentsWizardPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const onError = useApiError();
  const errorText = useDepartmentError();
  const [step, setStep] = useState(0);
  const [entries, setEntries] = useState<Entry[]>([{ key: 0, name: '', fees: '', doneFees: [] }]);
  const nextKey = useRef(1);
  const [errors, setErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const focusKey = useRef<number | null>(null);

  useEffect(() => {
    if (focusKey.current === null) return;
    document.querySelector<HTMLInputElement>(`[data-entry="${focusKey.current}"] input`)?.focus();
    focusKey.current = null;
  }, [entries]);

  const named = entries.filter((e) => e.name.trim() !== '');
  const wholeClub = t('departmentsWizard.departments.wholeClub');
  const hasWholeClub = entries.some((e) => e.name.trim().toLocaleLowerCase() === wholeClub.toLocaleLowerCase());

  function goTo(next: number) {
    setMessage('');
    setStep(next);
  }

  async function leave(state: WizardState) {
    if (busy) return;
    setBusy(true);
    setMessage('');
    try {
      await saveDepartmentsWizard(state);
      navigate(ADMIN_PATH);
    } catch (err) {
      if (onError(err) !== 'unauthenticated') setMessage(t('departmentsWizard.error'));
      setBusy(false);
    }
  }

  function addRow(name = '') {
    const key = nextKey.current++;
    focusKey.current = name ? null : key;
    setEntries((list) => {
      // An empty first row takes the suggestion instead of standing in front of it.
      if (name && list.length === 1 && list[0]!.name.trim() === '' && !list[0]!.id) return [{ ...list[0]!, name }];
      return [...list, { key, name, fees: '', doneFees: [] }];
    });
  }

  function removeRow(key: number) {
    const i = entries.findIndex((e) => e.key === key);
    setEntries((list) => list.filter((e) => e.key !== key));
    // The focus goes to the row that moves up, or the add button.
    focusKey.current = entries[i + 1]?.key ?? entries[i - 1]?.key ?? null;
  }

  function update(key: number, change: Partial<Entry>) {
    setEntries((list) => list.map((e) => (e.key === key ? { ...e, ...change } : e)));
    setErrors((errs) => ({ ...errs, [key]: '' }));
  }

  /** Names: at least one, each at most 64 characters, each once. */
  function checkNames(): boolean {
    const found: Record<number, string> = {};
    const seen = new Set<string>();
    for (const e of named) {
      const n = e.name.trim().toLocaleLowerCase();
      if (e.name.trim().length > MAX_NAME) found[e.key] = t('departments.errors.too_long');
      else if (seen.has(n)) found[e.key] = t('departmentsWizard.departments.twice');
      seen.add(n);
    }
    setErrors(found);
    if (named.length === 0) {
      setMessage(t('departmentsWizard.departments.none'));
      document.querySelector<HTMLInputElement>('[data-entry] input')?.focus();
      return false;
    }
    if (Object.keys(found).length > 0) {
      setMessage(t('departmentsWizard.checkFields'));
      document.querySelector<HTMLInputElement>('[data-entry] input[aria-invalid="true"]')?.focus();
      return false;
    }
    return true;
  }

  /** Creates what does not exist yet; stops at the first failure and says what exists. */
  async function create() {
    if (busy) return;
    setBusy(true);
    setMessage('');
    const list = named.map((e) => ({ ...e, doneFees: [...e.doneFees] }));
    let failed = false;
    let failure = '';
    let failedAt = '';
    for (const e of list) {
      try {
        if (!e.id) e.id = (await createDepartment({ name: e.name.trim(), parentId: null })).id;
        for (const fee of feeNames(e.fees)) {
          if (e.doneFees.includes(fee)) continue;
          await createFeeType(e.id, fee);
          e.doneFees.push(fee);
        }
      } catch (err) {
        failed = true;
        failure = errorText(err);
        failedAt = e.name.trim();
        break;
      }
    }
    setEntries(list);
    if (!failed) {
      try {
        await saveDepartmentsWizard('done');
      } catch {
        // The departments exist; the reminder ends with the next look at an empty club anyway.
      }
      const state: DepartmentsState = { notice: 'wizardDone' };
      navigate(DEPARTMENTS_PATH, { state });
      return;
    }
    setBusy(false);
    // Signed out: the guard takes over.
    if (!failure) return;
    const done = list
      .filter((e) => e.id)
      .map((e) => (e.doneFees.length > 0 ? t('departmentsWizard.summary.withFees', { name: e.name.trim(), fees: e.doneFees.join(', ') }) : e.name.trim()));
    setMessage(
      done.length > 0
        ? t('departmentsWizard.summary.partly', { done: done.join('; '), name: failedAt, reason: failure })
        : t('departmentsWizard.summary.failed', { name: failedAt, reason: failure }),
    );
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 1 && !checkNames()) return;
    if (step < STEPS - 1) goTo(step + 1);
    else void create();
  }

  const key = STEP_KEYS[step]!;
  return (
    <form noValidate onSubmit={submit} className="flex max-w-2xl flex-col gap-6">
      <header className="flex flex-col gap-2">
        <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
          {t('departmentsWizard.progress', { step: step + 1, total: STEPS })}
        </p>
        {/* A new heading per step takes the focus, so screen readers announce the step. */}
        <PageHeading key={key}>{t(`departmentsWizard.${key}.title`)}</PageHeading>
        <p className="text-body-large text-on-surface-variant">{t(`departmentsWizard.${key}.intro`)}</p>
      </header>

      {step === 1 && (
        <div className="flex flex-col gap-4">
          <ul className="flex flex-col gap-3">
            {entries.map((e, i) => (
              <li key={e.key} data-entry={e.key} className="flex items-start gap-2">
                <TextField
                  className="min-w-0 flex-1"
                  label={t('departmentsWizard.departments.label', { n: i + 1 })}
                  name={`department_${i + 1}`}
                  autoComplete="off"
                  spellCheck={false}
                  maxLength={MAX_NAME + 1}
                  readOnly={e.id !== undefined}
                  hint={e.id ? t('departmentsWizard.departments.exists') : undefined}
                  error={errors[e.key] || undefined}
                  value={e.name}
                  onChange={(ev) => update(e.key, { name: ev.target.value })}
                />
                {entries.length > 1 && !e.id && (
                  <Tooltip mode="label">
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="mt-6"
                      aria-label={t('departmentsWizard.departments.remove', { n: i + 1 })}
                      onClick={() => removeRow(e.key)}
                    >
                      <X aria-hidden="true" />
                    </Button>
                  </Tooltip>
                )}
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            {entries.length < MAX_ROWS && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => addRow()}>
                <Plus aria-hidden="true" />
                {t('departmentsWizard.departments.add')}
              </Button>
            )}
          </div>
          {!hasWholeClub && entries.length < MAX_ROWS && (
            <section aria-labelledby="wizard-whole-club" className={cardClass}>
              <h2 id="wizard-whole-club" className="text-title-medium">
                {t('departmentsWizard.departments.wholeClubTitle')}
              </h2>
              <p className="text-body-large">{t('departmentsWizard.departments.wholeClubText')}</p>
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => addRow(wholeClub)}>
                {t('departmentsWizard.departments.wholeClubAdd')}
              </Button>
            </section>
          )}
        </div>
      )}

      {step === 2 && (
        <div className="flex flex-col gap-4">
          {named.map((e) => (
            <TextField
              key={e.key}
              label={t('departmentsWizard.feeTypes.label', { name: e.name.trim() })}
              hint={t('departmentsWizard.feeTypes.hint')}
              name={`fee_types_${e.key}`}
              autoComplete="off"
              spellCheck={false}
              value={e.fees}
              onChange={(ev) => update(e.key, { fees: ev.target.value })}
            />
          ))}
        </div>
      )}

      {step === 3 && (
        <section aria-labelledby="wizard-summary" className={cardClass}>
          <h2 id="wizard-summary" className="text-title-medium">
            {t('departmentsWizard.summary.listTitle')}
          </h2>
          <ul className="flex list-disc flex-col gap-1 ps-6 text-body-large">
            {named.map((e) => {
              const fees = feeNames(e.fees);
              return (
                <li key={e.key} className="wrap-anywhere">
                  {fees.length > 0
                    ? t('departmentsWizard.summary.withFees', { name: e.name.trim(), fees: fees.join(', ') })
                    : t('departmentsWizard.summary.noFees', { name: e.name.trim() })}
                  {e.id && ` (${t('departmentsWizard.summary.exists')})`}
                </li>
              );
            })}
          </ul>
          <p className="text-body-medium text-on-surface-variant">{t('departmentsWizard.summary.hint')}</p>
        </section>
      )}

      <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:sr-only">
        {message}
      </div>
      <p aria-live="polite" className="text-body-medium text-on-surface-variant empty:hidden">
        {busy && step === 3 ? t('departmentsWizard.saving') : ''}
      </p>

      <div className="flex flex-col gap-3">
        <div className="flex max-w-full flex-wrap gap-2">
          {step > 0 && (
            <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => goTo(step - 1)}>
              {t('departmentsWizard.back')}
            </Button>
          )}
          <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
            {step === 0 ? t('departmentsWizard.ask.yes') : step === STEPS - 1 ? t('departmentsWizard.create') : t('departmentsWizard.next')}
          </Button>
          {step === 2 && (
            <Button
              type="button"
              variant="outline"
              className={wrapButtonClass}
              onClick={() => {
                setEntries((list) => list.map((e) => ({ ...e, fees: e.doneFees.join(', ') })));
                goTo(3);
              }}
            >
              {t('departmentsWizard.feeTypes.skip')}
            </Button>
          )}
        </div>
        <div className="flex max-w-full flex-wrap gap-2">
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void leave('later')}>
            {t('departmentsWizard.later')}
          </Button>
          <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void leave('dismissed')}>
            {t('departmentsWizard.notNow')}
          </Button>
        </div>
        <p className="text-body-small text-on-surface-variant">{t('departmentsWizard.skipHint')}</p>
      </div>
    </form>
  );
}
