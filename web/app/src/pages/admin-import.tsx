import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { Sparkles, Upload } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { FileStep } from '@/components/club-import/file-step';
import { MappingStep } from '@/components/club-import/mapping-step';
import { ConfirmNames, confirmNamesId, ContactRows, ContactRowsLink, ContactSteps, PreviewStep } from '@/components/club-import/preview-step';
import { questionId, QuestionsStep } from '@/components/club-import/questions-step';
import { optionClass } from '@/components/club-import/styles';
import { Forbidden } from '@/components/forbidden';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import {
  answersCanHelp,
  canImport as previewAllowsImport,
  defaultChoice,
  deleteWizard,
  enableAnswered,
  FIELDS,
  fileProblem,
  getSuggestStatus,
  getWizard,
  hasRepeated,
  isContactField,
  isEnableRefused,
  isWorkbook,
  missingFields,
  mixedGroups,
  noAnswers,
  openLines,
  previewImport,
  questionsOf,
  REQUIRED,
  runImport,
  saveWizard,
  STEP_MAPPING,
  STEP_PREVIEW,
  STEP_QUESTIONS,
  STEPS,
  SUGGEST_ERRORS,
  suggestMapping,
  unanswered,
  type Answers,
  type Field,
  type ImportChoice,
  type ImportResult,
  type Mapping,
  type Preview,
  type QuestionKey,
  type SuggestStatus,
} from '@/lib/club-import';
import { grantsHave, useGrants } from '@/lib/grants-context';
import { helpHref } from '@/lib/help';
import { MEMBERS_PATH } from '@/lib/members';
import { useApiError } from '@/lib/use-api-error';

const STEP_KEYS = ['file', 'mapping', 'questions', 'preview'] as const;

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
  'names_unconfirmed',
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

/**
 * The import wizard of the member list (pages/import.tsx): 1. a CSV file and its separator,
 *    or an XLSX or ODS file (no separator),
 * 2. the sheet of a workbook with more than one, a column per field
 *    (suggested by the core) with the first rows; with the AI set up, a
 *    button asks it for a suggestion that only prefills,
 * 3. the questions the file leaves open, only if there are any; those an
 *    answer raises appear in the same step; details are turned on with the
 *    import, not before,
 * 4. the preview with every error; "Import" only without errors, after a
 * fresh confirmation. Every step has Back/Next, "Later" (stores step,
 * separator, sheet index and mapping; the file must be chosen again and
 * the questions answered again) and "Not now"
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
  const ids = { ai: useId(), aiConfirmHint: useId(), contacts: useId() };
  const grants = useGrants();
  const [enableRefused, setEnableRefused] = useState(false);
  const canEnable = !enableRefused && (grants.state === 'error' || grantsHave(grants, RIGHT_CLUB_WRITE));
  // Not part of the stored state: they belong to the rows of this file.
  const [answers, setAnswers] = useState<Answers>(noAnswers);
  // Of this preview only: a new one has to be confirmed again.
  const [confirmedPreview, setConfirmedPreview] = useState<Preview | null>(null);
  const namesConfirmed = preview !== null && confirmedPreview === preview;
  // A new object per attempt, so every one moves the focus.
  const [confirmMissing, setConfirmMissing] = useState<object | null>(null);
  // The common date the preview was made with.
  const [previewDate, setPreviewDate] = useState('');
  const [missing, setMissing] = useState<QuestionKey[]>([]);
  const [questionsNote, setQuestionsNote] = useState('');
  // A new object each time, so the same question can take the focus again.
  const [focusOn, setFocusOn] = useState<{ key: QuestionKey } | null>(null);

  useEffect(() => {
    if (focusOn) document.getElementById(questionId(focusOn.key))?.focus();
  }, [focusOn]);

  // After the render, so a screen reader finds the error at the checkbox.
  useEffect(() => {
    if (confirmMissing) document.getElementById(confirmNamesId)?.focus();
  }, [confirmMissing]);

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
    setQuestionsNote('');
    setMissing([]);
    setChoice((c) => ({ ...c, step: next }));
  }

  /** Another file, sheet or mapping: the answers no longer fit. */
  function forgetAnswers() {
    setAnswers(noAnswers());
    setPreviewDate('');
  }

  function showPreview(p: Preview, a: Answers) {
    setPreview(p);
    setPreviewDate(a.joinedOn);
    setConfirmMissing(null);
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
      setMessage(t(step === STEP_PREVIEW ? 'clubImport.error.leaveForbidden' : 'clubImport.error.forbidden'));
    } else if (err.code === 'invalid_csv' && err.fields.line) {
      setMessage(t('clubImport.error.invalid_csvLine', { line: err.fields.line }));
    } else if (err.code === 'mapping_incomplete') {
      setMessage(t('clubImport.mapping.missing'));
    } else if (FILE_CODES.includes(err.code)) {
      setMessage(t(`clubImport.error.${err.code}`));
    } else if (err.status === 400 && err.fields.options) {
      // The core refuses all of them; the answers to single rows are the ones that can stop fitting.
      setAnswers((a) => ({ ...a, rows: {} }));
      setMessage(t('clubImport.error.options'));
    } else if (err.status === 400) {
      setMessage(t('clubImport.error.invalid'));
    } else {
      setMessage(t('clubImport.error.generic'));
    }
  }

  function chooseFile(f: File | null) {
    setFile(f);
    setPreview(null);
    forgetAnswers();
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
        setChoice((c) => ({ ...c, step: STEP_MAPPING, sheet: p.sheet, mapping: p.mapping }));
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
        forgetAnswers();
        setMappingError('');
        setAiFields(new Set());
        setHeaderConfirmed(false);
        setChoice((c) => ({ ...c, sheet: p.sheet, mapping: p.mapping }));
      } catch (err) {
        failed(err);
      }
    });

  /** Step 2 → 3, or 4 without questions: the preview with the chosen mapping. */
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
        const p = await previewImport(file, choice.sep, choice.sheet, choice.mapping, answers);
        showPreview(p, answers);
        goToStep(questionsOf(p).length > 0 ? STEP_QUESTIONS : STEP_PREVIEW);
      } catch (err) {
        if (isEnableRefused(err)) refuseEnable();
        else failed(err);
      }
    });

  /** Step 3 → 4: applies the answers; questions they raise come first. */
  const answer = () =>
    run(async () => {
      if (!file || !preview) return;
      setQuestionsNote('');
      const open = unanswered(preview, answers, canEnable);
      setMissing(open);
      if (open.length > 0) {
        setMessage(t('clubImport.questions.missing.message'));
        setFocusOn({ key: open[0]! });
        return;
      }
      try {
        const p = await previewImport(file, choice.sep, choice.sheet, choice.mapping, answers);
        const stale = answers.joinedOn !== previewDate;
        const asked = questionsOf(preview);
        // Another common date makes other rows of a mixed group duplicates.
        const mixed = stale ? mixedGroups(preview) : new Set<number>();
        const seen = preview.duplicates.filter((d) => !mixed.has(d.group)).map((d) => d.line);
        const fresh = questionsOf(p).filter((k) =>
          k === 'duplicates'
            ? openLines(p).some((line) => !seen.includes(line))
            : !asked.includes(k) || (k === 'enable' && canEnable && !enableAnswered(p, answers)),
        );
        showPreview(p, answers);
        if (fresh.length > 0) {
          setQuestionsNote(t('clubImport.questions.more', { count: fresh.length }));
          setFocusOn({ key: fresh[0]! });
        } else {
          goToStep(STEP_PREVIEW);
        }
      } catch (err) {
        if (isEnableRefused(err)) refuseEnable();
        else failed(err);
      }
    });

  /** The right to turn on details is gone: the question says so and the wizard goes on without them. */
  function refuseEnable() {
    setEnableRefused(true);
    setAnswers((a) => ({ ...a, enable: null }));
    goToStep(STEP_QUESTIONS);
    setQuestionsNote(t('clubImport.questions.enable.refused'));
    setFocusOn({ key: 'enable' });
  }

  const doImport = () =>
    run(async () => {
      if (!file || !preview) return;
      if (preview.confirmNames > 0 && !namesConfirmed) {
        setConfirmMissing({});
        return;
      }
      try {
        const r = await withReauth(() =>
          runImport(file, choice.sep, choice.sheet, choice.mapping, answers, preview.digest, preview.confirmNames),
        );
        setResult(r);
      } catch (err) {
        if (isEnableRefused(err)) {
          refuseEnable();
          return;
        }
        failed(err);
        // The file or the register changed: show what holds now.
        if (err instanceof ApiError && ['digest_mismatch', 'invalid_rows', 'names_unconfirmed'].includes(err.code)) {
          try {
            showPreview(await previewImport(file, choice.sep, choice.sheet, choice.mapping, answers), answers);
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
        forgetAnswers();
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
    forgetAnswers();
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
    else if (step === STEP_MAPPING) void check();
    else if (step === STEP_QUESTIONS) void answer();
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
        {preview && preview.withoutContacts > 0 && (
          <section
            aria-labelledby={ids.contacts}
            className="flex w-full flex-col gap-2 rounded-large bg-surface-container-high p-4"
            data-import-done-contacts=""
          >
            <h2 id={ids.contacts} className="text-title-medium">
              {t('clubImport.done.contactsTitle')}
            </h2>
            <p className="text-body-medium">{t('clubImport.done.contacts', { count: preview.withoutContacts })}</p>
            <p className="text-body-medium">{t('clubImport.done.contactsHow')}</p>
            <ContactSteps preview={preview} link />
            <ContactRowsLink preview={preview} />
          </section>
        )}
        <Link to={MEMBERS_PATH} className={cn(buttonVariants(), wrapButtonClass)}>
          {t('clubImport.done.toMembers')}
        </Link>
        {preview && <ContactRows preview={preview} />}
      </div>
    );
  }

  const key = STEP_KEYS[step]!;
  const canImport = preview !== null && previewAllowsImport(preview);
  // Another answer solves errors here; a new file would drop them all.
  const backHelps = preview !== null && preview.invalid > 0 && answersCanHelp(preview, answers);
  const worthAnotherFile =
    preview !== null &&
    (preview.nameWarnings.length > 0 || preview.checkPhones.length > 0 || preview.numberHint || preview.combinedAddress > 0);
  const asked = step > STEP_MAPPING && preview !== null && questionsOf(preview).length > 0;
  // Without questions there is one step less.
  const total = asked || step === STEP_QUESTIONS ? STEPS : STEPS - 1;
  const fieldLabel = (f: Field) => t(isContactField(f) ? `memberFields.label.${f}` : `clubImport.field.${f}`);

  return (
    <>
      <form noValidate onSubmit={submit} className="flex max-w-3xl flex-col gap-6" data-import-wizard="">
        <header className="flex flex-col gap-2">
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant">
            {t('clubImport.progress', { step: Math.min(step + 1, total), total })}
          </p>
          {/* A new heading per step takes the focus, so screen readers announce the step. */}
          <PageHeading key={key}>{t(`clubImport.${key}.title`)}</PageHeading>
          <p className="text-body-large text-on-surface-variant">{t(`clubImport.${key}.intro`)}</p>
        </header>

        {step === 0 && (
          <FileStep
            file={file}
            error={fileError}
            again={resumed && !file}
            sep={choice.sep}
            notice={t('clubImport.file.erased')}
            hint={t('clubImport.file.hint')}
            onFile={chooseFile}
            onSep={(sep) => {
              setPreview(null);
              forgetAnswers();
              setChoice((c) => ({ ...c, sep }));
            }}
          />
        )}

        {step === STEP_MAPPING && preview && (
          <MappingStep
            fields={FIELDS}
            required={REQUIRED}
            hints={{
              joined_on: t('clubImport.mapping.joinedOnHint'),
              department: t('clubImport.mapping.departmentHint'),
              id: t('clubImport.mapping.idHint'),
            }}
            label={fieldLabel}
            preview={preview}
            note={t('clubImport.mapping.dates')}
            mapping={choice.mapping}
            suggested={aiFields}
            error={mappingError}
            busy={busy}
            onColumn={setColumn}
            onSheet={(sheet) => void chooseSheet(sheet)}
          >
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
          </MappingStep>
        )}

        {step === STEP_QUESTIONS && preview && (
          <QuestionsStep
            preview={preview}
            answers={answers}
            missing={missing}
            canEnable={canEnable}
            onChange={(next) => {
              setAnswers(next);
              setMessage('');
              setMissing((m) => m.filter((k) => unanswered(preview, next, canEnable).includes(k)));
            }}
          />
        )}

        {step === STEP_PREVIEW && preview && <PreviewStep preview={preview} canEnable={canEnable} backHelps={backHelps} />}

        {step === STEP_QUESTIONS && (
          <p aria-live="polite" aria-atomic="true" className="text-body-medium empty:hidden" data-import-questions-note="">
            {questionsNote}
          </p>
        )}
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-import-message="">
          {message}
        </div>

        <HelpLink href={helpHref('import')}>{t('clubImport.help')}</HelpLink>

        <div className="flex flex-col gap-3">
          {step === STEP_PREVIEW && canImport && preview.confirmNames > 0 && (
            <ConfirmNames
              count={preview.confirmNames}
              checked={namesConfirmed}
              missing={confirmMissing !== null}
              onChange={(checked) => {
                setConfirmedPreview(checked ? preview : null);
                setConfirmMissing(null);
              }}
            />
          )}
          <div className="flex max-w-full flex-wrap gap-2">
            {step > 0 && (
              <Button type="button" variant={step === STEP_PREVIEW && backHelps ? 'default' : 'outline'} className={wrapButtonClass} onClick={() => goToStep(step === STEP_PREVIEW && !asked ? STEP_MAPPING : step - 1)}>
                {t('clubImport.back')}
              </Button>
            )}
            {step < STEP_PREVIEW && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                {t('clubImport.next')}
              </Button>
            )}
            {step === STEP_PREVIEW && canImport && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                <Upload aria-hidden="true" />
                {t('clubImport.import')}
              </Button>
            )}
            {step === STEP_PREVIEW && (!canImport || worthAnotherFile) && (
              <Button
                type="button"
                variant={canImport || backHelps ? 'outline' : 'default'}
                className={wrapButtonClass}
                onClick={() => {
                  setFile(null);
                  setPreview(null);
                  forgetAnswers();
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
      {step === STEP_PREVIEW && preview && (
        <div className="mt-8 empty:hidden">
          <ContactRows preview={preview} />
        </div>
      )}
      {dialog}
    </>
  );
}
