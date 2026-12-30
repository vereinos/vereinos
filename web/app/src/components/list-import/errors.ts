import type { TFunction } from 'i18next';
import { fieldOf, nameIn, partOf, type ListInfo, type ListRowError } from '@/lib/list-import';

const ROW_CODES = ['invalid_date', 'duplicate_row', 'name_differs'];

/** "Line 7, handler: …": where the error is, what is wrong and what to do. */
export function rowErrorText(t: TFunction, l: ListInfo, e: ListRowError, lang: string): string {
  const field = fieldOf(l, e.field);
  const text = codeText(t, l, e, lang);
  return field
    ? t('listImport.row.field', { line: e.line, field: nameIn(field.name, lang, field.key), text })
    : t('listImport.row.whole', { line: e.line, text });
}

function codeText(t: TFunction, l: ListInfo, e: ListRowError, lang: string): string {
  const field = fieldOf(l, e.field);
  const part = field ? partOf(field, e.field) : null;
  const { value } = e;
  const noNumber = l.members?.numbers === false ? 'NoNumber' : '';
  if (e.code === 'module') {
    const message = nameIn(e.message, lang);
    return message ? t('listImport.code.module', { module: nameIn(l.moduleName, lang, l.module), message }) : t('listImport.code.unknown');
  }
  if (e.code === 'required') {
    if (part === 'given_name' || part === 'family_name') return t(`listImport.code.required_${part}`);
    return t(field?.type === 'member' ? `listImport.code.required_member${noNumber}` : 'listImport.code.required');
  }
  if (e.code === 'too_long') return t('listImport.code.too_long', { max: field?.maxLength ?? 0 });
  if (e.code === 'member_not_found') {
    if (part !== 'number') return t('listImport.code.not_found_name', { value });
    // A spreadsheet drops leading zeros of a number.
    return /^[1-9][0-9]*$/.test(value)
      ? t('listImport.code.not_found_digits', { value, zeros: `00${value}` })
      : t('listImport.code.not_found_number', { value });
  }
  if (e.code === 'member_ambiguous') return t(`listImport.code.member_ambiguous${noNumber}`, { value });
  return t(`listImport.code.${ROW_CODES.includes(e.code) ? e.code : 'unknown'}`, { value });
}
