import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { FileDown, Send, Upload } from 'lucide-react';
import { Button, buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { Checking } from '@/components/checking';
import { FileStep } from '@/components/club-import/file-step';
import { MappingStep } from '@/components/club-import/mapping-step';
import { HelpLink } from '@/components/help-link';
import { PageHeading } from '@/components/page-heading';
import { ReauthCancelled, useReauth } from '@/components/reauth-dialog';
import { wrapButtonClass } from '@/components/wrap-button';
import { ADMIN_PATH } from '@/lib/admin';
import { ApiError } from '@/lib/auth';
import { useAuth } from '@/lib/auth-context';
import { exportLang } from '@/lib/club-export';
import { fileProblem, isWorkbook } from '@/lib/club-import';
import { helpHref } from '@/lib/help';
import {
  allThere,
  canSaveList,
  checkList,
  defaultListChoice,
  deleteListWizard,
  describeList,
  fieldOf,
  getListWizard,
  IMPORT_MEMBERS_PATH,
  isUnclear,
  LIST_COLUMNS,
  LIST_OUT,
  LIST_PREVIEW,
  LIST_STEPS,
  mappingProblem,
  nameIn,
  offeredTargets,
  partOf,
  runOf,
  saveList,
  saveListWizard,
  SETTLE_MS,
  startMapping,
  templateHref,
  type ListChoice,
  type ListInfo,
  type ListMapping,
  type ListPreview,
  type MappingProblem,
} from '@/lib/list-import';
import { getModules, type ModuleInfo } from '@/lib/modules';
import { useApiError } from '@/lib/use-api-error';
import { ImportConsentDialog } from './consent';
import { ListPreviewStep, OutStep } from './steps';

const STEP_KEYS = ['file', 'columns', 'out', 'preview'] as const;

/** Codes of a file the core cannot read; the texts are those of the member import. */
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
];

/** Answers about the list and the module with a sentence of their own. */
const LIST_CODES = ['changed', 'busy', 'module_unavailable', 'too_large_for_module', 'consent_missing', 'not_found', 'unclear'];

const NO_FIELDS: ReadonlySet<string> = new Set();

type Done = { created: number; existing: number } | 'there';

/**
 * The wizard for a list of a module: 1. a file or the empty template, and
 * before it what is still missing, 2. a column per field, 3. what goes to
 * the module, 4. the preview and the import after a fresh confirmation.
 *
 * Only `check` sends the mapping, and with it the rows, to the core and on
 * to the module. It runs from the button of step 3, which names what goes
 * out, and once more after an unclear result with exactly the same file
 * and mapping. Everything that changes them leads back through step 3.
 *
 * After an unclear save (doubt) nothing here says that nothing was saved
 * until a check of the same file and columns shows it: failed puts the
 * sentence about it before every error, and only there.
 */
export function ListWizard({
  list: l,
  after,
  members,
  back,
  reload,
}: {
  list: ListInfo;
  /** The names of lists that are best imported before this one. */
  after: string[];
  /** The account may import members. */
  members: boolean;
  /** Where to choose another list; null if there is only this one. */
  back: string | null;
  /** Reads the lists again; null if this one is gone. */
  reload: (l: ListInfo) => Promise<ListInfo | null>;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  // Texts for a club that keeps no membership numbers.
  const noNumber = l.members?.numbers === false ? 'NoNumber' : '';
  const names = { list: nameIn(l.name, lang, l.kind), module: nameIn(l.moduleName, lang, l.module) };
  const navigate = useNavigate();
  const onError = useApiError();
  const { auth } = useAuth();
  const totp = auth.state === 'ready' && auth.status.account?.factors?.totp === true;
  const [loaded, setLoaded] = useState(false);
  const [resumed, setResumed] = useState(false);
  const [choice, setChoice] = useState<ListChoice>(defaultListChoice);
  const [file, setFile] = useState<File | null>(null);
  const [fileError, setFileError] = useState('');
  const [mappingError, setMappingError] = useState<{ text: string; target?: string } | null>(null);
  // What the core read from the file, without anything checked.
  const [described, setDescribed] = useState<ListPreview | null>(null);
  // Of exactly the file and mapping of choice.
  const [checked, setChecked] = useState<ListPreview | null>(null);
  // The page that asks to check again after an unclear save.
  const [unclear, setUnclear] = useState(false);
  // The save nobody knows the end of, also on the other pages; asked: checking again could not tell.
  const [doubt, setDoubt] = useState<{ run: string; since: number; asked?: boolean } | null>(null);
  const [recheckNote, setRecheckNote] = useState('');
  const [done, setDone] = useState<Done | null>(null);
  const [message, setMessage] = useState('');
  // Not an error: the save may still be running.
  const [waiting, setWaiting] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  // Counts the choices of file and separator: an answer about an earlier one is dropped.
  const picks = useRef(0);
  const [consenting, setConsenting] = useState<ModuleInfo | null>(null);
  const afterConsent = useRef<HTMLParagraphElement>(null);
  const ids = { blocked: useId(), intro: useId(), recheck: useId(), result: useId() };
  const { withReauth, dialog } = useReauth(totp, checked ? t('listImport.preview.confirmDetail', { count: checked.new, ...names }) : undefined);

  // The key of the wizard is the list, so this runs once per list.
  useEffect(() => {
    const controller = new AbortController();
    getListWizard(l, controller.signal).then(
      (stored) => {
        if (controller.signal.aborted) return;
        // Without the file every stored state starts at the file again.
        if (stored) {
          setChoice({ ...stored, step: 0 });
          setResumed(true);
        }
        setLoaded(true);
      },
      (err: unknown) => {
        if (controller.signal.aborted) return;
        onError(err);
        // Without the remembered columns the wizard works all the same.
        setLoaded(true);
      },
    );
    return () => controller.abort();
  }, [l.module, l.kind, onError]);

  // The button that asked is gone after the consent.
  useEffect(() => {
    if (note) afterConsent.current?.focus();
  }, [note]);

  useEffect(() => {
    if (mappingError?.target) document.getElementById(`vos-import-map-${mappingError.target}`)?.focus();
  }, [mappingError]);

  const step = choice.step;

  function goToStep(next: number) {
    setMessage('');
    setWaiting('');
    setNote('');
    setUnclear(false);
    setRecheckNote('');
    setChoice((c) => ({ ...c, step: next }));
  }

  /** Runs one action at a time; busy shows in the buttons. */
  async function run(action: () => Promise<void>) {
    if (busyRef.current) return;
    busyRef.current = true;
    setBusy(true);
    setMessage('');
    setWaiting('');
    setNote('');
    try {
      await action();
    } finally {
      busyRef.current = false;
      setBusy(false);
    }
  }

  /**
   * saving: the core refused the save, so nothing was stored by it. Not said
   * for busy: the save that is running may be an earlier one of this person.
   */
  function failed(err: unknown, saving = false) {
    if (err instanceof ReauthCancelled) return;
    if (onError(err) === 'unauthenticated') return;
    const running = err instanceof ApiError && err.code === 'busy';
    const stored = doubt ? t('listImport.unclear.open') : saving && !running ? t('listImport.error.nothing') : '';
    setMessage([stored, errorText(err)].filter(Boolean).join(' '));
  }

  /** What went wrong and what to do; never whether something was saved. */
  function errorText(err: unknown): string {
    if (!(err instanceof ApiError)) return t('clubImport.error.generic');
    if (err.code === 'invalid_csv' && err.fields.line) return t('clubImport.error.invalid_csvLine', { line: err.fields.line });
    if (FILE_CODES.includes(err.code)) return t(`clubImport.error.${err.code}`) + (file && isWorkbook(file) ? ` ${t('listImport.sheetFailed')}` : '');
    if (LIST_CODES.includes(err.code)) return t(`listImport.error.${err.code}`, names);
    if (err.status === 403) return t('listImport.error.forbidden', names);
    if (err.status === 400) return t('clubImport.error.invalid');
    return t(err.code === 'network' ? 'listImport.error.network' : 'clubImport.error.generic');
  }

  /**
   * The list, the consent or the rights are others now: reads them again.
   * Then the person looks at what goes out once more, or starts over if
   * the fields changed or something is missing. An unclear save stays the
   * topic while the columns mean the same. Nothing is sent.
   */
  async function lookAgain(err: ApiError, saving = false) {
    let now: ListInfo | null = l;
    try {
      now = await reload(l);
    } catch {
      // The message of err stays.
    }
    const sameFields = now === null || sameFieldsAs(now);
    if (!(unclear && sameFields && err.code !== 'changed')) {
      setChecked(null);
      // From step 1 the file was only being read, and may be another one by now.
      const same = step !== 0 && described !== null && now !== null && now.blocked.length === 0 && sameFields;
      if (!same) setDescribed(null);
      goToStep(same ? LIST_OUT : 0);
    }
    failed(err, saving);
  }

  const sameFieldsAs = (now: ListInfo) => JSON.stringify(now.fields) === JSON.stringify(l.fields);

  const mustLookAgain = (err: unknown): err is ApiError =>
    err instanceof ApiError && (['changed', 'consent_missing'].includes(err.code) || (err.status === 403 && err.code === 'forbidden'));

  function chooseFile(f: File | null) {
    picks.current++;
    setFile(f);
    setDescribed(null);
    setChecked(null);
    setMessage('');
    const problem = f ? fileProblem(f) : undefined;
    setFileError(problem ? t(`clubImport.file.${problem}`) : '');
  }

  /** Step 1 → 2: the core reads the file. The remembered columns are applied here and not sent. */
  const readFile = () =>
    run(async () => {
      if (l.blocked.length > 0) {
        setMessage(t('listImport.blocked.first'));
        return;
      }
      const problem = file ? fileProblem(file) : 'required';
      if (!file || problem) {
        setFileError(t(`clubImport.file.${problem}`));
        return;
      }
      const pick = picks.current;
      try {
        let p: ListPreview;
        try {
          p = await describeList(l, file, choice.sep, choice.sheet);
        } catch (err) {
          // A remembered sheet the new file does not have.
          if (!(err instanceof ApiError && err.code === 'invalid_sheet' && choice.sheet > 0)) throw err;
          p = await describeList(l, file, choice.sep, 0);
        }
        if (pick !== picks.current) return;
        setDescribed(p);
        setChecked(null);
        setMappingError(null);
        setChoice((c) => ({ ...c, step: LIST_COLUMNS, sheet: p.sheet, mapping: startMapping(l, c.mapping, p) }));
      } catch (err) {
        if (mustLookAgain(err)) await lookAgain(err);
        else if (pick === picks.current) failed(err);
      }
    });

  /** Another sheet: its header needs a new suggestion. */
  const chooseSheet = (sheet: number) =>
    run(async () => {
      if (!file || sheet === choice.sheet) return;
      try {
        const p = await describeList(l, file, choice.sep, sheet);
        setDescribed(p);
        setChecked(null);
        setMappingError(null);
        setChoice((c) => ({ ...c, sheet: p.sheet, mapping: startMapping(l, {}, p) }));
      } catch (err) {
        failed(err);
      }
    });

  function setColumn(target: string, header: string) {
    setMappingError(null);
    setMessage('');
    setChecked(null);
    setChoice((c) => {
      const mapping: ListMapping = { ...c.mapping };
      if (header) mapping[target] = header;
      else delete mapping[target];
      return { ...c, mapping };
    });
  }

  function problemText(p: MappingProblem): string {
    if (p.kind === 'repeated') return t('clubImport.mapping.repeated');
    const field = nameIn(p.field.name, lang, p.field.key);
    if (p.kind === 'half') return t(`listImport.columns.half.${partOf(p.field, p.target) === 'given_name' ? 'given' : 'family'}`, { field });
    return t(`listImport.columns.${p.kind === 'missing' && p.field.type === 'member' ? `missingMember${noNumber}` : p.kind}`, { field });
  }

  /** Step 2 → 3: nothing is sent. */
  function toOut() {
    const problem = mappingProblem(l, choice.mapping);
    if (!problem) {
      setMappingError(null);
      goToStep(LIST_OUT);
      return;
    }
    const text = problemText(problem);
    setMappingError({ text, target: problem.target });
    setMessage(text);
  }

  /** Step 3 → 4, and "Check again": the mapped columns go to the module. */
  const check = () =>
    run(async () => {
      // Step 3 has to show what goes out first.
      if (!file || (step === LIST_OUT && !described)) return;
      try {
        const p = await checkList(l, file, choice);
        if (p.missing.length > 0) {
          // The list asks for more than when it was read.
          goToStep(LIST_COLUMNS);
          setMessage(t('listImport.columns.missing', { field: p.missing.map((k) => nameIn(fieldOf(l, k)?.name ?? {}, lang, k)).join(', ') }));
          return;
        }
        const again = doubt !== null && doubt.run === runOf(file, choice);
        if (again && allThere(p)) {
          setDone('there');
          // As after an import: nothing left to remind of.
          void deleteListWizard(l).catch(() => {});
          return;
        }
        goToStep(LIST_PREVIEW);
        // A save stores all rows or none, so rows that are still new mean none, once it has ended.
        const nothing = again && canSaveList(p);
        if (nothing && Date.now() - doubt.since < SETTLE_MS) {
          setUnclear(true);
          setWaiting(t('listImport.unclear.soon', names));
          return;
        }
        setChecked(p);
        if (nothing) {
          setDoubt(null);
          setRecheckNote(t('listImport.unclear.nothing'));
        } else if (again) setDoubt({ ...doubt, asked: true });
      } catch (err) {
        if (mustLookAgain(err)) await lookAgain(err);
        else failed(err);
      }
    });

  const save = () =>
    run(async () => {
      if (!file || !checked || !canSaveList(checked)) return;
      try {
        setDone(await withReauth(() => saveList(l, file, choice, checked)));
      } catch (err) {
        if (isUnclear(err)) {
          setUnclear(true);
          setDoubt({ run: runOf(file, choice), since: Date.now() });
        } else if (mustLookAgain(err)) await lookAgain(err, true);
        else failed(err, true);
      }
    });

  const later = () =>
    run(async () => {
      try {
        await saveListWizard(l, choice);
        navigate('/');
      } catch (err) {
        failed(err);
      }
    });

  const notNow = () =>
    run(async () => {
      try {
        await deleteListWizard(l);
        navigate(back ?? ADMIN_PATH);
      } catch (err) {
        failed(err);
      }
    });

  const askConsent = () =>
    run(async () => {
      try {
        await loadConsent();
      } catch (err) {
        failed(err);
      }
    });

  async function loadConsent() {
    const m = (await getModules()).modules.find((x) => x.id === l.module);
    if (!m?.importConsents.some((c) => c.kind === l.kind)) throw new ApiError(404, 'not_found');
    setConsenting(m);
  }

  async function allowed() {
    setConsenting(null);
    try {
      const now = await reload(l);
      if (now && !sameFieldsAs(now)) {
        // The columns were chosen for other fields.
        setDescribed(null);
        setChecked(null);
        goToStep(0);
        if (unclear) failed(new ApiError(409, 'changed'));
      }
      setNote(t(now?.blocked.includes('consent_missing') ? 'listImport.consent.error.origin' : 'listImport.consent.allowed', names));
    } catch (err) {
      failed(err);
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (step === 0) void readFile();
    else if (step === LIST_COLUMNS) toOut();
    else if (step === LIST_OUT) void check();
    else if (unclear) void check();
    else void save();
  }

  if (!loaded) {
    return (
      <p role="status" className="text-body-large">
        {t('clubImport.loading')}
      </p>
    );
  }

  if (done) {
    return (
      <div className="flex max-w-3xl flex-col items-start gap-4" data-import-result="">
        <PageHeading describedBy={ids.result}>{t('clubImport.done.title')}</PageHeading>
        <p id={ids.result} role="status" className="text-body-large">
          {done === 'there'
            ? t('listImport.done.there', names)
            : t('listImport.done.created', { count: done.created, ...names }) +
              (done.existing > 0 ? ` ${t('listImport.done.existing', { count: done.existing })}` : '')}
        </p>
        <Link to={back ?? ADMIN_PATH} className={cn(buttonVariants(), wrapButtonClass)}>
          {t(back ? 'listImport.done.another' : 'listImport.toAdmin')}
        </Link>
      </div>
    );
  }

  const key = STEP_KEYS[step]!;
  const saving = step === LIST_PREVIEW && !unclear;
  const targets = l.fields.flatMap((f) => offeredTargets(l, f));
  const label = (target: string) => {
    const field = fieldOf(l, target)!;
    const part = partOf(field, target);
    const name = nameIn(field.name, lang, field.key);
    // A part stands in the group of its field.
    return part ? t(`listImport.columns.part.${part}`) : name;
  };
  const hints = Object.fromEntries(l.fields.filter((f) => f.type !== 'member').map((f) => [f.key, nameIn(f.description, lang)]));
  const groups = l.fields
    .filter((f) => f.type === 'member')
    .map((f) => ({
      key: f.key,
      title: nameIn(f.name, lang, f.key),
      hint: [nameIn(f.description, lang), t(`listImport.columns.${f.required ? 'memberRequired' : 'memberOptional'}${noNumber}`)].filter(Boolean).join(' '),
      fields: offeredTargets(l, f),
    }));

  return (
    <>
      <form noValidate onSubmit={submit} className="flex max-w-3xl flex-col gap-6" data-list-wizard={`${l.module}/${l.kind}`}>
        <header className="flex flex-col gap-2">
          <p className="text-label-large text-on-surface-variant wrap-anywhere">{t('listImport.for', names)}</p>
          <p aria-live="polite" aria-atomic="true" className="text-label-large text-on-surface-variant" data-import-progress="">
            {t('clubImport.progress', { step: step + 1, total: LIST_STEPS })}
          </p>
          {/* A new heading per step takes the focus, so screen readers announce the step. */}
          <PageHeading key={unclear ? 'unclear' : key} describedBy={unclear ? ids.intro : recheckNote ? ids.recheck : undefined}>{t(unclear ? 'listImport.unclear.title' : `listImport.${key}.title`)}</PageHeading>
          <p id={ids.intro} className="text-body-large text-on-surface-variant" data-import-intro="">
            {t(unclear ? 'listImport.unclear.text' : `listImport.${key}.intro`, names)}
          </p>
        </header>

        {doubt && !unclear && (
          <p className="text-body-large" data-import-doubt="">
            {t(doubt.asked ? 'listImport.unclear.asked' : 'listImport.unclear.banner', names)}
          </p>
        )}

        {/* What is missing can also turn up when checking again. */}
        {(step === 0 || unclear) && (
          <>
            {l.blocked.length > 0 && (
              <section aria-labelledby={ids.blocked} className="flex flex-col items-start gap-3 rounded-large bg-secondary-container p-4 text-on-secondary-container" data-import-blocked="">
                <h2 id={ids.blocked} className="text-title-medium">
                  {t('listImport.blocked.title')}
                </h2>
                {l.blocked.includes('members_read_missing') && <p className="text-body-large">{t('listImport.blocked.read')}</p>}
                {l.blocked.includes('consent_missing') && (
                  <>
                    <p className="text-body-large wrap-anywhere">
                      {t(l.members?.consent !== 'changed' ? 'listImport.blocked.consent' : l.members.canConsent ? 'listImport.consent.changed' : 'listImport.consent.changedOther', names)}
                    </p>
                    {l.members?.canConsent ? (
                      <Button type="button" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => void askConsent()} data-import-consent-read="">
                        {t('listImport.consent.read')}
                      </Button>
                    ) : (
                      <p className="text-body-medium wrap-anywhere">{t('listImport.blocked.consentWho', names)}</p>
                    )}
                    {l.members?.consent !== 'changed' && <p className="text-body-medium">{t('listImport.blocked.consentAgain')}</p>}
                  </>
                )}
              </section>
            )}
            <p ref={afterConsent} role="status" tabIndex={-1} className="text-body-large focus:outline-hidden empty:hidden" data-import-note="">
              {note}
            </p>
          </>
        )}

        {step === 0 && (
          <>
            {l.members?.visible === false && (
              <p className="text-body-large" data-import-no-members="">
                {t(members ? 'listImport.hint.noMembers' : 'listImport.hint.noMembersOther')}{' '}
                {members && (
                  <Link to={IMPORT_MEMBERS_PATH} className="text-primary underline underline-offset-4">
                    {t('listImport.hint.toMembers')}
                  </Link>
                )}
              </p>
            )}
            {after.length > 0 && (
              <p className="text-body-large wrap-anywhere" data-import-after="">
                {t('listImport.hint.after', { lists: new Intl.ListFormat(lang, { type: 'conjunction' }).format(after.map((n) => t('listImport.hint.quoted', { name: n }))) })}
              </p>
            )}
            <div className="flex flex-col items-start gap-2">
              <a href={templateHref(l, exportLang(lang))} download className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)} data-import-template="">
                <FileDown aria-hidden="true" />
                {t('listImport.file.template')}
              </a>
              <p className="text-body-medium text-on-surface-variant">{t('listImport.file.templateHint')}</p>
            </div>
            <FileStep
              file={file}
              error={fileError}
              again={resumed && !file && Object.keys(choice.mapping).length > 0}
              sep={choice.sep}
              notice={null}
              hint={t('listImport.file.hint')}
              onFile={chooseFile}
              onSep={(sep) => {
                picks.current++;
                setDescribed(null);
                setChecked(null);
                setChoice((c) => ({ ...c, sep }));
              }}
            />
          </>
        )}

        {step === LIST_COLUMNS && described && (
          <MappingStep
            fields={targets}
            required={l.fields.filter((f) => f.required && f.type !== 'member').map((f) => f.key)}
            hints={hints}
            groups={groups}
            label={label}
            preview={{ ...described, sample: described.sample.map((s) => s.cells) }}
            note={l.fields.some((f) => f.type === 'date') ? t('listImport.columns.dates') : ''}
            mapping={choice.mapping}
            suggested={NO_FIELDS}
            error={mappingError?.text ?? ''}
            invalid={mappingError?.target}
            busy={busy}
            onColumn={setColumn}
            onSheet={(sheet) => void chooseSheet(sheet)}
          />
        )}

        {step === LIST_OUT && described && <OutStep list={l} header={described.header} mapping={choice.mapping} />}

        {saving && checked && <ListPreviewStep list={l} preview={checked} mapping={choice.mapping} note={recheckNote} noteId={ids.recheck} />}

        <p role="status" className="text-body-medium empty:hidden" data-import-busy="">
          {busy && step >= LIST_OUT ? t('listImport.busy', names) : ''}
        </p>
        <p role="status" className="text-body-medium empty:hidden" data-import-waiting-save="">
          {waiting}
        </p>
        <div aria-live="assertive" aria-atomic="true" className="text-body-medium text-error empty:hidden" data-import-message="">
          {message}
        </div>

        <HelpLink href={helpHref('import', 'listen')}>{t('clubImport.help')}</HelpLink>

        <div className="flex flex-col gap-3">
          <div className="flex max-w-full flex-wrap gap-2">
            {step === 0 ? (
              <Link to={back ?? ADMIN_PATH} className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass)}>
                {t('clubImport.back')}
              </Link>
            ) : (
              <Button type="button" variant="outline" className={wrapButtonClass} aria-disabled={busy || undefined} onClick={() => !busy && goToStep(step - 1)}>
                {t('clubImport.back')}
              </Button>
            )}
            {step < LIST_OUT && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined}>
                {t('clubImport.next')}
              </Button>
            )}
            {step === LIST_OUT && described && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined} data-import-send="">
                {busy ? (
                  <Checking />
                ) : (
                  <>
                    <Send aria-hidden="true" />
                    {t('listImport.out.send', names)}
                  </>
                )}
              </Button>
            )}
            {unclear && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined} data-import-recheck-button="">
                {busy ? <Checking /> : t('listImport.unclear.check')}
              </Button>
            )}
            {saving && checked && canSaveList(checked) && (
              <Button type="submit" className={wrapButtonClass} aria-disabled={busy || undefined} data-import-save="">
                <Upload aria-hidden="true" />
                {t('listImport.preview.save')}
              </Button>
            )}
            {saving && checked && !canSaveList(checked) && (
              <Button
                type="button"
                className={wrapButtonClass}
                onClick={() => {
                  chooseFile(null);
                  goToStep(0);
                }}
              >
                {t(checked.failed > 0 ? 'listImport.preview.fixedFile' : 'clubImport.otherFile')}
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
      <ImportConsentDialog
        module={consenting}
        consent={consenting?.importConsents.find((c) => c.kind === l.kind) ?? null}
        run={withReauth}
        reload={loadConsent}
        onAllowed={() => void allowed()}
        onClose={() => setConsenting(null)}
      />
      {dialog}
    </>
  );
}
