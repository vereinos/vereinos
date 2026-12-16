/** Errors of forms whose text is the same on every page. */
const FORM = new Set(['rate_limited', 'network', 'directory_unavailable']);

/**
 * The text key of a form error: generic, shared by all forms
 * (errors.form), or of the page (errors.<page>).
 */
export function errorKey(code: string, page = 'group'): string {
  if (code === 'generic') return 'errors.generic';
  return FORM.has(code) ? `errors.form.${code}` : `errors.${page}.${code}`;
}
