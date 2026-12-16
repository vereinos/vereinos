import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n, detectLanguage, followTopbarLanguage } from './i18n';
import { ApiError } from './lib/api';
import { ERROR_CODES, errorKey, RECEIPT_HINTS, RECEIPT_TABLE_CODES } from './lib/errors';
import {
  ADDRESS_SOURCES,
  CANCEL_REASONS,
  DONATION_KINDS,
  EXEMPTION_KINDS,
  EXEMPTION_STATES,
  IMPORT_COLUMNS,
  KEY_STATES,
  METHODS,
  NOTICES,
  RECEIPT_KINDS,
  RECEIPT_STATES,
  VALUATION_BASES,
} from './types';

function keys(obj: object, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) => (typeof v === 'object' && v !== null ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`]));
}

describe('locales', () => {
  it('de and en have the same keys and no empty texts', () => {
    expect(keys(de).sort()).toEqual(keys(en).sort());
    for (const [name, locale] of Object.entries({ de, en })) {
      const empty = keys(locale).filter((k) => !k.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown>)[p], locale));
      expect(empty, name).toEqual([]);
    }
  });

  it('name every method, reason, kind, notice, column and state', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng);
      const all = [
        ...METHODS.map((m) => `method.${m}`),
        ...CANCEL_REASONS.map((r) => `cancelReason.${r}`),
        ...EXEMPTION_KINDS.map((k) => `exemptionKind.${k}`),
        ...NOTICES.flatMap((n) => [`notice.${n}`, `donations.state.notice.${n}`]),
        ...DONATION_KINDS.map((k) => `donation.kind.${k}`),
        ...VALUATION_BASES.map((b) => `valuationBasis.${b}`),
        ...IMPORT_COLUMNS.map((c) => `import.field.${c.key}`),
        ...KEY_STATES.filter((s) => s !== 'ok').map((s) => `banner.key.${s}`),
        ...EXEMPTION_STATES.filter((s) => s !== 'ok').map((s) => `banner.exemption.${s}`),
        'donations.source.MANUAL',
        'donations.source.IMPORT',
      ];
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('say the questions R11 and their notices word for word as the README', () => {
    const t = createI18n('de').t;
    expect(t('question.consideration')).toBe('Erhält der Geber für die Zahlung eine Gegenleistung (z. B. Werbung, Logo, Banner, Eintritt, Ware)?');
    expect(t('question.member_obligation')).toBe('Steht die Zahlung im Zusammenhang mit Aufnahme, Umlage, Beitrag oder einer anderen vom Verein erwarteten Zahlung?');
    expect(t('notice.sponsoring')).toBe('Sponsoring oder Leistung gegen Entgelt – dafür gibt es keine Zuwendungsbestätigung. Bitte an die Buchhaltung geben.');
    expect(t('notice.member_obligation')).toBe('Keine freiwillige Zuwendung – dafür gibt es keine Zuwendungsbestätigung.');
    expect(t('question.fee_clause')).toBe('Soll auf den Bestätigungen stehen, dass es sich nicht um einen Mitgliedsbeitrag handelt?');
    // The box of the backup in plain words (review ux-1): core.key only in the help.
    expect(t('settings.backup.label')).not.toContain('core.key');
    expect(t('settings.backup.hint')).toContain('Administration');
    expect(t('import.question', { question: 'Frage?' })).toBe('Frage? … für alle Zeilen ohne eigene Angabe');
    const e = createI18n('en').t;
    expect(e('question.consideration')).toBe('Does the giver receive anything in return (e.g. advertising, logo, banner, admission, goods)?');
    expect(e('question.member_obligation')).toBe('Is the payment connected to admission, a levy, a fee or any other payment the club expects?');
    expect(e('import.question', { question: 'Question?' })).toBe('Question? … for all rows without their own answer');
  });
});

describe('error texts', () => {
  it.each(ERROR_CODES)('%s has a text of its own in de and en', (code) => {
    for (const lng of ['de', 'en'] as const) {
      const key = errorKey(new ApiError(409, code));
      expect(key).toBe(`error.code.${code}`);
      expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('in_use and not_found name the form', () => {
    expect(errorKey(new ApiError(409, 'in_use'), 'donor')).toBe('error.code.in_use_donor');
    expect(errorKey(new ApiError(409, 'in_use'), 'exemption')).toBe('error.code.in_use_exemption');
    expect(errorKey(new ApiError(404, 'not_found'), 'donor')).toBe('error.code.not_found_donor');
    expect(errorKey(new ApiError(0))).toBe('error.offline');
    expect(errorKey(new ApiError(500))).toBe('error.save');
  });

  // The codes a run (S2b, runs.go skipCodes) notes per donor or stops with: each with a text of the README table, never the generic one.
  it.each([
    'address_missing',
    'donor_blocked',
    'unknown_member',
    'nothing_to_receipt',
    'not_found',
    'not_receiptable',
    'donation_receipted',
    'already_proven',
    'too_many_donations',
    'invalid',
    'busy',
    'core_unavailable',
    'key_unavailable',
    'key_changed',
    'restore_unconfirmed',
  ])('run code %s has its own text', (code) => {
    expect(errorKey(new ApiError(409, code), 'issue')).toMatch(/^error\.code\./);
  });

  it('the texts of the README for the data key and the core', () => {
    const t = createI18n('de').t;
    expect(t('error.code.key_unavailable')).toBe('Der Schlüssel dieser VereinOS-Installation fehlt – Bestätigungen sind gesperrt. Bitte die Administration fragen.');
    expect(t('error.code.core_unavailable')).toBe('Der Kern antwortet gerade nicht – bitte gleich noch einmal.');
    expect(t('banner.key.key_changed')).toContain('Schlüsseldatei');
  });

  // S4b-iii: the texts of the key and the backup speak of the key of this VereinOS installation and its key file, never of the core.
  it.each(['de', 'en'] as const)('the key and backup texts in %s name neither the core nor core.key', (lng) => {
    const locale = (lng === 'de' ? de : en) as Record<string, any>;
    const texts = [
      locale.error.code.key_unavailable,
      locale.error.code.key_changed,
      locale.error.code.backup_unconfirmed,
      ...Object.values(locale.banner.key),
      locale.donations.setupText,
      ...Object.values(locale.settings.backup),
    ] as string[];
    expect(texts.length).toBeGreaterThan(8);
    for (const text of texts) expect(text).not.toMatch(/\bKern|\bcore\b|core\.key/i);
  });
});

describe('detectLanguage', () => {
  it.each([
    [['en-GB', 'de'], 'en'],
    [['fr-FR', 'de-AT'], 'de'],
    [['fr', 'pl'], 'en'],
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred)).toBe(want);
  });

  it('follows the language of the account from the top bar', async () => {
    const i18n = createI18n('de');
    const target = new EventTarget();
    const stop = followTopbarLanguage(i18n, target);
    target.dispatchEvent(new CustomEvent('vos-topbar-language', { detail: { language: 'en' } }));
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
    }
    );
  }
});

// The table "Codes" and "Hinweise" of the receipts in the README are the
// source of the texts (S4b): every code and hint has its text, word for
// word (backticks of the README aside).
import readme from '../../../../modules/spenden/README.md?raw';

/** The rows `code` | de / en of the table after heading in the README. */
function readmeTable(heading: string): Map<string, [string, string]> {
  const start = readme.indexOf(heading);
  const rows = new Map<string, [string, string]>();
  for (const line of readme.slice(start).split('\n').slice(1)) {
    const m = /^\| `([a-z_]+)`(?: \(`notice`\))? \| (.+) \/ (.+) \|$/.exec(line);
    if (m) rows.set(m[1]!, [m[2]!.replaceAll('`', ''), m[3]!.replaceAll('`', '')]);
    else if (rows.size > 0 && !line.startsWith('|')) break;
  }
  return rows;
}

describe('texts of the receipts (README)', () => {
  const codes = readmeTable('**Codes** (Quelle für die Texte der Oberfläche in S4b');
  const hints = readmeTable('**Hinweise** (`X-Receipt-Hints`');

  it('the lists of the UI are the tables of the README', () => {
    expect([...codes.keys()].sort()).toEqual([...RECEIPT_TABLE_CODES].sort());
    expect([...hints.keys()].sort()).toEqual([...RECEIPT_HINTS].sort());
  });

  it.each(RECEIPT_TABLE_CODES)('%s says the README word for word in de and en', (code) => {
    const [deText, enText] = codes.get(code)!;
    expect(createI18n('de').t(errorKey(new ApiError(409, code), 'issue'))).toBe(deText);
    expect(createI18n('en').t(errorKey(new ApiError(409, code), 'issue'))).toBe(enText);
  });

  it.each(RECEIPT_HINTS)('hint %s says the README word for word in de and en', (hint) => {
    const [deText, enText] = hints.get(hint)!;
    expect(createI18n('de').t(`hint.${hint}`)).toBe(deText);
    expect(createI18n('en').t(`hint.${hint}`)).toBe(enText);
  });

  it('name every kind, state and source of a receipt and the liability notice R14 word for word', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng);
      for (const key of [
        ...RECEIPT_KINDS.map((k) => `receiptKind.${k}`),
        ...RECEIPT_STATES.map((s) => `receiptState.${s}`),
        ...ADDRESS_SOURCES.map((s) => `addressSource.${s}`),
      ]) {
        expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
      }
    }
    const inKind = readmeTable('**Codes der Sachspende**');
    expect([...inKind.keys()].sort()).toEqual(['in_kind_business_assets', 'in_kind_valuation_missing', 'not_money', 'value_above_cost']);
    for (const [code, [deText, enText]] of inKind) {
      const key = code.startsWith('in_kind_') ? `notice.${code}` : errorKey(new ApiError(400, code));
      expect(createI18n('de').t(key), code).toBe(deText);
      expect(createI18n('en').t(key), code).toBe(enText);
    }
    const r14 = /- Haftungshinweis R14[^„]*„([^“]+)“ \/ „([^“]+)“/.exec(readme)!;
    expect(createI18n('de').t('issue.liability')).toBe(r14[1]);
    expect(createI18n('en').t('issue.liability')).toBe(r14[2]);
    const field = /- Restore-Dialog[^„]*„([^“]+)“ \/ „([^“]+)“/.exec(readme)!;
    expect(createI18n('de').t('restore.highest')).toBe(field[1]);
    expect(createI18n('en').t('restore.highest')).toBe(field[2]);
  });
});
