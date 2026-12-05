import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Select } from '@vereinos/ui/components/select';
import { api } from '@/lib/api';
import { formatTime } from '@/lib/format';
import type { ImportDraft } from '@/lib/import-draft';
import { choosable, complete, IMPORT_MAP_HELP, isolate, MAX_CONTAINS, MAX_PATTERNS, usedFields } from '@/lib/import';
import type { Account, ImportColumnField, ImportPreview, ImportTarget, Year } from '@/types';
import { Choice } from './choice';
import { Field } from './field';
import { TargetPicker, type TargetChoices } from './import-target';
import { HelpLink } from './page';

export type Change = (fn: (d: ImportDraft) => ImportDraft) => void;

/** Step 1: the year (open ones only), the file (checked for 1 MiB in the browser) and the imports of the year so far. */
export function FileStep({
  years,
  year,
  onYear,
  fileName,
  onFile,
  error,
}: {
  years: readonly Year[];
  year: number;
  onYear: (y: number) => void;
  fileName: string | null;
  onFile: (f: File | undefined) => void;
  error?: string;
}) {
  const { t, i18n } = useTranslation();
  const imports = useQuery({ queryKey: ['imports', year], queryFn: () => api.imports(year), gcTime: 0 });
  return (
    <>
      <Field label={t('import.file.year')} hint={t('import.file.yearHint')}>
        <Select className="max-w-40" value={String(year)} onChange={(e) => onYear(Number(e.target.value))}>
          {years.map((y) => (
            <option key={y.year} value={y.year}>
              {y.year}
            </option>
          ))}
        </Select>
      </Field>
      <p className="text-body-medium">{t('import.file.excel')}</p>
      <Field label={t('import.file.label')} hint={fileName ? t('import.file.chosen', { name: isolate(fileName) }) : t('import.file.hint')} error={error}>
        <Input type="file" accept=".csv,text/csv" className="py-2.5" onChange={(e) => onFile(e.target.files?.[0])} />
      </Field>
      <section aria-labelledby="import-earlier" className="flex flex-col gap-1">
        <h3 id="import-earlier" className="text-title-medium">
          {t('import.file.earlier', { year })}
        </h3>
        {imports.isError ? (
          <p className="text-body-medium text-on-surface-variant">{t('import.file.earlierError')}</p>
        ) : imports.data && imports.data.length > 0 ? (
          <ul className="text-body-medium flex flex-col gap-1">
            {imports.data.map((r) => (
              <li key={r.id}>{t('import.file.earlierRow', { at: formatTime(r.created_at, i18n.language), entries: r.entry_count, rows: r.row_count })}</li>
            ))}
          </ul>
        ) : (
          <p className="text-body-medium text-on-surface-variant">{imports.isPending ? t('state.loading') : t('import.file.earlierNone')}</p>
        )}
      </section>
    </>
  );
}

/** Step 2: the header line, the mode of the amounts, the decimal sign and a column for each field, from the header of the file. */
export function ColumnsStep({
  draft,
  change,
  columns,
  need,
  lost,
  onHeaderLine,
}: {
  draft: ImportDraft;
  change: Change;
  columns: string[] | null;
  /** The fields to mark, with the i18n key of what is wrong. */
  need: { field: ImportColumnField; key: string }[];
  /** Fields whose column of the draft the header of the file lacks. */
  lost: readonly ImportColumnField[];
  onHeaderLine: (n: number) => void;
}) {
  const { t } = useTranslation();
  const options = choosable(columns ?? []);
  const required = new Set<ImportColumnField>(['date', 'text', 'amount', 'income', 'expense']);
  const setColumn = (f: ImportColumnField, v: string) => change((d) => ({ ...d, columns: { ...d.columns, [f]: v } }));
  // The field may be empty while typing ("1" to "2"); only a line from 1 to 100 counts, leaving it brings the last one back.
  const [line, setLine] = useState(String(draft.header_line));
  useEffect(() => setLine((l) => (Number(l) === draft.header_line ? l : String(draft.header_line))), [draft.header_line]);
  return (
    <>
      <Field label={t('import.columns.headerLine')} hint={t('import.columns.headerLineHint')}>
        <Input
          type="number"
          inputMode="numeric"
          min={1}
          max={100}
          className="max-w-32"
          value={line}
          onChange={(e) => {
            setLine(e.target.value);
            const n = Number(e.target.value);
            if (e.target.value.trim() !== '' && Number.isInteger(n) && n >= 1 && n <= 100) onHeaderLine(n);
          }}
          onBlur={() => setLine(String(draft.header_line))}
        />
      </Field>
      {columns === null ? (
        <p className="text-body-medium text-on-surface-variant" role="status">
          {t('import.columns.reading')}
        </p>
      ) : (
        <p className="text-body-medium" data-import-columns="">
          {t('import.columns.found', { count: options.length })}{' '}
          {options.map((c, i) => (
            <span key={c}>
              {i > 0 && ', '}
              <bdi className="wrap-anywhere">{c}</bdi>
            </span>
          ))}
        </p>
      )}
      <Choice
        legend={t('import.columns.mode')}
        value={draft.amount_mode}
        onChange={(m) => change((d) => ({ ...d, amount_mode: m }))}
        options={[
          { value: 'signed', label: t('import.columns.signed'), hint: t('import.columns.signedExample') },
          { value: 'split', label: t('import.columns.split'), hint: t('import.columns.splitExample') },
        ]}
      />
      <Choice
        legend={t('import.columns.decimal')}
        value={draft.decimal}
        onChange={(v) => change((d) => ({ ...d, decimal: v }))}
        options={[
          { value: ',', label: t('import.columns.comma'), hint: t('import.columns.commaExample') },
          { value: '.', label: t('import.columns.point'), hint: t('import.columns.pointExample') },
        ]}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        {usedFields(draft).map((f) => {
          const problem = need.find((n) => n.field === f);
          const value = draft.columns[f];
          const error = problem
            ? t(problem.key)
            : lost.includes(f) && value === ''
              ? t('import.columns.lost', { field: t(`import.field.${f}`) })
              : undefined;
          return (
            <Field key={f} label={t(`import.field.${f}`)} hint={t(`import.columns.hint.${f}`)} error={error}>
              <Select value={value} onChange={(e) => setColumn(f, e.target.value)}>
                <option value="">{t(required.has(f) ? 'import.columns.choose' : 'import.columns.none')}</option>
                {/* The column of the draft even before the header is read: the field shows what the draft holds. */}
                {value !== '' && !options.includes(value) && <option value={value}>{isolate(value)}</option>}
                {options.map((c) => (
                  <option key={c} value={c}>
                    {isolate(c)}
                  </option>
                ))}
              </Select>
            </Field>
          );
        })}
      </div>
      <HelpLink href={`${IMPORT_MAP_HELP}#spalten`} label={t('import.help.columns')} className="-ms-3 self-start" />
    </>
  );
}

/** Step 3: one account for every row, or an active account for each text of the column account. */
export function AccountsStep({
  draft,
  change,
  preview,
  accounts,
  need,
}: {
  draft: ImportDraft;
  change: Change;
  preview: ImportPreview | null;
  accounts: readonly Account[];
  need: boolean;
}) {
  const { t } = useTranslation();
  const label = (a: Account) => t('ledger.accountChip', { code: a.code, name: a.name });
  const help = <HelpLink href={`${IMPORT_MAP_HELP}#konten`} label={t('import.help.accounts')} className="-ms-3 self-start" />;
  if (draft.columns.account === '') {
    return (
      <>
        <p className="text-body-medium">{t('import.accounts.oneText')}</p>
        <Field label={t('import.accounts.one')} error={need && !draft.account_id ? t('import.accounts.need') : undefined}>
          <Select value={draft.account_id} onChange={(e) => change((d) => ({ ...d, account_id: e.target.value }))}>
            <option value="">{t('import.columns.choose')}</option>
            {accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {label(a)}
              </option>
            ))}
          </Select>
        </Field>
        {help}
      </>
    );
  }
  if (!preview) {
    return (
      <p className="text-body-medium text-on-surface-variant" role="status">
        {t('import.accounts.reading')}
      </p>
    );
  }
  if (preview.values.accounts.length === 0) {
    return (
      <>
        <Alert variant="destructive" role="alert" data-import-accounts-empty="">
          <AlertDescription>{t('import.accounts.empty', { column: isolate(draft.columns.account) })}</AlertDescription>
        </Alert>
        {help}
      </>
    );
  }
  const chosen = new Map(draft.accounts);
  const set = (value: string, id: string) =>
    change((d) => ({ ...d, accounts: [...d.accounts.filter(([v]) => v !== value), ...(id ? [[value, id] as [string, string]] : [])] }));
  return (
    <>
      <p className="text-body-medium">{t('import.accounts.manyText')}</p>
      <ul className="flex flex-col gap-3">
        {preview.values.accounts.map((v) => (
          <li key={v.value} className="border-outline-variant rounded-medium border p-3">
            <p className="text-title-small wrap-anywhere">
              <bdi>{v.value}</bdi>
              <span className="text-body-medium text-on-surface-variant">{t('import.rows', { count: v.count })}</span>
            </p>
            <Field
              label={t('import.accounts.for', { value: isolate(v.value) })}
              error={need && !chosen.get(v.value) ? t('import.accounts.need') : undefined}
            >
              <Select value={chosen.get(v.value) ?? ''} onChange={(e) => set(v.value, e.target.value)}>
                <option value="">{t('import.columns.choose')}</option>
                {accounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {label(a)}
                  </option>
                ))}
              </Select>
            </Field>
          </li>
        ))}
      </ul>
      {help}
    </>
  );
}

/** Step 4: a target for each old category, and the text patterns in their order (the first match counts). */
export function CategoriesStep({
  draft,
  change,
  preview,
  choices,
  need,
}: {
  draft: ImportDraft;
  change: Change;
  preview: ImportPreview | null;
  choices: TargetChoices;
  need: boolean;
}) {
  const { t } = useTranslation();
  const targets = new Map(draft.categories);
  const setCategory = (value: string, target: ImportTarget | null) =>
    change((d) => ({ ...d, categories: [...d.categories.filter(([v]) => v !== value), ...(target ? [[value, target] as [string, ImportTarget]] : [])] }));
  const setPattern = (i: number, p: Partial<ImportDraft['patterns'][number]>) =>
    change((d) => ({ ...d, patterns: d.patterns.map((x, j) => (j === i ? { ...x, ...p } : x)) }));
  const move = (i: number, by: number) =>
    change((d) => {
      const list = [...d.patterns];
      const [p] = list.splice(i, 1);
      list.splice(i + by, 0, p!);
      return { ...d, patterns: list };
    });
  return (
    <>
      {draft.columns.category === '' ? (
        <p className="text-body-medium">{t('import.categories.noColumn')}</p>
      ) : !preview ? (
        <p className="text-body-medium text-on-surface-variant" role="status">
          {t('import.categories.reading')}
        </p>
      ) : (
        <section aria-labelledby="import-old-categories" className="flex flex-col gap-3">
          <h3 id="import-old-categories" className="text-title-medium">
            {t('import.categories.title')}
          </h3>
          <p className="text-body-medium">{t('import.categories.text')}</p>
          <HelpLink href={`${IMPORT_MAP_HELP}#kategorien`} label={t('import.help.categories')} className="-ms-3 self-start" />
          <ul className="flex flex-col gap-3">
            {preview.values.categories.map((v) => (
              <li key={v.value} className="border-outline-variant rounded-medium border p-3">
                <p className="text-title-small wrap-anywhere">
                  <bdi>{v.value}</bdi>
                  <span className="text-body-medium text-on-surface-variant">{t('import.rows', { count: v.count })}</span>
                </p>
                <TargetPicker name={isolate(v.value)} value={targets.get(v.value) ?? null} onChange={(x) => setCategory(v.value, x)} choices={choices} />
              </li>
            ))}
          </ul>
        </section>
      )}
      <section aria-labelledby="import-patterns" className="flex flex-col gap-3">
        <h3 id="import-patterns" className="text-title-medium">
          {t('import.patterns.title')}
        </h3>
        <p className="text-body-medium">{t('import.patterns.text')}</p>
        <HelpLink href={`${IMPORT_MAP_HELP}#textmuster`} label={t('import.help.patterns')} className="-ms-3 self-start" />
        {draft.patterns.length > 0 && (
          <ol className="flex flex-col gap-3">
            {draft.patterns.map((p, i) => (
              <li key={i} className="border-outline-variant rounded-medium flex flex-col gap-2 border p-3" data-import-pattern={i + 1}>
                <Field
                  label={t('import.patterns.contains', { n: i + 1 })}
                  hint={t('import.patterns.containsHint', { max: MAX_CONTAINS })}
                  error={need && p.contains.trim() === '' ? t('import.patterns.needText') : undefined}
                >
                  <Input value={p.contains} maxLength={MAX_CONTAINS} autoComplete="off" onChange={(e) => setPattern(i, { contains: e.target.value })} />
                </Field>
                <TargetPicker
                  name={t('import.patterns.name', { n: i + 1 })}
                  value={p.target}
                  onChange={(x) => setPattern(i, { target: x })}
                  choices={choices}
                  error={need && !complete(p.target) ? t('import.patterns.needTarget') : undefined}
                />
                <div className="flex flex-wrap gap-2">
                  <Button variant="outline" disabled={i === 0} onClick={() => move(i, -1)}>
                    <ArrowUp aria-hidden="true" />
                    {t('import.patterns.up', { n: i + 1 })}
                  </Button>
                  <Button variant="outline" disabled={i === draft.patterns.length - 1} onClick={() => move(i, 1)}>
                    <ArrowDown aria-hidden="true" />
                    {t('import.patterns.down', { n: i + 1 })}
                  </Button>
                  <Button variant="ghost" onClick={() => change((d) => ({ ...d, patterns: d.patterns.filter((_, j) => j !== i) }))}>
                    <Trash2 aria-hidden="true" />
                    {t('import.patterns.remove', { n: i + 1 })}
                  </Button>
                </div>
              </li>
            ))}
          </ol>
        )}
        <Button
          variant="outline"
          className="self-start"
          disabled={draft.patterns.length >= MAX_PATTERNS}
          onClick={() => change((d) => ({ ...d, patterns: [...d.patterns, { contains: '', target: null }] }))}
        >
          {t('import.patterns.add')}
        </Button>
      </section>
    </>
  );
}
