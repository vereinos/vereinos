import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Download, ShieldAlert } from 'lucide-react';
import { Alert } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Forbidden } from '@/components/forbidden';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  canImportFormat,
  checkDownload,
  contactColumns,
  contactsChoice,
  defaultChoice,
  deleteWizard,
  downloadUrl,
  fileColumns,
  getKinds,
  getWizard,
  localName,
  ordered,
  parseChoice,
  purposeColumns,
  purposeOf,
  PURPOSES,
  saveWizard,
  SEPARATORS,
  STATUSES,
  STEPS,
  withKind,
  withRequiredColumns,
  type ExportChoice,
  type Format,
  type KindSpec,
  type Purpose,
} from '@/lib/club-export';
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
 * roles, role assignments, club events, then the kinds of modules; only
 * those the core lists for the account), 2. columns and, for members, the
 * status filter, 3. format and download. Module kinds take their names
 * from the manifest and mark the columns with personal data.
 * Every step has Back/Next, "Later" (stores the choice, the desk reminds)
 * and "Not now" (forgets it; Verwaltung → Export starts it again). The
 * download asks the core first and confirms the session if it must; a
 * cancelled confirmation leaves the wizard as it is. After the download
 * the stored choice is gone. ?auswahl=kontaktdaten (EXPORT_CONTACTS_PATH,
 * from the import) starts with the columns an import needs to add contact
 * data.
 */
export function AdminExportPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const forContacts = params.get('auswahl') === 'kontaktdaten';
  const onError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const { withReauth, dialog } = useReauth(totp);
  const [kinds, setKinds] = useState<KindSpec[]>([]);
  const [view, setView] = useState<View>('loading');
  const [attempt, setAttempt] = useState(0);
  const [choice, setChoice] = useState<ExportChoice>(() => defaultChoice(i18n.language));
  const [message, setMessage] = useState('');
  const [status, setStatus] = useState('');
  const [busy, setBusy] = useState(false);
  const [columnsError, setColumnsError] = useState(false);
  // "Own choice" holds although its columns are still those of another purpose.
  const [ownColumns, setOwnColumns] = useState(false);
  const columnsHint = useId();
  const columnsErrorId = useId();
  const busyRef = useRef(false);

  useEffect(() => {
    const controller = new AbortController();
    setView('loading');
    Promise.all([getKinds(controller.signal), getWizard(controller.signal)]).then(
      ([listed, stored]) => {
        if (controller.signal.aborted) return;
        if (listed.length === 0) {
          setView('forbidden');
          return;
        }
        setKinds(listed);
        // A stored kind the account may no longer export, or whose module is gone, starts afresh.
        const members = forContacts ? listed.find((k) => k.key === 'members') : undefined;
        setChoice(
          members ? contactsChoice(i18n.language, members) : (parseChoice(stored, listed) ?? defaultChoice(i18n.language, listed[0])),
        );
        setView('ready');
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = onError(err);
        if (problem !== 'unauthenticated') setView(problem === 'forbidden' ? 'forbidden' : 'error');
      },
    );
    return () => controller.abort();
    // Only on opening and on retry: a change of the language must not
    // reset the choice.
  }, [attempt, onError]);

  const step = choice.step;
  const spec = kinds.find((k) => k.key === choice.kind) ?? kinds[0];
  const vcard = choice.format === 'vcard';
  const lang = i18n.language;

  const kindName = (k: KindSpec) => (k.module ? localName(k.module.kindName, lang, k.key) : t(`clubExport.kind.${k.key}`));
  const kindHint = (k: KindSpec) =>
    k.module
      ? t('clubExport.kind.moduleHint', { module: localName(k.module.name, lang, k.module.id) })
      : t(`clubExport.kind.${k.key}Hint`);
  const columnName = (k: KindSpec, c: string) =>
    k.module ? localName(k.module.columnNames[c], lang, c) : t(`clubExport.column.${k.key}.${c}`);
  const columnShort = (k: KindSpec, c: string) =>
    k.module ? localName(k.module.columnNames[c], lang, c) : t(`clubExport.columnShort.${k.key}.${c}`);

  function update(next: Partial<ExportChoice>) {
    setChoice((c) => ({ ...c, ...next }));
    setStatus('');
  }

  function goToStep(next: number) {
    setMessage('');
    setStatus('');
    // Columns dropped in step 2 that iCalendar needs come back on the way to the format.
    setChoice((c) => ({ ...(next === LAST_STEP && spec ? withRequiredColumns(c, spec) : c), step: next }));
  }

  function chooseKind(k: KindSpec) {
    setChoice((c) => withKind(c, k));
    setOwnColumns(false);
    setColumnsError(false);
    setStatus('');
  }

  function chooseFormat(format: Format) {
    if (!spec) return;
    setChoice((c) => withRequiredColumns({ ...c, format }, spec));
    setStatus('');
  }

  function toggle(column: string) {
    if (!spec) return;
    const columns = choice.columns.includes(column) ? choice.columns.filter((c) => c !== column) : [...choice.columns, column];
    update({ columns: ordered(spec, columns) });
    if (columns.length > 0) setColumnsError(false);
  }

  function choosePurpose(purpose: Purpose) {
    if (!spec) return;
    setOwnColumns(purpose === 'own');
    const columns = purposeColumns(purpose, spec, choice.columns);
    update({ columns });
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
    if (err instanceof ApiError && err.status === 403 && err.code === 'forbidden') {
      setMessage(spec?.module ? t('clubExport.error.forbidden.module') : t(`clubExport.error.forbidden.${choice.kind}`));
    } else if (err instanceof ApiError && err.status === 502 && err.code === 'module_unavailable') {
      setMessage(t('clubExport.error.moduleUnavailable'));
    } else if (err instanceof ApiError && err.status === 400) setMessage(t('clubExport.error.invalid'));
    else setMessage(t('clubExport.error.generic'));
  }

  const later = () =>
    run(async () => {
      try {
        await saveWizard(choice, spec!);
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
      if (!spec) return;
      try {
        await withReauth(() => checkDownload(choice, spec, lang));
      } catch (err) {
        failed(err);
        return;
      }
      goTo(downloadUrl(choice, spec, lang));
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

  if (!spec) return <Forbidden />;

  const key = STEP_KEYS[step]!;
  const formatName = t(`clubExport.format.${choice.format}.label`);
  // The memberships filter by their own status: effective today, ended, all.
  const statusKeys = choice.kind === 'department_memberships' ? 'clubExport.membershipStatus' : 'clubExport.status';
  const statusName = t(`${statusKeys}Short.${choice.status}`);
  const list = new Intl.ListFormat(lang, { type: 'conjunction' });
  const columnNames = list.format(fileColumns(choice, spec).map((c) => columnShort(spec, c)));
  const personal = spec.module?.personal ?? [];
  const personalChosen = ordered(spec, choice.columns).filter((c) => personal.includes(c));
  const personalHint =
    personalChosen.length > 0
      ? t('clubExport.columns.personalHint', {
          count: personalChosen.length,
          columns: list.format(personalChosen.map((c) => t('clubExport.columns.quoted', { name: columnName(spec, c) }))),
        })
      : '';
  const contacts = contactColumns(choice, spec);
  const purpose = choice.kind === 'members' ? (ownColumns ? 'own' : purposeOf(choice.columns, spec)) : null;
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
              <label key={k.key} className={optionClass}>
                <input
                  type="radio"
                  name="vos-export-kind"
                  value={k.key}
                  checked={choice.kind === k.key}
                  onChange={() => chooseKind(k)}
                  className="size-5 shrink-0 accent-primary"
                />
                <span className="flex min-w-0 flex-col py-2 break-words">
                  <span>{kindName(k)}</span>
                  <span className="text-body-medium text-on-surface-variant">{kindHint(k)}</span>
                </span>
              </label>
            ))}
          </fieldset>
        )}

        {step === 1 && (
          <>
            {purpose && (
              <fieldset className="flex flex-col" data-export-purpose="">
                <legend className={legendClass}>{t('clubExport.purpose.label')}</legend>
                {PURPOSES.map((p) => (
                  <label key={p} className={optionClass}>
                    <input
                      type="radio"
                      name="vos-export-purpose"
                      value={p}
                      checked={purpose === p}
                      onChange={() => choosePurpose(p)}
                      className="size-5 shrink-0 accent-primary"
                    />
                    <span className="flex min-w-0 flex-col py-2 break-words">
                      <span>{t(`clubExport.purpose.${p}.label`)}</span>
                      <span className="text-body-medium text-on-surface-variant">{t(`clubExport.purpose.${p}.hint`)}</span>
                    </span>
                  </label>
                ))}
              </fieldset>
            )}
            <fieldset
              className="flex flex-col"
              aria-describedby={columnsError ? `${columnsHint} ${columnsErrorId}` : columnsHint}
            >
              <legend className={legendClass}>{t('clubExport.columns.label')}</legend>
              <p id={columnsHint} className="mb-2 text-body-medium text-on-surface-variant">
                {spec.module
                  ? t('clubExport.columns.hint.module', { module: localName(spec.module.name, lang, spec.module.id) })
                  : t(`clubExport.columns.hint.${choice.kind}`)}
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
                  <span className="flex min-w-0 flex-wrap items-baseline gap-x-2 break-words">
                    <span>{columnName(spec, column)}</span>
                    {personal.includes(column) && (
                      <span className="text-body-medium text-on-surface-variant" data-export-personal="">
                        {t('clubExport.columns.personal')}
                      </span>
                    )}
                  </span>
                </label>
              ))}
              {columnsError && (
                <p id={columnsErrorId} className="text-body-small text-error">
                  {t('clubExport.columns.required')}
                </p>
              )}
            </fieldset>
            {personal.length > 0 && (
              <p
                aria-live="polite"
                aria-atomic="true"
                className="text-body-medium text-on-surface-variant empty:hidden"
                data-export-personal-hint=""
              >
                {personalHint}
              </p>
            )}
            {spec.status && (
              <fieldset className="flex flex-col">
                <legend className={legendClass}>{t(`${statusKeys}.label`)}</legend>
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
                    {t(`${statusKeys}.${s}`)}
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
            <p aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden" data-export-no-import="">
              {purpose === 'import' && !canImportFormat(choice.format) && t('clubExport.purpose.noImport', { format: formatName })}
            </p>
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
            {contacts.length > 0 && (
              <Alert role="note" data-export-contacts="">
                <ShieldAlert aria-hidden="true" />
                <p>{t('clubExport.contacts', { columns: list.format(contacts.map((c) => columnShort(spec, c))) })}</p>
              </Alert>
            )}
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
