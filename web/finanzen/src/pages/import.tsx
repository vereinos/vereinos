import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { SetupWizard } from '@vereinos/ui/components/setup-wizard';
import { keys, useAccounts, useCategories, useCostCenters, useMe, useYears } from '@/api/hooks';
import { BalancesStep, CommitStep } from '@/components/import-balances';
import { PreviewStep } from '@/components/import-preview';
import { AccountsStep, CategoriesStep, type Change, ColumnsStep, FileStep } from '@/components/import-steps';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { api, ApiError } from '@/lib/api';
import {
  accountErrors,
  alreadyText,
  apiMapping,
  base64Of,
  columnProblems,
  complete,
  counts,
  endBalances,
  failureText,
  IMPORT_HELP,
  invalidErrors,
  isProbeAnswer,
  MAX_IMPORT_BYTES,
  mismatchAccounts,
  rowErrors,
  STEPS,
  suggest,
  useImportPreview,
  withSuggestions,
} from '@/lib/import';
import { clearDraft, emptyDraft, type ImportDraft, loadDraft, saveDraft } from '@/lib/import-draft';
import { usePermissions } from '@/lib/rights';
import { parseOpening } from '@/lib/setup';
import { sha256Hex } from '@/lib/sha256';
import type { Account, Category, CostCenter, ImportDone, Year } from '@/types';

/**
 * The import of an Excel cash book saved as CSV (/import?year=Y, F2b-ii):
 * a wizard over the import API of F1c. Only with finanzen.lesen and
 * finanzen.buchen for the whole treasury; a sub cash box never imports.
 * The file lives in the state of the page only; the draft of the mapping
 * in the storage of the tab (lib/import-draft.ts).
 */
export function ImportPage() {
  const may = usePermissions();
  if (!may.read || may.bookAccounts !== 'all') return <ImportNoRight />;
  return <ImportLoader />;
}

/** Without the rights: which are missing, in the words of the interface, and why a sub cash box is not enough. */
function ImportNoRight() {
  const { t } = useTranslation();
  const may = usePermissions();
  const missing = [!may.read && t('import.noRight.read'), may.bookAccounts !== 'all' && t('import.noRight.book')].filter(Boolean) as string[];
  return (
    <section className="flex flex-col gap-4">
      <PageHeader title={t('import.title')} />
      <Alert className="flex-col" data-import-no-right="">
        <AlertTitle>{t('import.noRight.title')}</AlertTitle>
        <AlertDescription className="flex flex-col gap-2">
          <span>{t('import.noRight.text')}</span>
          <span>{t('import.noRight.missing', { rights: missing.join(t('import.noRight.and')) })}</span>
          {(may.scoped || may.subCash) && <span>{t('import.noRight.subCash')}</span>}
          <span>{t('import.noRight.ask')}</span>
        </AlertDescription>
      </Alert>
      <div className="flex flex-wrap items-center gap-2">
        <Button asChild variant="outline">
          <Link to="/">{t('nav.toLedger')}</Link>
        </Button>
        <HelpLink href={`${IMPORT_HELP}#rechte`} label={t('import.noRight.help')} />
      </div>
    </section>
  );
}

function ImportLoader() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const me = useMe();
  const years = useYears();
  const open = (years.data ?? []).filter((y) => y.state === 'OPEN');
  const asked = Number(params.get('year'));
  const current = Number((me.data?.today ?? '').slice(0, 4));
  const year = (open.find((y) => y.year === asked) ?? open.find((y) => y.year === current) ?? open[open.length - 1])?.year ?? null;
  const accounts = useAccounts(year, year !== null);
  const categories = useCategories();
  const costCenters = useCostCenters();
  const header = <PageHeader title={t('import.title')} subtitle={t('import.subtitle')} help={`${IMPORT_HELP}#ablauf`} />;
  if (years.isPending || (year !== null && (accounts.isPending || categories.isPending || costCenters.isPending))) {
    return (
      <>
        {header}
        <Loading />
      </>
    );
  }
  const failed = years.error ?? accounts.error ?? categories.error ?? costCenters.error;
  if (failed) {
    return (
      <>
        {header}
        <ErrorView error={failed} retry={() => void Promise.all([years.refetch(), accounts.refetch(), categories.refetch(), costCenters.refetch()])} />
      </>
    );
  }
  if (year === null) {
    return (
      <>
        {header}
        <Empty title={t('import.noYear.title')} text={t('import.noYear.text')}>
          <Button asChild variant="outline">
            <Link to="/">{t('nav.toLedger')}</Link>
          </Button>
        </Empty>
      </>
    );
  }
  return (
    <>
      {header}
      <ImportWizard
        key={year}
        year={year}
        years={open}
        onYear={(y) => setParams(new URLSearchParams({ year: String(y) }), { replace: true })}
        accounts={accounts.data?.accounts ?? []}
        categories={categories.data ?? []}
        costCenters={costCenters.data ?? []}
      />
    </>
  );
}

/** The file of the import: name, content as base64 and SHA-256, only here. */
interface LoadedFile {
  name: string;
  data: string;
  sha: string;
}

function ImportWizard({
  year,
  years,
  onYear,
  accounts,
  categories,
  costCenters,
}: {
  year: number;
  years: Year[];
  onYear: (y: number) => void;
  accounts: Account[];
  categories: Category[];
  costCenters: CostCenter[];
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [stored] = useState(() => loadDraft(year));
  const [draft, setDraft] = useState<ImportDraft>(() => stored ?? emptyDraft());
  const [step, setStep] = useState(1);
  // The file lives only here: never in the query or mutation cache, the address or the device.
  const [file, setFile] = useState<LoadedFile | null>(null);
  const [fileError, setFileError] = useState<string | undefined>();
  const [fileNote, setFileNote] = useState<'same' | 'other' | null>(null);
  const [need, setNeed] = useState<string | null>(null);
  const [commitError, setCommitError] = useState<unknown>(null);
  const [committing, setCommitting] = useState(false);
  const [done, setDone] = useState<ImportDone | null>(null);
  const [headerTouched, setHeaderTouched] = useState(stored !== null);
  const reading = useRef(0);
  const name = STEPS[step - 1]!;

  const active = accounts.filter((a) => a.active);
  const accountMap = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);
  const choices = {
    categories: categories.filter((c) => c.active),
    costCenters: costCenters.filter((c) => c.active),
    accounts: active,
  };
  const parseEnd = (id: string, text: string): number | null => {
    if (text.trim() === '') return null;
    const r = parseOpening(text, accountMap.get(id)?.kind ?? 'BANK');
    return 'cents' in r ? r.cents : null;
  };

  const change: Change = (fn) => {
    setDraft((d) => fn(d));
    setNeed(null);
    setCommitError(null);
  };

  useEffect(() => {
    if (!done && (draft.file_sha256 || stored)) saveDraft(year, { ...draft, step });
  }, [draft, step, year, done, stored]);

  const input = file && !done ? { year, file: file.data, mapping: apiMapping(draft, active[0]?.id ?? 'none'), ends: endBalances(draft, parseEnd) } : null;
  const preview = useImportPreview(input, file?.sha ?? '');

  // The header of a new file or header line: suggestions for empty fields; without date and text in it, the next line (up to 5).
  const evaluated = useRef(new Set<string>());
  useEffect(() => {
    if (!file || !preview.settled || !preview.columns) return;
    const k = `${file.sha}:${draft.header_line}`;
    if (evaluated.current.has(k)) return;
    evaluated.current.add(k);
    const s = suggest(preview.columns);
    const cols = preview.columns;
    if (s.date && s.text) setDraft((d) => withSuggestions(d, cols));
    else if (!headerTouched && draft.header_line < 5) setDraft((d) => ({ ...d, header_line: d.header_line + 1 }));
  }, [file, preview.settled, preview.columns, draft.header_line, headerTouched]);

  const choose = async (f: File | undefined) => {
    const mine = ++reading.current;
    setFileError(undefined);
    setFileNote(null);
    setCommitError(null);
    if (!f) return;
    if (f.size > MAX_IMPORT_BYTES) {
      setFile(null);
      setFileError(t('import.fileCode.file_too_large'));
      return;
    }
    const bytes = new Uint8Array(await f.arrayBuffer());
    if (mine !== reading.current) return;
    const sha = sha256Hex(bytes);
    setFile({ name: f.name, data: base64Of(bytes), sha });
    const before = draft.file_sha256;
    if (before === sha) {
      setFileNote('same');
      if (stored && stored.file_sha256 === sha && stored.step > 1) setStep(stored.step);
    } else {
      if (before && draft.lines.length > 0) setFileNote('other');
      setDraft((d) => ({ ...d, file_sha256: sha, lines: before ? [] : d.lines }));
    }
  };

  const shownError = preview.error && !(isProbeAnswer(preview.error) && columnProblems(draft).length > 0) ? preview.error : null;
  const answer = preview.answer;
  const errors = invalidErrors(commitError) ?? (answer ? { errors: answer.errors, count: answer.error_count } : null);
  const balanceRows = mismatchAccounts(commitError) ?? answer?.accounts ?? preview.last?.accounts ?? [];

  const balanceError = (id: string): string | undefined => {
    const text = new Map(draft.ends).get(id) ?? '';
    const row = balanceRows.find((r) => r.account_id === id);
    if (text.trim() === '') return row?.required ? 'import.balances.need' : undefined;
    const r = parseOpening(text, accountMap.get(id)?.kind ?? 'BANK');
    return 'error' in r ? r.error : undefined;
  };

  /** What keeps the step from going on, as an i18n key; null when it may. */
  const problem = (): string | null => {
    switch (name) {
      case 'file':
        return !file ? 'import.need.file' : null;
      case 'columns':
        if (!preview.columns) return 'import.need.wait';
        if (columnProblems(draft).length > 0) return 'import.need.columns';
        return shownError ? 'import.need.fix' : preview.pending ? 'import.need.wait' : null;
      case 'accounts': {
        if (draft.columns.account === '') return draft.account_id ? null : 'import.need.accounts';
        if (!preview.last) return 'import.need.wait';
        const chosen = new Map(draft.accounts);
        return preview.last.values.accounts.every((v) => chosen.get(v.value)) ? null : 'import.need.accounts';
      }
      case 'categories':
        return draft.patterns.every((p) => p.contains.trim() !== '' && complete(p.target)) ? null : 'import.need.patterns';
      case 'preview':
        if (preview.pending || !answer) return shownError ? 'import.need.fix' : 'import.need.wait';
        return rowErrors(answer.errors).length > 0 ? 'import.need.errors' : null;
      case 'balances':
        if (preview.pending || !answer) return shownError ? 'import.need.fix' : 'import.need.wait';
        if (answer.accounts.some((r) => balanceError(r.account_id))) return 'import.need.balances';
        if (accountErrors(answer.errors).some((e) => e.code === 'opening_missing')) return 'import.need.opening';
        return answer.accounts.some((r) => r.difference_cents !== null && r.difference_cents !== 0) ? 'import.need.difference' : null;
      default:
        return null;
    }
  };

  const next = () => {
    const p = problem();
    if (p) return setNeed(p);
    setNeed(null);
    setCommitError(null);
    setStep(step + 1);
  };

  const ready = !!answer && !preview.pending && answer.ready && !answer.already_imported;
  const blocked = !answer || preview.pending ? t('import.commit.waiting') : answer.already_imported ? alreadyText(t, lang, answer.already_imported) : answer.ready ? null : t('import.commit.notReady');

  const commit = async () => {
    if (!ready || !answer || !file || !input || committing) return;
    setCommitting(true);
    setCommitError(null);
    try {
      const r = await api.importCommit(year, file.data, input.mapping, input.ends, answer.digest);
      clearDraft(year);
      setFile(null);
      setDone(r);
      await Promise.all([keys.entries, keys.overview, keys.accounts, ['imports']].map((queryKey) => qc.invalidateQueries({ queryKey })));
    } catch (e) {
      setCommitError(e);
      if (e instanceof ApiError && e.code === 'preview_stale') preview.retry();
      if (mismatchAccounts(e)) setStep(6);
      if (invalidErrors(e)) setStep(5);
    } finally {
      setCommitting(false);
    }
  };

  const leave = (how: 'later' | 'notNow') => {
    if (how === 'later') saveDraft(year, { ...draft, step });
    else clearDraft(year);
    navigate(`/?year=${year}`, { state: { importClosed: how } });
  };

  if (done) {
    return (
      <Message text={t('import.done', { entries: done.entries, transfers: done.transfers, skipped: done.skipped, year })} focus>
        <Button asChild variant="outline">
          <Link to={`/?year=${year}`}>{t('import.toLedger', { year })}</Link>
        </Button>
      </Message>
    );
  }

  const columnsNeed = need && name === 'columns' ? columnProblems(draft) : [];
  // The other steps link their sections themselves.
  const helpOf: Partial<Record<string, string>> = { file: `${IMPORT_HELP}#vorbereiten`, commit: `${IMPORT_HELP}#ablauf` };
  const commitText = commitError && !mismatchAccounts(commitError) && !invalidErrors(commitError) ? failureText(t, lang, commitError) : null;
  const n = answer ? counts(answer) : null;

  return (
    <SetupWizard
      title={t(`import.step.${name}.title`)}
      step={step}
      steps={STEPS.length}
      busy={committing}
      finishDisabled={!ready}
      headingLevel="h2"
      labels={{
        step: (s, all) => t('import.wizard.step', { step: s, steps: all }),
        back: t('action.back'),
        next: t('action.next'),
        finish: t('import.commit.submit', { count: n?.entries ?? 0 }),
        later: t('import.wizard.later'),
        notNow: t('import.wizard.notNow'),
      }}
      hint={t('import.wizard.hint')}
      onBack={() => {
        setNeed(null);
        setStep(step - 1);
      }}
      onNext={next}
      onFinish={() => void commit()}
      onLater={() => leave('later')}
      onNotNow={() => leave('notNow')}
      className="bg-surface-container-low border-outline-variant rounded-large border p-4"
    >
      <p className="text-body-large">{t(`import.step.${name}.intro`)}</p>
      {stored && !file && step === 1 && (
        <Alert role="status" data-import-resume="">
          <AlertDescription>{t('import.resume.chooseAgain')}</AlertDescription>
        </Alert>
      )}
      {fileNote && step === 1 && (
        <Alert role="status">
          <AlertDescription>{t(`import.resume.${fileNote}`)}</AlertDescription>
        </Alert>
      )}
      {name === 'file' && <FileStep years={years} year={year} onYear={onYear} fileName={file?.name ?? null} onFile={(f) => void choose(f)} error={fileError} />}
      {name === 'columns' && (
        <ColumnsStep
          draft={draft}
          change={change}
          columns={preview.columns}
          need={columnsNeed}
          onHeaderLine={(h) => {
            setHeaderTouched(true);
            change((d) => ({ ...d, header_line: h }));
          }}
        />
      )}
      {name === 'accounts' && <AccountsStep draft={draft} change={change} preview={preview.last} accounts={active} need={need !== null} />}
      {name === 'categories' && <CategoriesStep draft={draft} change={change} preview={preview.last} choices={choices} need={need !== null} />}
      {name === 'preview' &&
        (answer && errors ? (
          <PreviewStep
            draft={draft}
            change={change}
            preview={answer}
            errors={errors.errors}
            errorCount={errors.count}
            choices={choices}
            categories={categoryMap}
            accounts={accountMap}
          />
        ) : (
          !shownError && (
            <p className="text-body-medium text-on-surface-variant" role="status">
              {t('import.preview.running')}
            </p>
          )
        ))}
      {name === 'balances' && (
        <BalancesStep draft={draft} change={change} year={year} rows={balanceRows} errors={answer?.errors ?? []} accounts={accountMap} fieldError={balanceError} />
      )}
      {name === 'commit' && answer && <CommitStep preview={answer} year={year} fileName={file?.name ?? ''} blocked={blocked} />}
      {name === 'commit' && !answer && !shownError && (
        <p className="text-body-medium text-on-surface-variant" role="status">
          {t('import.preview.running')}
        </p>
      )}
      {step >= 5 && answer?.already_imported && name !== 'commit' && (
        <Alert role="status">
          <AlertDescription>{alreadyText(t, lang, answer.already_imported)}</AlertDescription>
        </Alert>
      )}
      {preview.busyWait !== null && (
        <p className="text-body-medium" role="status" data-import-busy="">
          {t('import.answer.import_busy', { count: preview.busyWait })}
        </p>
      )}
      {preview.busyStopped && (
        <Alert variant="destructive" className="flex-col">
          <AlertDescription>{t('import.busyStopped')}</AlertDescription>
          <Button variant="outline" className="self-start" onClick={preview.retry}>
            {t('import.retry')}
          </Button>
        </Alert>
      )}
      {shownError !== null && !preview.busyStopped && preview.busyWait === null && (
        <Alert variant="destructive" data-import-error="">
          <AlertDescription>{failureText(t, lang, shownError)}</AlertDescription>
        </Alert>
      )}
      {commitText && (
        <Alert variant="destructive" data-import-commit-error="">
          <AlertDescription>{commitText}</AlertDescription>
        </Alert>
      )}
      {commitError !== null && !commitText && (
        <p className="text-body-medium text-error" role="status">
          {t(mismatchAccounts(commitError) ? 'import.answer.end_balance_mismatch' : 'import.answer.import_invalid')}
        </p>
      )}
      {need && (
        <p className="text-body-medium text-error" role="alert" data-import-need="">
          {t(need)}
        </p>
      )}
      {helpOf[name] && <HelpLink href={helpOf[name]} label={t(`import.help.step.${name}`)} className="-ms-3 self-start" />}
    </SetupWizard>
  );
}
