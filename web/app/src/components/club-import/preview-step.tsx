import { useId, type ReactNode } from 'react';
import { Link } from 'react-router';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { TriangleAlert } from 'lucide-react';
import { buttonVariants } from '@vereinos/ui/components/button';
import { cn } from '@vereinos/ui/lib/utils';
import { summaryClass, textLinkClass } from '@/components/text-link';
import { wrapButtonClass } from '@/components/wrap-button';
import { EXPORT_CONTACTS_PATH } from '@/lib/club-export';
import { canImport, FIELDS, isContactField, staysOff, type ContactField, type Field, type Preview } from '@/lib/club-import';
import { formatDate } from '@/lib/members';
import { cellClass, optionClass, scrollClass } from './styles';

export const confirmNamesId = 'vos-import-confirm-names';

/** Codes the preview names per row; anything else reads as "unknown". */
const ROW_CODES = [
  'required',
  'too_long',
  'invalid_chars',
  'invalid_date',
  'before_joined',
  'before_birth',
  'birth_date_hidden',
  'after_left',
  'retention_expired',
  'duplicate_in_file',
  'namesake_in_register',
  'duplicate_member',
  'invalid_id',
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
  'disabled',
  'postal_code_four_digits',
];

/** Codes of contact data that need their own text in a file. */
const FILE_CONTACT_CODES = ['member_number.duplicate_in_file', 'country.invalid', 'email.invalid', 'postal_code.invalid_chars'];
/** The codes the member form has a text for (memberFields.errors). */
const FORM_CODES = ['invalid', 'invalid_chars', 'too_long', 'taken'];

/** The text of a row error. */
function codeText(t: TFunction, field: string, code: string): string {
  if (field === 'joined_on' && code === 'required') return t('clubImport.code.requiredDate');
  if (FILE_CONTACT_CODES.includes(`${field}.${code}`)) return t(`clubImport.contactCode.${field}.${code}`);
  if (isContactField(field) && FORM_CODES.includes(code)) {
    return t(`memberFields.errors.${field}.${code}`, t('clubImport.code.unknown'));
  }
  return t(`clubImport.code.${ROW_CODES.includes(code) ? code : 'unknown'}`);
}

const fieldText = (t: TFunction, f: string) => t(`clubImport.fieldShort.${FIELDS.includes(f as Field) ? f : 'row'}`);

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
  if (p.omitted > 0) parts.push(t('clubImport.preview.part.omitted', { count: p.omitted }));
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

function Table({ head, rows, labelledBy, name }: { head: string[]; rows: ReactNode[][]; labelledBy: string; name: string }) {
  return (
    <div className={scrollClass} tabIndex={0} role="region" aria-labelledby={labelledBy}>
      <table className="min-w-full border-collapse" {...{ [`data-import-${name}`]: '' }}>
        <thead className="bg-surface-container-low">
          <tr>
            {head.map((h) => (
              <th key={h} scope="col" className={cn(cellClass, 'text-title-small')}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i} className="border-t border-outline-variant">
              {row.map((cell, j) => (
                <td key={j} className={cellClass}>
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** The names of details as a list in the language of the page. */
function useDetailList() {
  const { t, i18n } = useTranslation();
  const list = new Intl.ListFormat(i18n.language, { type: 'conjunction' });
  return (fields: readonly ContactField[]) => list.format(fields.map((f) => t(`memberFields.label.${f}`)));
}

/**
 * What the import would do: numbers, everything worth a look, changes,
 * errors. backHelps says that another answer can solve errors.
 */
export function PreviewStep({ preview, canEnable, backHelps }: { preview: Preview; canEnable: boolean; backHelps: boolean }) {
  const { t } = useTranslation();
  const changesId = useId();
  const errorsId = useId();
  const line = t('clubImport.preview.line');
  const details = useDetailList();
  const value = (label: string, v: string) => (
    <span className="block">
      <span className="text-on-surface-variant">{label}: </span>
      {v === '' ? <span className="text-on-surface-variant">{t('clubImport.preview.empty')}</span> : <span className="wrap-anywhere">{v}</span>}
    </span>
  );
  return (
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
        {preview.omitted > 0 && <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.omittedHint')}</p>}
        {preview.invalid === 0 && preview.new === 0 && preview.updated === 0 && preview.departments === 0 && (
          <p className="text-body-large">{t('clubImport.preview.nothing')}</p>
        )}
        {preview.enabling.length > 0 && (
          <p className="text-body-medium" data-import-enabling="">
            {t('clubImport.preview.enabling', { fields: details(preview.enabling) })}
          </p>
        )}
        {canImport(preview) && <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.confirmHint')}</p>}
      </section>
      <NameWarnings preview={preview} />
      <WithoutContacts preview={preview} canEnable={canEnable} />
      <CheckContacts preview={preview} />
      {preview.changes.length > 0 && (
        <section aria-labelledby={changesId} className="flex flex-col gap-2">
          <h2 id={changesId} className="text-title-medium">
            {t('clubImport.preview.changesTitle')}
          </h2>
          <p className="text-body-medium text-on-surface-variant">{t('clubImport.preview.changesIntro')}</p>
          <Table
            name="changes"
            labelledBy={changesId}
            head={[line, t('clubImport.preview.change')]}
            rows={preview.changes.map((c) => [
              c.line,
              <div key="change" className="min-w-48">
                <span className="block text-title-small">{fieldText(t, c.field)}</span>
                {value(t('clubImport.preview.old'), c.old)}
                {value(t('clubImport.preview.new'), c.new)}
              </div>,
            ])}
          />
          {preview.changesTruncated && <p className="text-body-medium">{t('clubImport.preview.changesTruncated')}</p>}
        </section>
      )}
      {preview.errors.length > 0 && (
        <section aria-labelledby={errorsId} className="flex flex-col gap-2">
          <h2 id={errorsId} className="text-title-medium">
            {t('clubImport.preview.errorsTitle')}
          </h2>
          {backHelps && (
            <p className="text-body-medium" data-import-errors-back="">
              {t('clubImport.preview.errorsBack')}
            </p>
          )}
          <p className="text-body-medium text-on-surface-variant">
            {t(backHelps ? 'clubImport.preview.errorsRest' : 'clubImport.preview.errorsIntro')}
          </p>
          <Table
            name="errors"
            labelledBy={errorsId}
            head={[line, t('clubImport.preview.problem')]}
            rows={preview.errors.map((e) => [
              e.line,
              <div key="problem" className="min-w-48">
                <span className="block text-title-small">{fieldText(t, e.field)}</span>
                <span className="block">{codeText(t, e.field, e.code)}</span>
                <span className="block wrap-anywhere text-on-surface-variant">{withoutTrailingEmpty(e.cells).join(' · ')}</span>
              </div>,
            ])}
          />
          {preview.errorsTruncated && <p className="text-body-medium">{t('clubImport.preview.truncated')}</p>}
        </section>
      )}
    </>
  );
}

/** How many entries a list shows at once. */
const LIST_START = 5;

/**
 * A list that stays short: what comes after it must not slip out of sight.
 * className gives the summary the text colour of a coloured area.
 */
function FoldedList({ items, className }: { items: { line: number; text: string }[]; className?: string }) {
  const { t } = useTranslation();
  const list = (part: typeof items) => (
    <ul className="list-disc pl-6 text-body-medium">
      {part.map((i) => (
        <li key={i.line} className="wrap-anywhere">
          {i.text}
        </li>
      ))}
    </ul>
  );
  return (
    <>
      {list(items.slice(0, LIST_START))}
      {items.length > LIST_START && (
        <details>
          <summary className={cn(summaryClass, 'underline underline-offset-4', className)}>
            {t('clubImport.preview.showAll', { count: items.length })}
          </summary>
          {list(items.slice(LIST_START))}
        </details>
      )}
    </>
  );
}

/** People the register has with another joining date: they would be there twice. */
function NameWarnings({ preview }: { preview: Preview }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  if (preview.nameWarnings.length === 0) return null;
  return (
    <section
      aria-labelledby={id}
      className="flex flex-col gap-2 rounded-large bg-error-container p-4 text-on-error-container"
      data-import-name-warnings=""
    >
      <h2 id={id} className="flex items-start gap-2 text-title-medium">
        <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        {t('clubImport.preview.names.title')}
      </h2>
      <p className="text-body-medium">{t('clubImport.preview.names.text')}</p>
      <FoldedList
        className="text-on-error-container"
        items={preview.nameWarnings.map((w) => ({
          line: w.line,
          text: t('clubImport.preview.names.row', {
            line: w.line,
            name: w.name,
            date: formatDate(w.joinedOn, i18n.language),
            register: formatDate(w.registerJoinedOn, i18n.language),
          }),
        }))}
      />
      {preview.nameWarningsTruncated && <p className="text-body-medium">{t('clubImport.preview.listTruncated')}</p>}
    </section>
  );
}

/**
 * How to add contact data later. The link leaves the wizard, which would
 * drop the file and the answers, so only the page after the import has it
 * (and ConfirmNames, where the file is the wrong one).
 */
export function ContactSteps({ preview, link = false }: { preview: Preview; link?: boolean }) {
  const { t } = useTranslation();
  const enable = staysOff(preview).length > 0 || preview.existingDisabled.some((f) => !preview.enabling.includes(f));
  return (
    <>
      <ol className="list-decimal pl-6 text-body-medium" data-import-contact-steps="">
        {enable && <li>{t('clubImport.contactSteps.enable')}</li>}
        <li>{t('clubImport.contactSteps.export')}</li>
        <li>{t('clubImport.contactSteps.fill')}</li>
        <li>{t('clubImport.contactSteps.import')}</li>
      </ol>
      {link && (
        <Link to={EXPORT_CONTACTS_PATH} className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass, 'self-start')}>
          {t('clubImport.contactSteps.toExport')}
        </Link>
      )}
    </>
  );
}

const contactRowsId = 'vos-import-contact-rows';

/** The way from the notice to ContactRows at the end of the page. */
export function ContactRowsLink({ preview }: { preview: Preview }) {
  const { t } = useTranslation();
  if (preview.contactRows.length === 0) return null;
  return (
    <a href={`#${contactRowsId}`} className={cn(textLinkClass, 'self-start')}>
      {t('clubImport.contactRows.link')}
    </a>
  );
}

/**
 * The rows whose contact data stays out, so one knows for whom to add it.
 * Up to 100, so it goes to the very end of the page, after all buttons.
 */
export function ContactRows({ preview }: { preview: Preview }) {
  const { t } = useTranslation();
  if (preview.contactRows.length === 0) return null;
  return (
    <section
      id={contactRowsId}
      tabIndex={-1}
      aria-labelledby={`${contactRowsId}-title`}
      className="flex w-full max-w-3xl flex-col gap-2 focus-visible:outline-3 focus-visible:outline-solid focus-visible:outline-ring"
    >
      <h2 id={`${contactRowsId}-title`} className="text-title-medium">
        {t('clubImport.contactRows.title')}
      </h2>
      <ul className="list-disc pl-6 text-body-medium" data-import-contact-rows="">
        {preview.contactRows.map((r) => (
          <li key={r.line} className="wrap-anywhere">
            {r.name === '' ? t('clubImport.contactRows.unnamed', { line: r.line }) : t('clubImport.contactRows.row', { line: r.line, name: r.name })}
          </li>
        ))}
      </ul>
      {preview.contactRowsTruncated && <p className="text-body-medium">{t('clubImport.preview.listTruncated')}</p>}
    </section>
  );
}

/** Contact data that stays out, the easiest way to still take it, and what follows after the import. */
function WithoutContacts({ preview, canEnable }: { preview: Preview; canEnable: boolean }) {
  const { t } = useTranslation();
  const details = useDetailList();
  const id = useId();
  if (preview.withoutContacts === 0) return null;
  const off = staysOff(preview);
  // With nothing to import there is no page after it to show the steps.
  const nothing = !canImport(preview) && preview.invalid === 0;
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2 rounded-large bg-surface-container-high p-4" data-import-without-contacts="">
      <h2 id={id} className="text-title-medium">
        {t('clubImport.preview.contacts.title', { count: preview.withoutContacts })}
      </h2>
      {off.length > 0 && (
        <p className="text-body-medium">
          {t('clubImport.preview.contacts.disabled', { count: off.length, fields: details(off) })}{' '}
          {t(canEnable ? 'clubImport.preview.contacts.turnOnBack' : 'clubImport.preview.contacts.turnOnLater')}
        </p>
      )}
      {preview.existingContacts > 0 && (
        <p className="text-body-medium">{t('clubImport.preview.contacts.existing', { count: preview.existingContacts })}</p>
      )}
      <p className="text-body-medium">
        {t('clubImport.preview.contacts.way')} {!nothing && t('clubImport.preview.contacts.after')}
      </p>
      {nothing && <ContactSteps preview={preview} />}
      <ContactRowsLink preview={preview} />
    </section>
  );
}

/**
 * The confirmation an import needs if many new rows have a name of the
 * register: most likely the person meant to change these members. The link
 * leaves the wizard, as this file is then the wrong one.
 */
export function ConfirmNames({
  count,
  checked,
  missing,
  onChange,
}: {
  count: number;
  checked: boolean;
  missing: boolean;
  onChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-1 rounded-large bg-surface-container-high p-4" data-import-confirm-names="">
      <label className={optionClass}>
        <input
          id={confirmNamesId}
          type="checkbox"
          name={confirmNamesId}
          required
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
          aria-invalid={missing || undefined}
          aria-describedby={`${missing ? `${confirmNamesId}-error ` : ''}${confirmNamesId}-hint`}
          className="size-5 shrink-0 accent-primary"
        />
        <span className="min-w-0 py-2 break-words">{t('clubImport.confirmNames.label', { count })}</span>
      </label>
      {missing && (
        <p id={`${confirmNamesId}-error`} className="mb-2 px-3 text-body-small text-error">
          {t('clubImport.confirmNames.required')}
        </p>
      )}
      <p id={`${confirmNamesId}-hint`} className="px-3 text-body-medium text-on-surface-variant">
        {t('clubImport.confirmNames.hint')}
      </p>
      <Link to={EXPORT_CONTACTS_PATH} className={cn(buttonVariants({ variant: 'outline' }), wrapButtonClass, 'mx-3 mt-2 self-start')}>
        {t('clubImport.contactSteps.toExport')}
      </Link>
    </div>
  );
}

/** Values a spreadsheet may have damaged, and addresses the import does not split. */
function CheckContacts({ preview }: { preview: Preview }) {
  const { t } = useTranslation();
  const id = useId();
  const { checkPhones, numberHint, combinedAddress } = preview;
  if (checkPhones.length === 0 && !numberHint && combinedAddress === 0) return null;
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3 rounded-large bg-surface-container-high p-4" data-import-check="">
      <h2 id={id} className="text-title-medium">
        {t('clubImport.preview.check.title')}
      </h2>
      {numberHint && (
        <p className="text-body-medium" data-import-number-hint="">
          {t('clubImport.preview.check.numbers')}
        </p>
      )}
      {combinedAddress > 0 && (
        <p className="text-body-medium" data-import-combined="">
          {t('clubImport.preview.check.combined', { count: combinedAddress })}
        </p>
      )}
      {checkPhones.length > 0 && (
        <div className="flex flex-col gap-1 text-body-medium" data-import-phones="">
          <p>{t('clubImport.preview.check.phones')}</p>
          <FoldedList
            items={checkPhones.map((r) => ({ line: r.line, text: t('clubImport.preview.check.phoneRow', { line: r.line, phone: r.phone }) }))}
          />
          {preview.checkPhonesTruncated && <p>{t('clubImport.preview.listTruncated')}</p>}
        </div>
      )}
    </section>
  );
}
