import { useEffect, useId, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Sparkles, Upload } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import {
  canImport as previewAllowsImport,
  defaultChoice,
  deleteWizard,
  FIELDS,
  FILE_ACCEPT,
  fileProblem,
  getSuggestStatus,
  getWizard,
  hasRepeated,
  isWorkbook,
  missingFields,
  previewImport,
  REQUIRED,
  runImport,
  saveWizard,
  SEPARATORS,
  STEPS,
  SUGGEST_ERRORS,
  suggestMapping,
  type Change,
  type Field,
  type ImportChoice,
  type ImportResult,
  type Mapping,
  type Preview,
  type Separator,
  type SuggestStatus,
} from '@/lib/club-import';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

const STEP_KEYS = ['file', 'mapping', 'preview'] as const;
const LAST_STEP = STEPS - 1;

const optionClass =
  'flex min-h-12 cursor-pointer items-center gap-3 rounded-small px-3 text-body-large hover:bg-on-surface/8 has-focus-visible:outline-3 has-focus-visible:outline-solid has-focus-visible:outline-ring';
const legendClass = 'mb-1 text-title-small text-on-surface-variant';
const selectClass =
  'min-h-14 w-full rounded-extra-small border border-outline bg-transparent px-4 text-body-large text-on-surface focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-primary';
const scrollClass =
  'max-w-full overflow-x-auto rounded-medium border border-outline-variant focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring';
const cellClass = 'px-3 py-2 text-left align-top text-body-medium';

const SEP_KEYS: Record<Separator, string> = { '': 'auto', ';': 'semicolon', ',': 'comma', '\t': 'tab' };

/** Codes the preview names per row; anything else reads as "unknown". */
const ROW_CODES = [
  'required',
  'too_long',
  'invalid_chars',
  'invalid_date',
  'before_joined',
  'after_left',
  'retention_expired',
  'duplicate_in_file',
  'duplicate_member',
  'invalid_id',
  'cancel_leave',
  'already_left',
  'cell_too_long',
  'invalid_status',
  'status_conflict',
  'unknown_department',
  'ambiguous_department',
  'unknown_fee_type',
  'department_after_left',
  'ambiguous_member',
  'after_department_start',
];

/** Codes of a refused file with their own text. */
const FILE_CODES = [
  'too_large',
  'too_many_rows',
  'too_many_columns',
  'invalid_csv',
  'invalid_xlsx',
  'xlsx_too_large',
  'invalid_ods',
  'ods_too_large',
  'invalid_sheet',
  'empty_file',
  'header_too_long',
  'duplicate_header',
  'digest_mismatch',
  'invalid_rows',
  'last_admin',
];

/** Codes of a refused workbook that may concern only the sheet read. */
const SHEET_CODES = [
  'too_many_rows',
  'too_many_columns',
  'invalid_xlsx',
  'xlsx_too_large',
  'invalid_ods',
  'ods_too_large',
  'empty_file',
  'header_too_long',
  'duplicate_header',
];

type View = 'loading' | 'ready' | 'forbidden' | 'error';

/** The country of the provider in the language of the page; 'local' is the club's own network. */
function countryName(code: string, language: string, local: string): string {
  if (code === 'local') return local;
  try {
    return new Intl.DisplayNames([language], { type: 'region', fallback: 'code' }).of(code) ?? code;
  } catch {
    return code;
  }
}

/** The summary of a preview: rows, then only the counts that say something besides new and errors. */
function summaryText(t: TFunction, p: Preview): string {
  const parts = [
    p.unknownId > 0
      ? t('clubImport.preview.part.newUnknown', { count: p.new, unknown: p.unknownId })
      : t('clubImport.preview.part.new', { count: p.new }),
  ];
  if (p.updated > 0 || p.unchanged > 0) {
    parts.push(t('clubImport.preview.part.updated', { count: p.updated }), t('clubImport.preview.part.unchanged', { count: p.unchanged }));
  }
  if (p.existing > 0) parts.push(t('clubImport.preview.part.existing', { count: p.existing }));
  if (p.departments > 0) parts.push(t('clubImport.preview.part.departments', { count: p.departments }));
  parts.push(t('clubImport.preview.part.invalid', { count: p.invalid }));
  return t('clubImport.preview.summary', { count: p.rows, parts: parts.join(', ') });
}

/** The cells of a row up to its last filled one. */
function withoutTrailingEmpty(cells: string[]): string[] {
  let end = cells.length;
  while (end > 0 && cells[end - 1]!.trim() === '') end--;
  return cells.slice(0, end);
}

/**
 * The import wizard (/verwaltung/import): 1. a CSV file and its separator,
 *    or an XLSX or ODS file (no separator),
 * 2. the sheet of a workbook with more than one, a column per field
 *    (suggested by the core) with the first rows; with the AI set up, a
 *    button asks it for a suggestion that only prefills,
 * 3. the preview with every error; "Import" only without errors, after a
 * fresh confirmation. Every step has Back/Next, "Later" (stores step,
 * separator, sheet index and mapping; the file must be chosen again) and "Not now"
 * (forgets them). The file never leaves the browser except to the core,
 * which stores nothing of it.
 */
export function AdminImportPage() {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const onError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const [preview, setPreview] = useState<Preview | null>(null);
  const { withReauth, dialog } = useReauth(
    totp,
    preview ? t('clubImport.preview.confirmDetail', { created: preview.new, updated: preview.updated }) : undefined,
  );
  const [view, setView] = useState<View>('loading');
  const [attempt, setAttempt] = useState(0);
  const [choice, setChoice] = useState<ImportChoice>(defaultChoice);
  const [resumed, setResumed] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [fileError, setFileError] = useState('');
  const [mappingError, setMappingError] = useState('');
  const [result, setResult] = useState<ImportResult | null>(null);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const [aiStatus, setAiStatus] = useState<SuggestStatus | null>(null);
  // Settles once the status is known, so step 2 opens with the AI part in place.
  const aiStatusLoaded = useRef<Promise<void>>(Promise.resolve());
  // A neutral outcome of the AI, not an error.
  const [aiNote, setAiNote] = useState('');
  // Not part of the stored state: a person confirms it for each file.
  const [headerConfirmed, setHeaderConfirmed] = useState(false);
  const [aiFields, setAiFields] = useState<ReadonlySet<Field>>(new Set());
  const [suggesting, setSuggesting] = useState(false);
  const ids = {
    file: useId(),
    fileHint: useId(),
    fileError: useId(),
    mappingError: useId(),
    errors: useId(),
    changes: useId(),
    sample: useId(),
    sheet: useId(),
    sheetHint: useId(),
    ai: useId(),
    aiConfirmHint: useId(),
  };

  useEffect(() => {
    const controller = new AbortController();
    setView('loading');
    getWizard(controller.signal).then(
      (stored) => {
        if (controller.signal.aborted) return;
        // Without the file every stored state starts at the file again.
        if (stored) {
          setChoice({ ...stored, step: 0 });
          setResumed(true);
        }
        setView('ready');
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        const problem = onError(err);
        if (problem !== 'unauthenticated') setView(problem === 'forbidden' ? 'forbidden' : 'error');
      },
    );
    return () => controller.abort();
  }, [attempt, onError]);

  // Without the AI, or if its status cannot be read, the wizard works as before.
  useEffect(() => {
    const controller = new AbortController();
    aiStatusLoaded.current = getSuggestStatus(controller.signal).then(
      (st) => {
        if (!controller.signal.aborted) setAiStatus(st);
      },
      () => {
        if (!controller.signal.aborted) setAiStatus(null);
      },
    );
    return () => controller.abort();
  }, [attempt]);

  const step = choice.step;

  function goToStep(next: number) {
    setMessage('');
    setAiNote('');
    setChoice((c) => ({ ...c, step: next }));
  }

  /** Runs one action at a time; busy shows in the buttons. */
  async function run(action: () => Promise<void>) {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setMessage('');
    setAiNote('');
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
    if (!(err instanceof ApiError)) {
      setMessage(t('clubImport.error.generic'));
    } else if (err.status === 403 && err.code === 'forbidden') {
      // The preview passed with the same right: on import a leaving date was refused.
      setMessage(t(step === LAST_STEP ? 'clubImport.error.leaveForbidden' : 'clubImport.error.forbidden'));
    } else if (err.code === 'invalid_csv' && err.fields.line) {
      setMessage(t('clubImport.error.invalid_csvLine', { line: err.fields.line }));
    } else if (err.code === 'mapping_incomplete') {
      setMessage(t('clubImport.mapping.missing'));
    } else if (FILE_CODES.includes(err.code)) {
      setMessage(t(`clubImport.error.${err.code}`));
    } else if (err.status === 400) {
      setMessage(t('clubImport.error.invalid'));
    } else {
      setMessage(t('clubImport.error.generic'));
    }
  }

  function chooseFile(e: ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0] ?? null;
    setFile(f);
    setPreview(null);
    setHeaderConfirmed(false);
    setMessage('');
    const problem = f ? fileProblem(f) : undefined;
    setFileError(problem ? t(`clubImport.file.${problem}`) : '');
  }

  /** Step 1 → 2: the core reads the file; a stored mapping that does not fit gives way to the suggestion. */
  const readFile = () =>
    run(async () => {
      if (!file) {
        setFileError(t('clubImport.file.required'));
        return;
      }
      const problem = fileProblem(file);
      if (problem) {
        setFileError(t(`clubImport.file.${problem}`));
        return;
      }
      const stored = Object.keys(choice.mapping).length > 0 ? choice.mapping : null;
      try {
        let p: Preview;
        try {
          p = await previewImport(file, choice.sep, choice.sheet, stored);
        } catch (err) {
          if (!(err instanceof ApiError)) throw err;
          if (choice.sheet > 0 && err.code === 'invalid_sheet') {
            // A stored sheet the new file does not have: its first sheet with the suggestion.
            p = await previewImport(file, choice.sep, 0, null);
          } else if (stored && err.status === 400 && err.code === 'invalid') {
            p = await previewImport(file, choice.sep, choice.sheet, null);
          } else {
            throw err;
          }
        }
        await aiStatusLoaded.current;
        setPreview(p);
        setMappingError('');
        setAiFields(new Set());
        setChoice((c) => ({ ...c, step: 1, sheet: p.sheet, mapping: p.mapping }));
      } catch (err) {
        failed(err);
        // Without a preview there is no sheet choice; name the ways around a broken sheet.
        if (isWorkbook(file) && err instanceof ApiError && SHEET_CODES.includes(err.code)) {
          setMessage((m) => `${m} ${t('clubImport.sheet.readFailed')}`);
        }
      }
    });

  /** Another sheet: its header needs a new suggestion, and the AI a new confirmation of it. */
  const chooseSheet = (sheet: number) =>
    run(async () => {
      if (!file || sheet === choice.sheet) return;
      try {
        const p = await previewImport(file, choice.sep, sheet, null);
        setPreview(p);
        setMappingError('');
        setAiFields(new Set());
        setHeaderConfirmed(false);
        setChoice((c) => ({ ...c, sheet: p.sheet, mapping: p.mapping }));
      } catch (err) {
        failed(err);
      }
    });

  /** Step 2 → 3: the preview with the chosen mapping. */
  const check = () =>
    run(async () => {
      if (!file) return;
      if (missingFields(choice.mapping).length > 0 || hasRepeated(choice.mapping)) {
        const text = t(hasRepeated(choice.mapping) ? 'clubImport.mapping.repeated' : 'clubImport.mapping.missing');
        setMappingError(text);
        setMessage(text);
        return;
      }
      try {
        const p = await previewImport(file, choice.sep, choice.sheet, choice.mapping);
        setPreview(p);
        goToStep(2);
      } catch (err) {
        failed(err);
      }
    });

  const doImport = () =>
    run(async () => {
      if (!file || !preview) return;
      try {
        const r = await withReauth(() => runImport(file, choice.sep, choice.sheet, choice.mapping, preview.digest));
        setResult(r);
      } catch (err) {
        failed(err);
        // The file or the register changed: show what holds now.
        if (err instanceof ApiError && (err.code === 'digest_mismatch' || err.code === 'invalid_rows')) {
          try {
            setPreview(await previewImport(file, choice.sep, choice.sheet, choice.mapping));
          } catch {
            // The message above stays.
          }
        }
      }
    });

  /** The AI suggestion fills only the fields it names and marks them until they are changed. */
  const suggest = () =>
    run(async () => {
      if (!file || !preview) return;
      setSuggesting(true);
      try {
        const m = await suggestMapping(file, choice.sep, choice.sheet, headerConfirmed, preview.header.filter((h) => h !== ''));
        const fields = FIELDS.filter((f) => m[f]);
        setMappingError('');
        setChoice((c) => ({ ...c, mapping: { ...c.mapping, ...m } }));
        setAiFields(new Set(fields));
        if (fields.length === 0) setAiNote(t('clubImport.ai.nothing'));
      } catch (err) {
        if (err instanceof ApiError && (SUGGEST_ERRORS as readonly string[]).includes(err.code)) {
          setMessage(t(`clubImport.ai.error.${err.code}`));
        } else {
          failed(err);
        }
      } finally {
        setSuggesting(false);
      }
    });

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

  function setColumn(field: Field, header: string) {
    setMappingError('');
    setMessage('');
    setAiFields((s) => {
      if (!s.has(field)) return s;
      const next = new Set(s);
      next.delete(field);
      return next;
    });
    setChoice((c) => {
      const mapping: Mapping = { ...c.mapping };
      if (header) mapping[field] = header;
      else delete mapping[field];
      return { ...c, mapping };
    });
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 0) void readFile();
    else if (step === 1) void check();
    else if (preview && previewAllowsImport(preview)) void doImport();
  }

  if (view === 'loading') {
    return (
      <p role="status" className="text-body-large">
        {t('clubImport.loading')}
      </p>
    );
  }
  if (view === 'forbidden') return <Forbidden />;
  if (view === 'error') {
    return (
      <div className="flex flex-col items-start gap-4">
        <PageHeading>{t('clubImport.title')}</PageHeading>
        <p role="alert" className="text-body-large">
          {t('clubImport.loadError')}
        </p>
        <Button className={wrapButtonClass} onClick={() => setAttempt((n) => n + 1)}>
          {t('clubImport.retry')}
        </Button>
      </div>
    );
  }

  if (result) {
    return (
      <div className="flex max-w-3xl flex-col items-start gap-4" data-import-result="">
        <PageHeading>{t('clubImport.done.title')}</PageHeading>
        <p role="status" className="text-body-large">
          {t('clubImport.done.created', { count: result.created })}
          {result.updated > 0 && ` ${t('clubImport.done.updated', { count: result.updated })}`}
          {result.skipped > 0 && ` ${t('clubImport.done.skipped', { count: result.skipped })}`}
          {result.departments > 0 && ` ${t('clubImport.done.departments', { count: result.departments })}`}
        </p>
        <Link to={MEMBERS_PATH} className={cn(buttonVariants(), wrapButtonClass)}>
          {t('clubImport.done.toMembers')}
        </Link>
      </div>
    );
  }

  const key = STEP_KEYS[step]!;
  const canImport = preview !== null && previewAllowsImport(preview);
  const headers = preview?.header.filter((h) => h !== '') ?? [];

  return (
    <>
      <form noValidate onSubmit={submit} className="flex max-w-3xl flex-col gap-6" data-import-wizard="">
        <header className="flex flex-col gap-2">
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
            {t('clubImport.progress', { step: step + 1, total: STEPS })}
          </p>
          {/* A new heading per step takes the focus, so screen readers announce the step. */}
          <PageHeading key={key}>{t(`clubImport.${key}.title`)}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t(`clubImport.${key}.intro`)}</p>
        </header>

        {step === 0 && (
          <>
            {resumed && !file && <p className="text-body-large">{t('clubImport.file.again')}</p>}
            <p className="text-body-medium text-on-surface-variant">{t('clubImport.file.erased')}</p>
            <div className="flex flex-col gap-2">
              <label htmlFor={ids.file} className="text-title-small text-on-surface-variant">
                {t('clubImport.file.label')}
              </label>
              <input
                id={ids.file}
                type="file"
                name="vos-import-file"
                accept={FILE_ACCEPT}
                onChange={chooseFile}
                aria-describedby={fileError ? `${ids.fileHint} ${ids.fileError}` : ids.fileHint}
                aria-invalid={fileError ? true : undefined}
                className="min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary"
              />
              <p id={ids.fileHint} className="text-body-medium text-on-surface-variant">
                {t('clubImport.file.hint')}
              </p>
              {/* Always rendered: a live region inserted together with its text is often not announced. */}
              <p role="status" className="text-body-large wrap-anywhere empty:hidden" data-import-file="">
                {file && !fileError ? t('clubImport.file.chosen', { name: file.name }) : ''}
              </p>
              {fileError && (
                <p id={ids.fileError} className="text-body-small text-error">
                  {fileError}
                </p>
              )}
            </div>
            {!(file && isWorkbook(file)) && (
              <fieldset className="flex flex-col">
                <legend className={legendClass}>{t('clubImport.sep.label')}</legend>
                {SEPARATORS.map((s) => (
                  <label key={SEP_KEYS[s]} className={optionClass}>
                    <input
                      type="radio"
                      name="vos-import-sep"
                      value={SEP_KEYS[s]}
                      checked={choice.sep === s}
                      onChange={() => {
                        setPreview(null);
                        setChoice((c) => ({ ...c, sep: s }));
                      }}
                      className="size-5 shrink-0 accent-primary"
                    />
                    {t(`clubImport.sep.${SEP_KEYS[s]}`)}
                  </label>
                ))}
              </fieldset>
            )}
          </>
        )}

        {step === 1 && preview && (
          <>
            {preview.sheets.length > 1 && (
              <div className="flex flex-col gap-1">
                <label htmlFor={ids.sheet} className="text-body-large">
                  {t('clubImport.sheet.label')}
                </label>
                <select
                  id={ids.sheet}
                  name="vos-import-sheet"
                  value={choice.sheet}
                  onChange={(e) => void chooseSheet(Number(e.target.value))}
                  aria-describedby={ids.sheetHint}
                  aria-disabled={busy || undefined}
                  className={selectClass}
                  data-import-sheet=""
                >
                  {preview.sheets.map((name, i) => (
                    <option key={i} value={i}>
                      {name || t('clubImport.sheet.unnamed', { number: i + 1 })}
                    </option>
                  ))}
                </select>
                <p id={ids.sheetHint} className="text-body-small text-on-surface-variant">
                  {t('clubImport.sheet.hint')}
                </p>
              </div>
            )}
            {aiStatus?.available && (
              <section aria-labelledby={ids.ai} className="flex flex-col gap-3 rounded-large bg-surface-container-low p-4" data-import-ai="">
                <h2 id={ids.ai} className="text-title-medium">
                  {t('clubImport.ai.title')}
                </h2>
                <p className="text-body-medium text-on-surface-variant" data-import-ai-recipient="">
                  {t('clubImport.ai.hint', {
                    recipient: aiStatus.recipient || aiStatus.host,
                    host: aiStatus.host,
                    country: countryName(aiStatus.country, i18n.language, t('clubImport.ai.localNetwork')),
                  })}
                  {aiStatus.thirdCountry && ` ${t('clubImport.ai.thirdCountry')}`}
                </p>
                <div className="flex flex-col gap-1">
                  <label className={optionClass}>
                    <input
                      type="checkbox"
                      name="vos-import-header-confirmed"
                      checked={headerConfirmed}
                      onChange={(e) => setHeaderConfirmed(e.target.checked)}
                      aria-describedby={ids.aiConfirmHint}
                      className="size-5 shrink-0 accent-primary"
                    />
                    {t('clubImport.ai.headerConfirmed')}
                  </label>
                  <p id={ids.aiConfirmHint} className="text-body-medium text-on-surface-variant">
                    {t('clubImport.ai.headerConfirmedHint')}
                  </p>
                </div>
                <div className="flex max-w-full flex-wrap gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    className={wrapButtonClass}
                    aria-disabled={busy || undefined}
                    aria-busy={suggesting || undefined}
                    onClick={() => void suggest()}
                  >
                    <Sparkles aria-hidden="true" />
                    {suggesting ? t('clubImport.ai.suggesting') : t('clubImport.ai.suggest')}
                  </Button>
                </div>
                <p aria-live="polite" aria-atomic="true" className="text-body-medium text-on-surface-variant empty:hidden" data-import-ai-note="">
                  {aiNote}
                </p>
                <HelpLink href={helpHref('ki', 'import')}>{t('clubImport.ai.help')}</HelpLink>
              </section>
            )}
            <div className="flex flex-col gap-4">
              {FIELDS.map((field) => {
                const required = REQUIRED.includes(field);
                const id = `vos-import-map-${field}`;
                const byAI = aiFields.has(field);
                return (
                  <div key={field} className="flex flex-col gap-1">
                    <label htmlFor={id} className="text-body-large">
                      {t(`clubImport.field.${field}`)}
                      {required && <span className="text-on-surface-variant"> ({t('clubImport.mapping.required')})</span>}
                    </label>
                    <select
                      id={id}
                      name={id}
                      value={choice.mapping[field] ?? ''}
                      onChange={(e) => setColumn(field, e.target.value)}
                      aria-describedby={[(field === 'id' || field === 'department') && `${id}-hint`, byAI && `${id}-ai`].filter(Boolean).join(' ') || undefined}
                      aria-required={required || undefined}
                      aria-invalid={(mappingError && required && !choice.mapping[field]) || undefined}
                      className={selectClass}
                    >
                      <option value="">{t('clubImport.mapping.none')}</option>
                      {headers.map((h) => (
                        <option key={h} value={h}>
                          {h}
                        </option>
                      ))}
                    </select>
                    {field === 'id' && (
                      <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
                        {t('clubImport.mapping.idHint')}
                      </p>
                    )}
                    {field === 'department' && (
                      <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
                        {t('clubImport.mapping.departmentHint')}
                      </p>
                    )}
                    {byAI && (
                      <p id={`${id}-ai`} className="flex items-center gap-1 text-body-small text-on-surface-variant" data-import-ai-suggested="">
                        <Sparkles aria-hidden="true" className="size-4 shrink-0" />
                        {t('clubImport.ai.suggested')}
                      </p>
                    )}
                  </div>
                );
              })}
              <p className="text-body-medium text-on-surface-variant">{t('clubImport.mapping.dates')}</p>
              {mappingError && (
                <p id={ids.mappingError} className="text-body-small text-error">
                  {mappingError}
                </p>
              )}
            </div>
            <section aria-labelledby={ids.sample} className="flex flex-col gap-2">
              <h2 id={ids.sample} className="text-title-medium">
                {t('clubImport.mapping.sampleTitle')}
              </h2>
              {preview.sample.length === 0 ? (
                <p className="text-body-large">{t('clubImport.mapping.sampleEmpty')}</p>
              ) : (
                <div className={scrollClass} tabIndex={0} role="region" aria-labelledby={ids.sample}>
                  <table className="min-w-full border-collapse" data-import-sample="">
                    <thead className="bg-surface-container-low">
                      <tr>
                        {preview.header.map((h, i) => (
                          <th key={i} scope="col" className={cn(cellClass, 'text-title-small whitespace-nowrap')}>
                            {h}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {preview.sample.map((row, r) => (
                        <tr key={r} className="border-t border-outline-variant">
                          {preview.header.map((_, i) => (
                            <td key={i} className={cn(cellClass, 'whitespace-nowrap')}>
                              {row[i] ?? ''}
                            </td>
                          ))}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          </>
        )}

        {step === 2 && preview && (
          <>
            <section className="flex flex-col gap-2 rounded-large bg-surface-container-low p-4">
              <p className="text-body-large" data-import-summary="">
                {summaryText(t, preview)}
              </p>
              {preview.existing > 0 && <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.existingHint')}</p>}
              {preview.unknownId > 0 && (
                <p className="text-body-medium text-on-surface-variant" data-import-unknown-id="">
                  {t('clubImport.preview.unknownIdHint')}
                </p>
              )}
              {preview.invalid === 0 && preview.new === 0 && preview.updated === 0 && preview.departments === 0 && (
                <p className="text-body-large">{t('clubImport.preview.nothing')}</p>
              )}
              {canImport && <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.confirmHint')}</p>}
            </section>
            {preview.changes.length > 0 && <ChangeTable changes={preview.changes} truncated={preview.changesTruncated} id={ids.changes} />}
            {preview.errors.length > 0 && (
              <section aria-labelledby={ids.errors} className="flex flex-col gap-2">
                <h2 id={ids.errors} className="text-title-medium">
                  {t('clubImport.preview.errorsTitle')}
                </h2>
                <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.errorsIntro')}</p>
                <div className={scrollClass} tabIndex={0} role="region" aria-labelledby={ids.errors}>
                  <table className="min-w-full border-collapse" data-import-errors="">
                    <thead className="bg-surface-container-low">
                      <tr>
                        <th scope="col" className={cn(cellClass, 'text-title-small')}>
                          {t('clubImport.preview.line')}
                        </th>
                        <th scope="col" className={cn(cellClass, 'text-title-small')}>
                          {t('clubImport.preview.field')}
                        </th>
                        <th scope="col" className={cn(cellClass, 'text-title-small')}>
                          {t('clubImport.preview.problem')}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {preview.errors.map((e, i) => (
                        <tr key={i} className="border-t border-outline-variant">
                          <td className={cellClass}>{e.line}</td>
                          <td className={cellClass}>{t(`clubImport.fieldShort.${FIELDS.includes(e.field as Field) ? e.field : 'row'}`)}</td>
                          <td className={cn(cellClass, 'min-w-48')}>
                            <span className="block">{t(`clubImport.code.${ROW_CODES.includes(e.code) ? e.code : 'unknown'}`)}</span>
                            <span className="block text-on-surface-variant wrap-anywhere">{withoutTrailingEmpty(e.cells).join(' · ')}</span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
                {preview.errorsTruncated && <p className="text-body-medium">{t('clubImport.preview.truncated')}</p>}
              </section>
            )}
          </>
        )}

        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-import-message="">
          {message}
        </div>

        <div className="flex flex-col gap-3">
          <div className="flex max-w-full flex-wrap gap-2">
            {step > 0 && (
              <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => goToStep(step - 1)}>
                {t('clubImport.back')}
              </Button>
            )}
            {step < LAST_STEP && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                {t('clubImport.next')}
              </Button>
            )}
            {step === LAST_STEP && canImport && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                <Upload aria-hidden="true" />
                {t('clubImport.import')}
              </Button>
            )}
            {step === LAST_STEP && !canImport && (
              <Button
                type="button"
                className={wrapButtonClass}
                onClick={() => {
                  setFile(null);
                  setPreview(null);
                  goToStep(0);
                }}
              >
                {t('clubImport.otherFile')}
              </Button>
            )}
          </div>
          <div className="flex max-w-full flex-wrap gap-2">
            <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void later()}>
              {t('clubImport.later')}
            </Button>
            <Button type="button" variant="ghost" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void notNow()}>
              {t('clubImport.notNow')}
            </Button>
          </div>
          <p className="text-body-small text-on-surface-variant">{t('clubImport.skipHint')}</p>
        </div>
      </form>
      {dialog}
    </>
  );
}

/** The fields recognized members would change: row, field, value before and after. */
function ChangeTable({ changes, truncated, id }: { changes: Change[]; truncated: boolean; id: string }) {
  const { t } = useTranslation();
  const field = (f: string) => t(`clubImport.fieldShort.${FIELDS.includes(f as Field) ? f : 'row'}`);
  const value = (v: string) => (v === '' ? <span className="text-on-surface-variant">{t('clubImport.preview.empty')}</span> : v);
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2">
      <h2 id={id} className="text-title-medium">
        {t('clubImport.preview.changesTitle')}
      </h2>
      <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.changesIntro')}</p>
      <div className={scrollClass} tabIndex={0} role="region" aria-labelledby={id}>
        <table className="min-w-full border-collapse" data-import-changes="">
          <thead className="bg-surface-container-low">
            <tr>
              <th scope="col" className={cn(cellClass, 'text-title-small')}>
                {t('clubImport.preview.line')}
              </th>
              <th scope="col" className={cn(cellClass, 'text-title-small')}>
                {t('clubImport.preview.field')}
              </th>
              <th scope="col" className={cn(cellClass, 'text-title-small')}>
                {t('clubImport.preview.old')}
              </th>
              <th scope="col" className={cn(cellClass, 'text-title-small')}>
                {t('clubImport.preview.new')}
              </th>
            </tr>
          </thead>
          <tbody>
            {changes.map((c, i) => (
              <tr key={i} className="border-t border-outline-variant">
                <td className={cellClass}>{c.line}</td>
                <td className={cellClass}>{field(c.field)}</td>
                <td className={cn(cellClass, 'wrap-anywhere')}>{value(c.old)}</td>
                <td className={cn(cellClass, 'wrap-anywhere')}>{value(c.new)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {truncated && <p className="text-body-medium">{t('clubImport.preview.changesTruncated')}</p>}
    </section>
  );
}
