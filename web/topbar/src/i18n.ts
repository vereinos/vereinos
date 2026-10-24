import de from './locales/de.json';
import en from './locales/en.json';

export const LANGUAGES = ['de', 'en'] as const;
export type Language = (typeof LANGUAGES)[number];
export type MessageKey = keyof typeof de;

export const MESSAGES: Record<Language, Record<MessageKey, string>> = { de, en };

/** Language of the bar: its lang attribute, else <html lang>, else German. */
export function languageOf(el: Element): Language {
  const raw = (el.getAttribute('lang') || document.documentElement.lang || '').toLowerCase();
  const base = raw.split('-')[0];
  return (LANGUAGES as readonly string[]).includes(base ?? '') ? (base as Language) : 'de';
}

/** The message for key, with {name} placeholders filled in. */
export function translate(lang: Language, key: MessageKey, vars: Record<string, string | number> = {}): string {
  const text = MESSAGES[lang][key] ?? MESSAGES.de[key];
  return text.replace(/\{(\w+)\}/g, (whole, name: string) => (name in vars ? String(vars[name]) : whole));
}

/** Keys with a plural form: <base>_one and <base>_other. */
export type PluralBase = 'notificationsUnread' | 'inboxUnread' | 'chatUnread';

export function plural(lang: Language, base: PluralBase, count: number): string {
  const form = new Intl.PluralRules(lang).select(count) === 'one' ? 'one' : 'other';
  return translate(lang, `${base}_${form}`, { count });
}
