import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { FILE_ACCEPT, isWorkbook, SEPARATORS, type Separator } from '@/lib/club-import';
import { legendClass, optionClass } from './styles';

const SEP_KEYS: Record<Separator, string> = { '': 'auto', ';': 'semicolon', ',': 'comma', '\t': 'tab' };

/** The file and, for CSV, its separator. again asks for the file of a stored state. */
export function FileStep({
  file,
  error,
  again,
  sep,
  notice,
  hint,
  onFile,
  onSep,
}: {
  file: File | null;
  error: string;
  again: boolean;
  sep: Separator;
  /** Above the file; null for none. */
  notice: string | null;
  /** Limits, and where the file goes. */
  hint: string;
  onFile: (file: File | null) => void;
  onSep: (sep: Separator) => void;
}) {
  const { t } = useTranslation();
  const ids = { file: useId(), fileHint: useId(), error: useId() };
  return (
    <>
      {again && <p className="text-body-large">{t('clubImport.file.again')}</p>}
      {notice && <p className="text-body-medium text-on-surface-variant">{notice}</p>}
      <div className="flex flex-col gap-2">
        <label htmlFor={ids.file} className="text-title-small text-on-surface-variant">
          {t('clubImport.file.label')}
        </label>
        <input
          id={ids.file}
          type="file"
          name="vos-import-file"
          accept={FILE_ACCEPT}
          onChange={(e) => onFile(e.target.files?.[0] ?? null)}
          aria-describedby={error ? `${ids.fileHint} ${ids.error}` : ids.fileHint}
          aria-invalid={error ? true : undefined}
          className="min-h-12 max-w-full text-body-large file:mr-3 file:min-h-12 file:rounded-full file:border file:border-outline file:bg-transparent file:px-6 file:text-label-large file:text-primary"
        />
        <p id={ids.fileHint} className="text-body-medium text-on-surface-variant">
          {hint}
        </p>
        {/* Always rendered: a live region inserted together with its text is often not announced. */}
        <p role="status" className="text-body-large wrap-anywhere empty:hidden" data-import-file="">
          {file && !error ? t('clubImport.file.chosen', { name: file.name }) : ''}
        </p>
        {error && (
          <p id={ids.error} className="text-body-small text-error">
            {error}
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
                checked={sep === s}
                onChange={() => onSep(s)}
                className="size-5 shrink-0 accent-primary"
              />
              {t(`clubImport.sep.${SEP_KEYS[s]}`)}
            </label>
          ))}
        </fieldset>
      )}
    </>
  );
}
