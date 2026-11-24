import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n, detectLanguage, followTopbarLanguage } from './i18n';
import { ApiError } from './lib/api';
import { errorKey } from './lib/errors';
import { COLLECTION_STATES, HINT_CODES, MANDATE_STATUSES, PAY_METHODS, PERIOD_KINDS, PRINT_LANGS, REDUCTION_KINDS, SKIP_REASONS } from './types';

function keys(obj: object, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) => (typeof v === 'object' && v !== null ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`]));
}

describe('locales', () => {
  it('de and en have the same keys', () => {
    expect(keys(de).sort()).toEqual(keys(en).sort());
  });

  it('have no empty texts', () => {
    for (const [name, locale] of Object.entries({ de, en })) {
      const empty = keys(locale).filter((k) => !k.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown>)[p], locale));
      expect(empty, name).toEqual([]);
    }
  });

  it('name every kind, method and hint', () => {
    const i18n = createI18n('de');
    for (const lng of ['de', 'en']) {
      void i18n.changeLanguage(lng);
      const all = [
        ...PERIOD_KINDS.flatMap((k) => [`period.kindName.${k}`, `rates.kindName.${k}`]),
        ...REDUCTION_KINDS.map((k) => `reductions.kindName.${k}`),
        ...PAY_METHODS.map((m) => `payers.method.${m}`),
        ...SKIP_REASONS.map((r) => `collections.skip.${r}`),
        ...COLLECTION_STATES.map((s) => `collections.state.${s}`),
        ...MANDATE_STATUSES.map((s) => `mandates.status.${s}`),
        ...PRINT_LANGS.map((l) => `mandate.lang.${l}`),
      ];
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
      for (const code of HINT_CODES) expect(i18n.t(`hint.${code}`, { count: 2 }), `${lng} ${code}`).not.toContain('hint.');
    }
  });

  it('say the confirmation of the charge run as the spec does', () => {
    const t = createI18n('de').t;
    expect(t('run.confirmText', { period: '2027', count: 412, total: '24.680,00 €' })).toMatch(/^Sollstellung für 2027 anlegen: 412 Posten, 24\.680,00 €\./);
  });

  it('say the hint beside the checksum as the spec does', () => {
    expect(createI18n('de').t('collections.compareHash')).toBe('Vergleiche diese Prüfsumme mit der Upload-Bestätigung deiner Bank');
  });
});

describe('error texts of the direct debit', () => {
  it.each([
    'iban_exists',
    'iban_outside_eea',
    'setup_missing',
    'member_held',
    'mandate_ended',
    'creditor_missing',
    'creditor_unconfirmed',
    'key_unavailable',
    'key_changed',
    'core_unavailable',
    'invalid_state',
    'invalid_transition',
    'file_changed',
    'restore_unconfirmed',
    'not_due',
  ])('%s has a text of its own in de and en', (code) => {
    for (const lng of ['de', 'en'] as const) {
      const key = errorKey(new ApiError(409, code), 'collect');
      expect(key).not.toBe('error.conflict');
      expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('invalid names the form', () => {
    expect(errorKey(new ApiError(400, 'invalid'), 'collectionDate')).toBe('error.invalidCollectionDate');
    expect(errorKey(new ApiError(400, 'invalid'), 'mandate')).toBe('error.invalidMandate');
    expect(errorKey(new ApiError(403, 'forbidden'), 'collect')).toBe('error.forbiddenCollect');
    expect(errorKey(new ApiError(400, 'invalid'), 'statement_checked')).toBe('error.invalidStatementChecked');
    expect(errorKey(new ApiError(403, 'forbidden'), 'statement_checked')).toBe('error.forbiddenCollect');
  });

  it('key_changed points at core.key from the backup', () => {
    expect(createI18n('de').t('error.keyChanged')).toContain('core.key aus dem Backup');
  });
});

describe('detectLanguage', () => {
  it.each([
    [['en-GB', 'de'], 'en'],
    [['fr-FR', 'de-AT'], 'de'],
    [['fr', 'pl'], 'en'],
    [[], 'en'],
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred)).toBe(want);
  });
});

describe('language of the account from the top bar', () => {
  it('follows de and en, ignores other languages', async () => {
    const i18n = createI18n('de');
    const target = new EventTarget();
    const stop = followTopbarLanguage(i18n, target);
    target.dispatchEvent(new CustomEvent('vos-topbar-language', { detail: { language: 'en' } }));
    await Promise.resolve();
    expect(i18n.language).toBe('en');
    target.dispatchEvent(new CustomEvent('vos-topbar-language', { detail: { language: 'fr' } }));
    await Promise.resolve();
    expect(i18n.language).toBe('en');
    stop();
  });
});

// No text for people written straight into JSX: everything goes through t().
const sources = import.meta.glob(['./**/*.tsx', '!./**/*.test.tsx', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('sources', () => {
  it('found the pages', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
  });

  for (const [file, content] of Object.entries(sources)) {
    it(`${file} has no fixed text in JSX`, () => {
      const code = content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
      const texts = [...code.matchAll(/>([^<>{}();=[\]`'"]*[A-Za-zÄÖÜäöüß][^<>{}();=[\]`'"]*)</g)].map((m) => m[1]!.trim()).filter(Boolean);
      expect(texts).toEqual([]);
    });
  }
});
