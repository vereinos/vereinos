import { useId, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Sparkles } from 'lucide-react';
import { Select } from '@vereinos/ui/components/select';
import { cn } from '@vereinos/ui/lib/utils';
import { type Preview } from '@/lib/club-import';
import { cellClass, scrollClass } from './styles';

/**
 * The sheet of a workbook, a column per field, and the first rows of the
 * file. Which fields there are, their names and hints come from the
 * caller; children stand between sheet and fields. Fields of a group stand
 * together under its title, where the first of them would be.
 */
export function MappingStep<F extends string>({
  fields,
  required,
  hints,
  groups = [],
  label,
  preview,
  note,
  mapping,
  suggested,
  error,
  invalid,
  busy,
  onColumn,
  onSheet,
  children,
}: {
  fields: readonly F[];
  required: readonly F[];
  hints: Partial<Record<F, string>>;
  groups?: readonly { key: string; title: string; hint: string; fields: readonly F[] }[];
  label: (field: F) => string;
  preview: Pick<Preview, 'sheets' | 'sheet' | 'header' | 'sample'>;
  /** Below the fields; "" for none. */
  note: string;
  mapping: Partial<Record<F, string>>;
  /** Fields the AI filled. */
  suggested: ReadonlySet<F>;
  error: string;
  /** The field the error is about, if it is not simply an empty required one. */
  invalid?: F;
  busy: boolean;
  onColumn: (field: F, header: string) => void;
  onSheet: (sheet: number) => void;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const ids = { sheet: useId(), sheetHint: useId(), sample: useId(), error: useId() };
  const headers = preview.header.filter((h) => h !== '');
  const column = (field: F) => {
    const isRequired = required.includes(field);
    const id = `vos-import-map-${field}`;
    const byAI = suggested.has(field);
    return (
      <div key={field} className="flex flex-col gap-1">
        <label htmlFor={id} className="text-body-large">
          {label(field)}
          {isRequired && <span className="text-on-surface-variant"> ({t('clubImport.mapping.required')})</span>}
        </label>
        <Select
          id={id}
          name={id}
          value={mapping[field] ?? ''}
          onChange={(e) => onColumn(field, e.target.value)}
          aria-describedby={[hints[field] && `${id}-hint`, byAI && `${id}-ai`, error && field === invalid && ids.error].filter(Boolean).join(' ') || undefined}
          aria-required={isRequired || undefined}
          aria-invalid={(error && (field === invalid || (isRequired && !mapping[field]))) || undefined}
        >
          <option value="">{t('clubImport.mapping.none')}</option>
          {headers.map((h) => (
            <option key={h} value={h}>
              {h}
            </option>
          ))}
        </Select>
        {hints[field] && (
          <p id={`${id}-hint`} className="text-body-small text-on-surface-variant">
            {hints[field]}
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
  };
  return (
    <>
      {preview.sheets.length > 1 && (
        <div className="flex flex-col gap-1">
          <label htmlFor={ids.sheet} className="text-body-large">
            {t('clubImport.sheet.label')}
          </label>
          <Select
            id={ids.sheet}
            name="vos-import-sheet"
            value={preview.sheet}
            onChange={(e) => onSheet(Number(e.target.value))}
            aria-describedby={ids.sheetHint}
            aria-disabled={busy || undefined}
            data-import-sheet=""
          >
            {preview.sheets.map((name, i) => (
              <option key={i} value={i}>
                {name || t('clubImport.sheet.unnamed', { number: i + 1 })}
              </option>
            ))}
          </Select>
          <p id={ids.sheetHint} className="text-body-small text-on-surface-variant">
            {t('clubImport.sheet.hint')}
          </p>
        </div>
      )}
      {children}
      <div className="flex flex-col gap-4">
        {fields.map((field) => {
          const group = groups.find((g) => g.fields.includes(field));
          if (!group) return column(field);
          if (group.fields[0] !== field) return null;
          const hintId = `vos-import-group-${group.key}-hint`;
          return (
            <fieldset key={field} aria-describedby={hintId} className="flex min-w-0 flex-col gap-4 rounded-large border border-outline-variant p-4" data-import-group={group.key}>
              <legend className="px-1 text-title-medium wrap-anywhere">{group.title}</legend>
              <p id={hintId} className="text-body-medium text-on-surface-variant">
                {group.hint}
              </p>
              {group.fields.map(column)}
            </fieldset>
          );
        })}
        {note && <p className="text-body-medium text-on-surface-variant">{note}</p>}
        {error && (
          <p id={ids.error} className="text-body-small text-error">
            {error}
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
  );
}
