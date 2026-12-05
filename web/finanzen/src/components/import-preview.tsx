import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { formatDay } from '@/lib/format';
import type { ImportDraft } from '@/lib/import-draft';
import { assignLines, complete, counts, IMPORT_MAP_HELP, type PreviewLine, previewLines, rowErrors, rowErrorText } from '@/lib/import';
import { formatSigned } from '@/lib/money';
import { categoryName } from '@/lib/names';
import { useWide } from '@/lib/wide';
import type { Account, Category, ImportItem, ImportPreview, ImportRowError, ImportTarget } from '@/types';
import { Check } from './check';
import { TargetPicker, type TargetChoices } from './import-target';
import { HelpLink } from './page';
import type { Change } from './import-steps';

type Categories = ReadonlyMap<string, Category>;
type Accounts = ReadonlyMap<string, Account>;

/** How many lines show at first; "Weitere zeigen" adds as many. */
const PAGE = 100;

/** Where a row went, in words: the category with its area, a transfer with the other account, or skipped. */
function targetText(t: TFunction, lang: string, it: ImportItem, cats: Categories, accounts: Accounts): string {
  if (it.kind === 'TRANSFER_IN' || it.kind === 'TRANSFER_OUT') {
    const other = it.counter_account_id ? accounts.get(it.counter_account_id) : undefined;
    return other ? t('import.preview.transferTo', { code: other.code }) : t('import.target.transfer');
  }
  const c = it.category_id ? cats.get(it.category_id) : undefined;
  return t('import.preview.category', { name: c ? categoryName(c, lang) : '', area: it.area ? t(`area.name.${it.area}`) : '' });
}

function targetName(t: TFunction, lang: string, target: ImportTarget, cats: Categories): string {
  if ('skip' in target) return t('import.target.skip');
  if ('transfer' in target) return t('import.target.transfer');
  const c = cats.get(target.category_id);
  return c ? categoryName(c, lang) : '';
}

/**
 * Step 5: the numbers, every line with its target and the rule that gave
 * it or its errors ("Zeile 27 · Kategorie: …"), a filter "nur Fehler",
 * and lines marked by hand that get one target together (lines of the
 * mapping). Cards below 840 px, a table above.
 */
export function PreviewStep({
  draft,
  change,
  preview,
  errors,
  errorCount,
  choices,
  categories,
  accounts,
}: {
  draft: ImportDraft;
  change: Change;
  preview: ImportPreview;
  /** The errors to show: those of the preview, or of import_invalid. */
  errors: ImportRowError[];
  errorCount: number;
  choices: TargetChoices;
  categories: Categories;
  accounts: Accounts;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const wide = useWide();
  const shownErrors = rowErrors(errors);
  const [onlyErrors, setOnlyErrors] = useState(shownErrors.length > 0);
  // The last error solved: the filter would leave an empty list, so every line shows again.
  const noErrors = shownErrors.length === 0;
  useEffect(() => {
    if (noErrors) setOnlyErrors(false);
  }, [noErrors]);
  const [marked, setMarked] = useState<ReadonlySet<number>>(new Set());
  const [target, setTarget] = useState<ImportTarget | null>(null);
  const [limit, setLimit] = useState(PAGE);
  // The list stays while the new preview runs: after a change the focus goes to the heading, the result is announced.
  const heading = useRef<HTMLHeadingElement>(null);
  const [said, setSaid] = useState('');
  const n = counts(preview);
  // The errors of the accounts belong to the step of the end balances.
  const rowCount = errorCount - (errors.length - shownErrors.length);
  // The server lists at most 200 errors.
  const truncated = errorCount > errors.length;
  const all = previewLines(preview, shownErrors);
  const lines = onlyErrors ? all.filter((l) => l.errors.length > 0) : all;
  const shown = lines.slice(0, limit);
  const fileErrors = shownErrors.filter((e) => e.line === 0);
  const toggle = (line: number, on: boolean) =>
    setMarked((m) => {
      const next = new Set(m);
      if (on) next.add(line);
      else next.delete(line);
      return next;
    });
  const assign = () => {
    if (!complete(target) || marked.size === 0) return;
    change((d) => ({ ...d, lines: assignLines(d.lines, [...marked], target) }));
    setSaid(t('import.preview.assigned', { count: marked.size }));
    setMarked(new Set());
    setTarget(null);
    heading.current?.focus();
  };
  const ungroup = (i: number) => {
    change((d) => ({ ...d, lines: d.lines.filter((_, j) => j !== i) }));
    setSaid(t('import.preview.ungrouped', { n: i + 1 }));
    heading.current?.focus();
  };

  const detail = (l: PreviewLine) => {
    if (l.errors.length > 0) {
      return (
        <ul className="text-error flex flex-col">
          {l.errors.map((e, i) => (
            <li key={i}>{rowErrorText(t, e)}</li>
          ))}
        </ul>
      );
    }
    if (l.skipped) return <span className="text-on-surface-variant">{t(`import.skipped.${l.skipped}`)}</span>;
    if (!l.item) return null;
    return (
      <span>
        {targetText(t, lang, l.item, categories, accounts)}
        <span className="text-on-surface-variant">{` · ${t(`import.rule.${l.item.rule}`, { n: (l.item.pattern_index ?? 0) + 1 })}`}</span>
      </span>
    );
  };
  const amount = (it: ImportItem) => formatSigned(it.kind === 'OUT' || it.kind === 'TRANSFER_OUT' ? -it.amount_cents : it.amount_cents, lang);
  const mark = (l: PreviewLine) => <Check label={t('import.preview.line', { line: l.line })} checked={marked.has(l.line)} onChange={(on) => toggle(l.line, on)} />;

  return (
    <>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1" data-import-counts="">
        <dt className="text-on-surface-variant">{t('import.preview.entries')}</dt>
        <dd>{t('import.preview.entriesValue', { count: n.entries, transfers: n.transfers })}</dd>
        <dt className="text-on-surface-variant">{t('import.preview.skippedLabel')}</dt>
        <dd>{n.skipped}</dd>
        <dt className="text-on-surface-variant">{t('import.preview.errorsLabel')}</dt>
        <dd className={rowCount > 0 ? 'text-error' : undefined}>{rowCount}</dd>
      </dl>
      {truncated && <p className="text-body-medium">{t('import.preview.moreErrors', { count: errorCount })}</p>}
      {fileErrors.map((e, i) => (
        <Alert key={i} variant="destructive" role="alert">
          <AlertDescription>{rowErrorText(t, e)}</AlertDescription>
        </Alert>
      ))}
      {rowCount > 0 && <p className="text-body-medium">{t('import.preview.lineHint')}</p>}
      <Check label={t('import.preview.onlyErrors')} checked={onlyErrors} onChange={setOnlyErrors} />

      <section aria-labelledby="import-marked" className="bg-surface-container-low border-outline-variant rounded-large flex flex-col gap-2 border p-3">
        <h3 id="import-marked" ref={heading} tabIndex={-1} className="text-title-medium">
          {t('import.preview.markedTitle', { count: marked.size })}
        </h3>
        <p className="text-body-medium">{t('import.preview.markedText')}</p>
        <TargetPicker name={t('import.preview.markedName')} value={target} onChange={setTarget} choices={choices} />
        <Button className="self-start whitespace-normal" disabled={marked.size === 0 || !complete(target)} onClick={assign}>
          {marked.size === 0 ? t('import.preview.markFirst') : t('import.preview.assign', { count: marked.size })}
        </Button>
        <p className="text-body-medium" role="status" data-import-said="">
          {said}
        </p>
        {draft.lines.length > 0 && (
          <ul className="flex flex-col gap-1" aria-label={t('import.preview.groups')}>
            {draft.lines.map((g, i) => (
              <li key={i} className="flex flex-wrap items-center gap-2">
                <span className="text-body-medium">{t('import.preview.group', { lines: g.lines.join(', '), target: targetName(t, lang, g.target, categories) })}</span>
                <Button variant="ghost" onClick={() => ungroup(i)}>
                  {t('import.preview.ungroup', { n: i + 1 })}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <HelpLink href={`${IMPORT_MAP_HELP}#markieren`} label={t('import.help.marked')} className="-ms-3 self-start" />
      </section>

      {lines.length === 0 ? (
        <p className="text-body-medium">{t(onlyErrors ? 'import.preview.noErrors' : 'import.preview.noLines')}</p>
      ) : wide ? (
        <div className="overflow-x-auto">
          <table className="text-body-medium w-full border-collapse" aria-label={t('import.preview.tableLabel')}>
            <thead>
              <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
                <th scope="col" className="p-2 text-start">
                  {t('import.preview.colLine')}
                </th>
                <th scope="col" className="p-2 text-start">
                  {t('import.preview.colDay')}
                </th>
                <th scope="col" className="p-2 text-start">
                  {t('import.preview.colText')}
                </th>
                <th scope="col" className="p-2 text-end">
                  {t('import.preview.colAmount')}
                </th>
                <th scope="col" className="p-2 text-start">
                  {t('import.preview.colTarget')}
                </th>
              </tr>
            </thead>
            <tbody>
              {shown.map((l) => (
                <tr key={l.line} className="border-outline-variant border-b align-top" data-import-line={l.line}>
                  <td className="p-2">{mark(l)}</td>
                  <td className="p-2 whitespace-nowrap">{l.item ? formatDay(l.item.booked_on, lang) : ''}</td>
                  <td className="p-2 wrap-anywhere">{l.item && <bdi>{l.item.text}</bdi>}</td>
                  <td className="p-2 text-end whitespace-nowrap">{l.item ? amount(l.item) : ''}</td>
                  <td className="p-2">{detail(l)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <ul className="flex flex-col gap-2">
          {shown.map((l) => (
            <li key={l.line} className="border-outline-variant text-body-medium rounded-medium flex flex-col gap-1 border p-3" data-import-line={l.line}>
              {mark(l)}
              {l.item && (
                <p className="wrap-anywhere">
                  {`${formatDay(l.item.booked_on, lang)} · ${amount(l.item)} · `}
                  <bdi>{l.item.text}</bdi>
                </p>
              )}
              {detail(l)}
            </li>
          ))}
        </ul>
      )}
      {lines.length > limit && (
        <Button variant="outline" className="self-start" onClick={() => setLimit(limit + PAGE)}>
          {t('import.preview.more', { count: lines.length - limit })}
        </Button>
      )}
      <HelpLink href={`${IMPORT_MAP_HELP}#fehler`} label={t('import.help.errors')} className="-ms-3 self-start" />
    </>
  );
}
