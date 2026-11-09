import { detectLanguage, type Language } from '@vereinos/ui/lib/languages';
import type de from './locales/de.json';

export type { Language } from '@vereinos/ui/lib/languages';
export type MessageKey = keyof typeof de;
// Other languages may add plural forms such as _few.
type Messages = Partial<Record<string, string>>;

/**
 * The languages the bar offers. Maintained by hand: a language joins once
 * scripts/i18ncheck reports at least 90 % coverage (CONTRIBUTING.md).
 */
export const OFFERED: readonly Language[] = ['de', 'en'];

// Eager: the bar is a classic script and cannot load chunks; all texts are small.
const files = import.meta.glob<Messages>('./locales/*.json', { eager: true, import: 'default' });

export const MESSAGES = Object.fromEntries(
  Object.entries(files).map(([path, messages]) => [path.slice('./locales/'.length, -'.json'.length), messages]),
) as { [L in Language]: L extends 'de' | 'en' ? Record<MessageKey, string> : Messages };

/** Language of the bar: its lang attribute, else <html lang>, else English. */
export function languageOf(el: Element): Language {
  const tag = el.getAttribute('lang') || document.documentElement.lang;
  return detectLanguage(tag ? [tag] : [], OFFERED);
}

/** The text of key in lang, else in English, else in German; empty texts count as missing. */
function text(lang: Language, key: string): string | undefined {
  for (const lng of [lang, 'en', 'de'] as const) {
    const value = (MESSAGES[lng] as Messages)[key];
    if (value) return value;
  }
  return undefined;
}

function fill(text: string, vars: Record<string, string | number>): string {
  return text.replace(/\{\{\s*(\w+)\s*\}\}/g, (whole, name: string) => (name in vars ? String(vars[name]) : whole));
}

/** The message for key, with {{name}} placeholders filled in. */
export function translate(lang: Language, key: MessageKey, vars: Record<string, string | number> = {}): string {
  return fill(text(lang, key) ?? key, vars);
}

/** Keys with a plural form: <base>_one, <base>_other and the other CLDR forms a language needs. */
export type PluralBase = 'notificationsUnread' | 'inboxUnread' | 'chatUnread';

/**
 * The plural text for count. It comes from the first of lang, English and
 * German that has the text, with that language's plural rules; a form the
 * language lacks (e.g. _few) falls back to its _other.
 */
export function plural(lang: Language, base: PluralBase, count: number): string {
  for (const lng of [lang, 'en', 'de'] as const) {
    const messages: Messages = MESSAGES[lng];
    const other = messages[`${base}_other`];
    if (!other) continue;
    const form = messages[`${base}_${new Intl.PluralRules(lng).select(count)}`];
    return fill(form || other, { count });
  }
  return translate(lang, `${base}_other`, { count });
}
