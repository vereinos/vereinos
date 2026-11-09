import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  allowedKinds,
  checkDownload,
  defaultChoice,
  deleteWizard,
  downloadUrl,
  fileColumns,
  getWizard,
  KIND_SPECS,
  KINDS,
  ordered,
  saveWizard,
  SEPARATORS,
  STATUSES,
  STEPS,
  withKind,
  withRequiredColumns,
  type ExportChoice,
  type Format,
  type Kind,
} from '@/lib/club-export';
import { useGrants } from '@/lib/grants-context';
import { goTo } from '@/lib/reload';
import { useApiError } from '@/lib/use-api-error';

const STEP_KEYS = ['kind', 'columns', 'format'] as const;
const LAST_STEP = STEPS - 1;

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const legendClass = 'mb-1 text-title-small text-on-surface-variant';

type View = 'loading' | 'ready' | 'forbidden' | 'error';

/**
 * The export wizard (/verwaltung/export): 1. kind of data (member list,
 * roles, role assignments, club events; only those the account may
 * export), 2. columns
 * and, for members, the status filter, 3. format and download.
 * Every step has Back/Next, "Later" (stores the choice, the desk reminds)
 * and "Not now" (forgets it; Verwaltung → Export starts it again). The
 * download asks the core first and confirms the session if it must; a
 * cancelled confirmation leaves the wizard as it is. After the download
 * the stored choice is gone.
 */
export function AdminExportPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const onError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const grants = useGrants();
  // Without known rights every kind shows; the core checks each download.
  const kinds: readonly Kind[] = grants.state === 'ready' ? allowedKinds(grants.grants) : KINDS;
  const firstKind = kinds[0] ?? 'members';
  const [view, setView] = useState<View>('loading');
  const [attempt, setAttempt] = useState(0);
  const [choice, setChoice] = useState<ExportChoice>(() => defaultChoice(i18n.language));
  const [message, setMessage] = useState('');
  const [status, setStatus] = useState('');
  const [busy, setBusy] = useState(false);
  const [columnsError, setColumnsError] = useState(false);
  const columnsHint = useId();
  const columnsErrorId = useId();
  const busyRef = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    setView('loading');
    getWizard(controller.signal).then(
      (stored) => {
        if (controller.signal.aborted) return;
        // A stored kind the account may no longer export starts afresh.
        setChoice(stored && kinds.includes(stored.kind) ? stored : defaultChoice(i18n.language, firstKind));
        setView('ready');
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = onError(err);
        if (problem !== 'unauthenticated') setView(problem === 'forbidden' ? 'forbidden' : 'error');
      },
    );
    return () => controller.abort();
    // Only on opening and on retry, not on kinds: a later change of the
    // rights must not reset the choice.
  }, [attempt, onError]);

  const step = choice.step;
  const spec = KIND_SPECS[choice.kind];
  const vcard = choice.format === 'vcard';

  function update(next: Partial<ExportChoice>) {
    setChoice((c) => ({ ...c, ...next }));
    setStatus('');
  }

  function goToStep(next: number) {
    setMessage('');
    setStatus('');
    // Columns dropped in step 2 that iCalendar needs come back on the way to the format.
    setChoice((c) => ({ ...(next === LAST_STEP ? withRequiredColumns(c) : c), step: next }));
  }

  function chooseKind(kind: Kind) {
    setChoice((c) => withKind(c, kind));
    setColumnsError(false);
    setStatus('');
  }

  function chooseFormat(format: Format) {
    setChoice((c) => withRequiredColumns({ ...c, format }));
    setStatus('');
  }

  function toggle(column: string) {
    const columns = choice.columns.includes(column) ? choice.columns.filter((c) => c !== column) : [...choice.columns, column];
    update({ columns: ordered(choice.kind, columns) });
    if (columns.length > 0) setColumnsError(false);
  }

  /** Runs one action at a time; busy shows in the buttons. */
  async function run(action: () => Promise<void>) {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setMessage('');
    try {
      await action();
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }

  function failed(err: unknown) {
    if (err instanceof ReauthCancelled) return;
    if (onError(err) === 'unauthenticated') return;
    if (err instanceof ApiError && err.status === 403 && err.code === 'forbidden') setMessage(t(`clubExport.error.forbidden.${choice.kind}`));
    else if (err instanceof ApiError && err.status === 400) setMessage(t('clubExport.error.invalid'));
    else setMessage(t('clubExport.error.generic'));
  }

  const later = () =>
    run(async () => {
      try {
        await saveWizard(choice);
        navigate('/');
      } catch (err) {
        failed(err);
      }
    });

  const notNow = () =>
    run(async () => {
      try {
        await deleteWizard();
        navigate(ADMIN_PATH);
      } catch (err) {
        failed(err);
      }
    });

  const download = () =>
    run(async () => {
      try {
        await withReauth(() => checkDownload(choice, i18n.language));
      } catch (err) {
        failed(err);
        return;
      }
      goTo(downloadUrl(choice, i18n.language));
      setStatus(t('clubExport.started'));
      // Done: the reminder on the desk has no more reason. A failure only
      // leaves the reminder; it ends after 90 days anyway.
      deleteWizard().catch(() => {});
    });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 1 && choice.columns.length === 0) {
      setColumnsError(true);
      setMessage(t('clubExport.columns.required'));
      return;
    }
    if (step < LAST_STEP) goToStep(step + 1);
    else void download();
  }

  if (view === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('clubExport.loading')}
      </p>
    );
  }
  if (view === 'forbidden') return <Forbidden />;
  if (view === 'error') {
    return (
      <div className="flex flex-col items-start gap-4">
        <PageHeading>{t('clubExport.title')}</PageHeading>
        <p role="alert" className="text-body-large">
          {t('clubExport.loadError')}
        </p>
        <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('clubExport.retry')}
        </Button>
      </div>
    );
  }

  const key = STEP_KEYS[step]!;
  const formatName = t(`clubExport.format.${choice.format}.label`);
  const statusName = t(`clubExport.statusShort.${choice.status}`);
  const columnNames = new Intl.ListFormat(i18n.language, { type: 'conjunction' }).format(
    fileColumns(choice).map((c) => t(`clubExport.columnShort.${choice.kind}.${c}`)),
  );
  const summary = vcard
    ? t('clubExport.summaryVcard', { status: statusName, format: formatName })
    : spec.status
      ? t('clubExport.summary', { columns: columnNames, status: statusName, format: formatName })
      : t('clubExport.summaryNoStatus', { columns: columnNames, format: formatName });

  return (
    <>
      <form noValidate onSubmit={submit} className="flex max-w-3xl flex-col gap-6" data-export-wizard="">
        <header className="flex flex-col gap-2">
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
            {t('clubExport.progress', { step: step + 1, total: STEPS })}
          </p>
          {/* A new heading per step takes the focus, so screen readers announce the step. */}
          <PageHeading key={key}>{t(`clubExport.${key}.title`)}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t(`clubExport.${key}.intro`)}</p>
        </header>

        {step === 0 && (
          <fieldset className="flex flex-col">
            <legend className={legendClass}>{t('clubExport.kind.label')}</legend>
            {kinds.map((k) => (
              <label key={k} className={optionClass}>
                <input
                  type="radio"
                  name="vos-export-kind"
                  value={k}
                  checked={choice.kind === k}
                  onChange={() => chooseKind(k)}
                  className="size-5 shrink-0 accent-primary"
                />
                <span className="flex flex-col py-2">
                  <span>{t(`clubExport.kind.${k}`)}</span>
                  <span className="text-body-medium text-on-surface-variant">{t(`clubExport.kind.${k}Hint`)}</span>
                </span>
              </label>
            ))}
          </fieldset>
        )}

        {step === 1 && (
          <>
            <fieldset
              className="flex flex-col"
              aria-describedby={columnsError ? `${columnsHint} ${columnsErrorId}` : columnsHint}
            >
              <legend className={legendClass}>{t('clubExport.columns.label')}</legend>
              <p id={columnsHint} className="mb-2 text-body-medium text-on-surface-variant">
                {t(`clubExport.columns.hint.${choice.kind}`)}
              </p>
              {spec.columns.map((column) => (
                <label key={column} className={optionClass}>
                  <input
                    type="checkbox"
                    name="vos-export-column"
                    value={column}
                    checked={choice.columns.includes(column)}
                    onChange={() => toggle(column)}
                    className="size-5 shrink-0 accent-primary"
                  />
                  {t(`clubExport.column.${choice.kind}.${column}`)}
                </label>
              ))}
              {columnsError && (
                <p id={columnsErrorId} className="text-body-small text-error">
                  {t('clubExport.columns.required')}
                </p>
              )}
            </fieldset>
            {spec.status && (
              <fieldset className="flex flex-col">
                <legend className={legendClass}>{t('clubExport.status.label')}</legend>
                {STATUSES.map((s) => (
                  <label key={s} className={optionClass}>
                    <input
                      type="radio"
                      name="vos-export-status"
                      value={s}
                      checked={choice.status === s}
                      onChange={() => update({ status: s })}
                      className="size-5 shrink-0 accent-primary"
                    />
                    {t(`clubExport.status.${s}`)}
                  </label>
                ))}
              </fieldset>
            )}
          </>
        )}

        {step === 2 && (
          <>
            <fieldset className="flex flex-col">
              <legend className={legendClass}>{t('clubExport.format.label')}</legend>
              {spec.formats.map((f) => (
                <label key={f} className={optionClass}>
                  <input
                    type="radio"
                    name="vos-export-format"
                    value={f}
                    checked={choice.format === f}
                    onChange={() => chooseFormat(f)}
                    className="size-5 shrink-0 accent-primary"
                  />
                  <span className="flex flex-col py-2">
                    <span>{t(`clubExport.format.${f}.label`)}</span>
                    <span className="text-body-medium text-on-surface-variant">{t(`clubExport.format.${f}.hint`)}</span>
                  </span>
                </label>
              ))}
            </fieldset>
            {choice.format === 'csv' && (
              <fieldset className="flex flex-col">
                <legend className={legendClass}>{t('clubExport.sep.label')}</legend>
                {SEPARATORS.map((s) => (
                  <label key={s} className={optionClass}>
                    <input
                      type="radio"
                      name="vos-export-sep"
                      value={s}
                      checked={choice.sep === s}
                      onChange={() => update({ sep: s })}
                      className="size-5 shrink-0 accent-primary"
                    />
                    {t(s === ';' ? 'clubExport.sep.semicolon' : 'clubExport.sep.comma')}
                  </label>
                ))}
              </fieldset>
            )}
            <section
              aria-labelledby="export-summary-title"
              className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4"
            >
              <h2 id="export-summary-title" className="text-title-medium">
                {t('clubExport.summaryTitle')}
              </h2>
              <p className="text-body-large" data-export-summary="">
                {summary}
              </p>
              <p className="text-body-medium text-on-surface-variant">{t('clubExport.confirmHint')}</p>
            </section>
          </>
        )}

        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-export-message="">
          {message}
        </div>
        <p aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden">
          {status}
        </p>

        <div className="flex flex-col gap-3">
          <div className="flex max-w-full flex-wrap gap-2">
            {step > 0 && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => goToStep(step - 1)}>
                {t('clubExport.back')}
              </Button>
            )}
            <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
              {step === LAST_STEP && <Download aria-hidden="true" />}
              {step === LAST_STEP ? t('clubExport.download') : t('clubExport.next')}
            </Button>
          </div>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button
              type="button"
              variant="ghost"
              className={wrapButtonClass}
              aria-disabled={busy || undefined}
              onClick={() => void later()}
            >
              {t('clubExport.later')}
            </Button>
            <Button
              type="button"
              variant="ghost"
              className={wrapButtonClass}
              aria-disabled={busy || undefined}
              onClick={() => void notNow()}
            >
              {t('clubExport.notNow')}
            </Button>
          </div>
          <p className="text-body-small text-on-surface-variant">{t('clubExport.skipHint')}</p>
        </div>
      </form>
      {dialog}
    </>
  );
}
