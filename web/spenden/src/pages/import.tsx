import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription, AlertTitle } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Label } from '@vereinos/ui/components/label';
import { StatusBanners } from '@/components/banners';
import { Message } from '@/components/message';
import { HelpLink, PageHeader } from '@/components/page';
import { NoAccessPage } from '@/components/states';
import { YesNo } from '@/components/yes-no';
import { useQueryClient } from '@tanstack/react-query';
import { keys } from '@/api/hooks';
import { api, ApiError } from '@/lib/api';
import { errorKey } from '@/lib/errors';
import { base64Of } from '@/lib/files';
import { formatDay, formatTime } from '@/lib/format';
import { MAX_IMPORT_BYTES } from '@/lib/limits';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { useWide } from '@/lib/wide';
import { IMPORT_COLUMNS, type ImportAnswers, type ImportLineError, type ImportPreview } from '@/types';

const REQUIRED = new Set(['date', 'amount', 'method']);

/** The import of old donations from a CSV file: preview, then taking it. Only with spenden.verwalten. */
export function ImportPage() {
  const may = usePermissions();
  if (!may.manage) return <NoAccessPage />;
  return <Importer />;
}

interface Answers {
  consideration: boolean | null;
  member_obligation: boolean | null;
}

const NO_ANSWERS: Answers = { consideration: null, member_obligation: null };

/** The text of a failure of the import, with what its code carries. */
function failureText(e: unknown, t: (k: string, v?: Record<string, unknown>) => string, lang: string): string {
  if (e instanceof ApiError && e.code === 'invalid_file') {
    const reason = t(`import.file.${e.detail.fileCode ?? 'invalid_csv'}`);
    return e.detail.line ? t('error.code.invalid_file_line', { reason, line: e.detail.line }) : t('error.code.invalid_file', { reason });
  }
  if (e instanceof ApiError && e.code === 'already_imported') {
    return t('error.code.already_imported', { id: e.detail.importId ?? '', at: e.detail.createdAt ? formatTime(e.detail.createdAt, lang) : '' });
  }
  return t(errorKey(e, 'import'));
}

function Importer() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const qc = useQueryClient();
  const inputRef = useRef<HTMLInputElement>(null);
  // The file lives only here, in the state of the page: never in the query
  // cache, the mutation cache, the address or the device.
  const [file, setFile] = useState<{ name: string; data: string } | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [answers, setAnswers] = useState<Answers>(NO_ANSWERS);
  const [rowErrors, setRowErrors] = useState<{ errors: ImportLineError[]; count: number } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Counts the choices of a file (and every clear): a slow read of an
  // older one must not bring it back.
  const choice = useRef(0);
  const clear = (keepInput = false) => {
    choice.current++;
    setFile(null);
    setPreview(null);
    setAnswers(NO_ANSWERS);
    setRowErrors(null);
    setError(null);
    if (!keepInput && inputRef.current) inputRef.current.value = '';
  };

  const choose = async (f: File | undefined) => {
    clear(true);
    const mine = choice.current;
    setMessage(null);
    if (!f) return;
    if (f.size > MAX_IMPORT_BYTES) {
      setError(t('import.file.file_too_large'));
      if (inputRef.current) inputRef.current.value = '';
      return;
    }
    const data = await base64Of(f);
    if (mine === choice.current) setFile({ name: f.name, data });
  };

  const runPreview = async (data: string) => {
    setBusy(true);
    setError(null);
    setRowErrors(null);
    try {
      const p = await api.previewImport(data);
      setPreview(p);
      setAnswers(NO_ANSWERS);
    } catch (e) {
      setPreview(null);
      setError(failureText(e, t, lang));
    } finally {
      setBusy(false);
    }
  };

  const need = {
    consideration: (preview?.unanswered.consideration ?? 0) > 0,
    member_obligation: (preview?.unanswered.member_obligation ?? 0) > 0,
  };
  const answered = (!need.consideration || answers.consideration !== null) && (!need.member_obligation || answers.member_obligation !== null);
  const clean = preview !== null && preview.error_count === 0;

  const take = async () => {
    if (!file || !preview || !clean || !answered) return;
    const body: ImportAnswers = {};
    if (need.consideration && answers.consideration !== null) body.consideration = answers.consideration;
    if (need.member_obligation && answers.member_obligation !== null) body.member_obligation = answers.member_obligation;
    setBusy(true);
    setError(null);
    try {
      const r = await api.runImport(file.data, preview.digest, body);
      clear();
      setMessage(t('import.done', { donations: r.donations, donors: r.donors_created }));
      await Promise.all([qc.invalidateQueries({ queryKey: keys.donations }), qc.invalidateQueries({ queryKey: keys.donors })]);
    } catch (e) {
      if (e instanceof ApiError && e.code === 'preview_stale') {
        setBusy(false);
        setMessage(t('error.code.preview_stale'));
        await runPreview(file.data);
        return;
      }
      if (e instanceof ApiError && e.code === 'import_invalid') setRowErrors({ errors: e.detail.errors ?? [], count: e.detail.errorCount ?? 0 });
      setError(failureText(e, t, lang));
    } finally {
      setBusy(false);
    }
  };

  const shownErrors = rowErrors ?? (preview ? { errors: preview.errors, count: preview.error_count } : null);
  const more = shownErrors ? shownErrors.count - shownErrors.errors.length : 0;
  const field = (f: string) => (IMPORT_COLUMNS.some((c) => c.key === f) || f === 'address' ? t(`import.field.${f}`) : f);

  return (
    <section className="flex flex-col gap-4">
      <PageHeader title={t('import.title')} subtitle={t('import.subtitle')} help="/hilfe/spenden#import" />
      <StatusBanners />
      <Message text={message} />

      <section aria-labelledby="import-columns" className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="import-columns" className="text-title-large">
            {t('import.columns')}
          </h2>
          <HelpLink href="/hilfe/spenden#import-spalten" label={t('import.columnsHelp')} />
        </div>
        <p className="text-body-medium text-on-surface-variant">{t('import.columnsText')}</p>
        <p className="text-body-medium text-on-surface-variant">{t('import.excel')}</p>
        <a
          href="/vorlage-spenden.csv"
          download
          className="text-primary text-label-large inline-flex min-h-12 items-center self-start underline-offset-4 hover:underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ring"
        >
          {t('import.template')}
        </a>
        {wide ? (
        <div className="overflow-x-auto">
          <table className="text-body-medium w-full border-collapse">
            <thead>
              <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
                <th scope="col" className="p-2 text-start">{t('import.col.de')}</th>
                <th scope="col" className="p-2 text-start">{t('import.col.en')}</th>
                <th scope="col" className="p-2 text-start">{t('import.col.required')}</th>
              </tr>
            </thead>
            <tbody>
              {IMPORT_COLUMNS.map((c) => (
                <tr key={c.key} className="border-outline-variant border-b">
                  <td className="p-2">{c.de}</td>
                  <td className="p-2">{c.en}</td>
                  <td className="p-2">{t(REQUIRED.has(c.key) ? 'import.required.yes' : c.key === 'name' ? 'import.required.external' : 'import.required.no')}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        ) : (
          <ul className="flex flex-col gap-2">
            {IMPORT_COLUMNS.map((c) => (
              <li key={c.key} className="bg-surface-container-low border-outline-variant text-body-medium flex flex-col rounded-medium border p-3">
                <span className="text-title-small break-words">{`${c.de} / ${c.en}`}</span>
                <span className="text-on-surface-variant">
                  {`${t('import.col.required')}: ${t(REQUIRED.has(c.key) ? 'import.required.yes' : c.key === 'name' ? 'import.required.external' : 'import.required.no')}`}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>

      <div className="flex flex-col gap-2">
        <Label htmlFor="import-file">{t('import.file.label')}</Label>
        <input
          ref={inputRef}
          id="import-file"
          type="file"
          accept=".csv,text/csv"
          aria-describedby="import-file-hint"
          className="text-body-large focus-visible:outline-ring rounded-small focus-visible:outline-3 focus-visible:outline-offset-2 file:bg-secondary-container file:text-on-secondary-container min-h-12 file:me-3 file:min-h-12 file:rounded-full file:border-0 file:px-4"
          onChange={(e) => void choose(e.target.files?.[0])}
          disabled={busy}
        />
        <p id="import-file-hint" className="text-body-small text-on-surface-variant">
          {t('import.file.hint')}
        </p>
      </div>

      <div className="flex flex-wrap gap-2">
        {file && !preview && (
          <Button onClick={() => void runPreview(file.data)} disabled={busy}>
            {t('import.preview')}
          </Button>
        )}
        {(file || preview || error) && (
          <Button variant="ghost" onClick={() => {
              clear();
              setMessage(null);
            }} disabled={busy}>
            {t('action.cancel')}
          </Button>
        )}
      </div>

      {error && (
        <Alert role="alert" variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {preview && (
        <section aria-labelledby="import-preview" className="flex flex-col gap-3">
          <h2 id="import-preview" className="text-title-large">
            {t('import.previewTitle')}
          </h2>
          <dl className="text-body-large grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1 sm:max-w-md">
            {(
              [
                ['rows', preview.rows],
                ['members', preview.members],
                ['existing', preview.existing_externals],
                ['new', preview.new_externals],
                ['errors', preview.error_count],
                ['warnings', preview.warnings.length],
              ] as const
            ).map(([k, n]) => (
              <div key={k} className="contents">
                <dt className="text-on-surface-variant">{t(`import.count.${k}`)}</dt>
                <dd className="text-end tabular-nums">{n}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}

      {shownErrors && shownErrors.count > 0 && (
        <Alert variant="destructive" role="alert" className="flex-col">
          <AlertTitle>{t('import.errorsTitle', { count: shownErrors.count })}</AlertTitle>
          <ul className="text-body-medium flex flex-col gap-1">
            {shownErrors.errors.map((e, i) => (
              <li key={i}>{t('import.errorLine', { line: e.line, field: field(e.field), text: t(`import.row.${e.code}`, { defaultValue: t('error.code.invalid') }) })}</li>
            ))}
            {more > 0 && <li>{t('import.moreErrors', { count: more })}</li>}
          </ul>
        </Alert>
      )}

      {preview && preview.warnings.length > 0 && (
        <Alert className="flex-col">
          <AlertTitle>{t('import.warningsTitle')}</AlertTitle>
          <ul className="text-body-medium flex flex-col gap-1">
            {preview.warnings.map((w, i) => (
              <li key={i}>{t('import.warningLine', { line: w.line, text: t(`import.warning.${w.code}`) })}</li>
            ))}
          </ul>
        </Alert>
      )}

      {preview && preview.items.length > 0 && (
        <section aria-labelledby="import-rows" className="flex flex-col gap-2">
          <h2 id="import-rows" className="text-title-large">
            {t('import.rowsTitle')}
          </h2>
          {wide ? (
            <div className="overflow-x-auto">
            <table className="text-body-medium w-full border-collapse">
              <thead>
                <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
                  <th scope="col" className="p-2 text-start">{t('import.item.line')}</th>
                  <th scope="col" className="p-2 text-start">{t('import.item.kind')}</th>
                  <th scope="col" className="p-2 text-start">{t('import.item.match')}</th>
                  <th scope="col" className="p-2 text-start">{t('import.item.day')}</th>
                  <th scope="col" className="p-2 text-end">{t('import.item.amount')}</th>
                  <th scope="col" className="p-2 text-start">{t('import.item.method')}</th>
                </tr>
              </thead>
              <tbody>
                {preview.items.map((it) => (
                  <tr key={it.line} className="border-outline-variant border-b">
                    <td className="p-2 tabular-nums">{it.line}</td>
                    <td className="p-2">{t(`donors.kind.${it.donor_kind}`)}</td>
                    <td className="p-2">{t(`import.match.${it.donor_match ?? 'none'}`)}</td>
                    <td className="p-2">{it.received_on ? formatDay(it.received_on, lang) : '–'}</td>
                    <td className="p-2 text-end tabular-nums">{it.amount_cents !== null ? formatCents(it.amount_cents, lang) : '–'}</td>
                    <td className="p-2">{it.method ? t(`method.${it.method}`) : '–'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            </div>
          ) : (
            <ul className="flex flex-col gap-2">
              {preview.items.map((it) => (
                <li key={it.line} className="bg-surface-container-low border-outline-variant text-body-medium flex flex-col gap-1 rounded-medium border p-3">
                  <span className="text-title-small">{t('import.item.lineN', { line: it.line })}</span>
                  <span>
                    {[
                      t(`donors.kind.${it.donor_kind}`),
                      t(`import.match.${it.donor_match ?? 'none'}`),
                      it.received_on ? formatDay(it.received_on, lang) : '',
                      it.amount_cents !== null ? formatCents(it.amount_cents, lang) : '',
                      it.method ? t(`method.${it.method}`) : '',
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {preview && (need.consideration || need.member_obligation) && (
        <section aria-labelledby="import-questions" className="flex flex-col gap-3">
          <h2 id="import-questions" className="text-title-large">
            {t('import.questionsTitle')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('import.questionsText')}</p>
          {need.consideration && (
            <YesNo
              question={t('import.question', { question: t('question.consideration') })}
              hint={t('question.considerationHint')}
              value={answers.consideration}
              onChange={(v) => setAnswers((a) => ({ ...a, consideration: v }))}
            />
          )}
          {need.member_obligation && (
            <YesNo
              question={t('import.question', { question: t('question.member_obligation') })}
              hint={t('question.member_obligationHint')}
              value={answers.member_obligation}
              onChange={(v) => setAnswers((a) => ({ ...a, member_obligation: v }))}
            />
          )}
        </section>
      )}

      {preview && (
        <div className="flex flex-col gap-2">
          {!clean && <p className="text-body-medium text-on-surface-variant">{t('import.fixFirst')}</p>}
          {clean && !answered && <p className="text-body-medium text-on-surface-variant">{t('import.answerFirst')}</p>}
          <Button className="self-start" onClick={() => void take()} disabled={busy || !clean || !answered}>
            {t('import.take', { count: preview.rows })}
          </Button>
        </div>
      )}
    </section>
  );
}
