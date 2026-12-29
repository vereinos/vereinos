import { useId, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { TriangleAlert } from 'lucide-react';
import { Button } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { cellClass, scrollClass } from '@/components/club-import/styles';
import { wrapButtonClass } from '@/components/wrap-button';
import { allThere, canSaveList, fieldOf, nameIn, type ListInfo, type ListMapping, type ListPreview, type ListRowError } from '@/lib/list-import';
import { rowErrorText } from './errors';

const boxClass = 'flex flex-col gap-3 rounded-large bg-surface-container-low p-4';

/**
 * What goes to the module: every mapped column with its field, the columns
 * of one member together because they become one identifier, and what
 * stays. A text column goes out as it is, so it is marked, with one
 * reminder of what must not be in it.
 */
export function OutStep({ list: l, header, mapping }: { list: ListInfo; header: string[]; mapping: ListMapping }) {
  const { t, i18n } = useTranslation();
  const ids = { out: useId(), stays: useId() };
  const lang = i18n.language;
  const module = nameIn(l.moduleName, lang, l.module);
  // In the order of the file, as the person knows it.
  const out: { field: ListInfo['fields'][number]; columns: string[] }[] = [];
  const stays: { h: string; i: number }[] = [];
  header.forEach((h, i) => {
    const target = Object.keys(mapping).find((k) => h !== '' && mapping[k] === h);
    const field = target === undefined ? undefined : fieldOf(l, target);
    const same = out.find((o) => o.field === field);
    if (!field) stays.push({ h, i });
    else if (same) same.columns.push(h);
    else out.push({ field, columns: [h] });
  });
  const quoted = (columns: string[]) => new Intl.ListFormat(lang, { type: 'conjunction' }).format(columns.map((name) => t('listImport.hint.quoted', { name })));
  return (
    <>
      <section aria-labelledby={ids.out} className={boxClass} data-import-out="">
        <h2 id={ids.out} className="text-title-medium wrap-anywhere">
          {t('listImport.out.goes', { module })}
        </h2>
        {out.some((o) => o.field.type === 'text') && (
          <p className="flex items-start gap-2 rounded-medium bg-tertiary-container p-3 text-body-medium text-on-tertiary-container" data-import-out-warning="">
            <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
            {t('listImport.out.textWarning')}
          </p>
        )}
        <ul className="flex flex-col gap-3">
          {out.map(({ columns, field }) => (
            <li key={field.key} className="flex flex-col items-start gap-1 border-t border-outline-variant pt-3" data-import-out-column={columns.join(', ')}>
              <span className="text-body-large wrap-anywhere">
                {t('listImport.out.column', { count: columns.length, columns: quoted(columns), field: nameIn(field.name, lang, field.key) })}
              </span>
              {field.type === 'text' && (
                <span className="rounded-small bg-tertiary-container px-2 py-0.5 text-label-large text-on-tertiary-container" data-import-out-text="">
                  {t('listImport.out.mark')}
                </span>
              )}
              {field.type === 'member' && <span className="text-body-medium text-on-surface-variant">{t('listImport.out.member')}</span>}
            </li>
          ))}
        </ul>
        <p className="text-body-medium text-on-surface-variant">{t('listImport.out.more')}</p>
      </section>
      <section aria-labelledby={ids.stays} className={boxClass} data-import-stays="">
        <h2 id={ids.stays} className="text-title-medium">
          {t('listImport.out.stays')}
        </h2>
        {stays.length === 0 ? (
          <p className="text-body-medium">{t('listImport.out.staysNone')}</p>
        ) : (
          <ul className="list-disc ps-5 text-body-large">
            {stays.map(({ h, i }) => (
              <li key={i} className="wrap-anywhere">
                {h || t('listImport.out.unnamed', { number: i + 1 })}
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

/** So many entries of a list show at once. */
const SHORT = 20;

function RowErrors({ list: l, errors, truncated, title, name, children }: {
  list: ListInfo;
  errors: ListRowError[];
  truncated: boolean;
  title: string;
  name: string;
  children?: ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const [all, setAll] = useState(false);
  const shown = all ? errors : errors.slice(0, SHORT);
  return (
    <section aria-labelledby={id} className="flex flex-col items-start gap-2">
      <h2 id={id} className="text-title-medium">
        {title}
      </h2>
      {children}
      <ul className="flex list-disc flex-col gap-2 ps-5 text-body-large" {...{ [`data-import-${name}`]: '' }}>
        {shown.map((e, i) => (
          <li key={i} className="wrap-anywhere">
            {rowErrorText(t, l, e, i18n.language)}
          </li>
        ))}
      </ul>
      {shown.length < errors.length && (
        <Button type="button" variant="outline" className={wrapButtonClass} onClick={() => setAll(true)}>
          {t('clubImport.preview.showAll', { count: errors.length })}
        </Button>
      )}
      {truncated && <p className="text-body-medium text-on-surface-variant">{t('listImport.preview.truncated', { count: errors.length })}</p>}
    </section>
  );
}

/** What the import would do: the counts, errors and hints with what to do, and the first rows with the member found. */
export function ListPreviewStep({ list: l, preview: p, mapping, note, noteId }: {
  list: ListInfo;
  preview: ListPreview;
  mapping: ListMapping;
  note: string;
  noteId: string;
}) {
  const { t, i18n } = useTranslation();
  const sampleId = useId();
  const lang = i18n.language;
  const fields = l.fields.filter((f) => f.targets.some((k) => mapping[k]));
  const cell = (s: ListPreview['sample'][number], f: ListInfo['fields'][number]) =>
    f.type === 'member' ? (s.members[f.key] ?? '') : (s.cells[p.header.indexOf(mapping[f.key]!)] ?? '');
  return (
    <>
      <section className={boxClass}>
        {note && (
          <p id={noteId} className="text-body-large" data-import-recheck="">
            {note}
          </p>
        )}
        <p className="text-body-large" data-import-summary="">
          {t('clubImport.preview.summary', {
            count: p.rows,
            parts: [
              t('clubImport.preview.part.new', { count: p.new }),
              t('clubImport.preview.part.existing', { count: p.existing }),
              t('clubImport.preview.part.invalid', { count: p.failed }),
            ].join(', '),
          })}
        </p>
        {p.existing > 0 && <p className="text-body-medium text-on-surface-variant">{t('listImport.preview.existing')}</p>}
        {allThere(p) && <p className="text-body-large">{t('listImport.preview.allThere')}</p>}
        {p.rows === 0 && <p className="text-body-large">{t('listImport.preview.empty')}</p>}
        {canSaveList(p) && <p className="text-body-medium text-on-surface-variant">{t('listImport.preview.confirm')}</p>}
      </section>
      {p.errors.length > 0 && (
        <RowErrors list={l} errors={p.errors} truncated={p.errorsTruncated} title={t('clubImport.preview.errorsTitle')} name="errors">
          <p className="text-body-medium text-on-surface-variant">{t('listImport.preview.errorsIntro')}</p>
        </RowErrors>
      )}
      {p.warnings.length > 0 && (
        <RowErrors list={l} errors={p.warnings} truncated={p.warningsTruncated} title={t('listImport.preview.warnings')} name="warnings" />
      )}
      {p.sample.length > 0 && (
        <section aria-labelledby={sampleId} className="flex flex-col gap-2">
          <h2 id={sampleId} className="text-title-medium">
            {t('listImport.preview.sample')}
          </h2>
          <div className={scrollClass} tabIndex={0} role="region" aria-labelledby={sampleId}>
            <table className="min-w-full border-collapse" data-import-sample="">
              <thead className="bg-surface-container-low">
                <tr>
                  <th scope="col" className={cn(cellClass, 'text-title-small')}>
                    {t('clubImport.preview.line')}
                  </th>
                  {fields.map((f) => (
                    <th key={f.key} scope="col" className={cn(cellClass, 'text-title-small')}>
                      {nameIn(f.name, lang, f.key)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {p.sample.map((s) => (
                  <tr key={s.line} className="border-t border-outline-variant">
                    <td className={cellClass}>{s.line}</td>
                    {fields.map((f) => (
                      <td key={f.key} className={cellClass}>
                        {cell(s, f) || '–'}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}
