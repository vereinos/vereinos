import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import topbarDe from '../../topbar/src/locales/de.json';
import topbarEn from '../../topbar/src/locales/en.json';
import finanzenDe from '../../finanzen/src/locales/de.json';
import finanzenEn from '../../finanzen/src/locales/en.json';

// The words of the surface for people and what they may do
// (factory/entwurf-personen/entwurf.md, decisions 1 and 2): "Funktion"
// instead of "Rolle", "Zugang" instead of "Konto", "Administration" instead
// of "Rolle admin", "Admin" or "Vorstand" as the one who hands out rights.
// English keeps "role" and "account" and only drops "admin" and "board".

type Rule = { word: RegExp; hint: string };

const FORBIDDEN: Record<'de' | 'en', Rule[]> = {
  de: [
    { word: /rolle/i, hint: 'Funktion' },
    { word: /\bKont(o|os|en)\b/, hint: 'Zugang (oder Person)' },
    { word: /Zugang zur Verwaltung/, hint: 'Zugang' },
    { word: /\bAdmins?\b/, hint: 'Administration / eine Person mit Administration' },
    { word: /Rolle admin/, hint: 'die Funktion Administration' },
    { word: /Vorstand/, hint: 'Administration (wer Funktionen vergibt) oder Vorsitz' },
    { word: /Funktionen für euren/, hint: 'Module für euren' },
    { word: /Sidebar|\bRail\b|Navigationsschiene/i, hint: 'Seitenleiste' },
    { word: /Verwaltung → (Rollen|Konten)/, hint: 'Verwaltung → Funktionen bzw. Verwaltung → Personen' },
  ],
  en: [
    { word: /access to the administration/i, hint: 'account' },
    { word: /\badmins?\b/i, hint: 'a person with administration' },
    { word: /\brole admin\b/i, hint: 'the administration role' },
    { word: /\bboard\b/i, hint: 'a person with administration' },
  ],
};

/**
 * Texts that keep a word on purpose, by key; a key ending in ".*" covers
 * every text below it. Each needs a reason; one that no longer holds a
 * forbidden word fails the test, so the list does not grow stale.
 */
const EXCEPTIONS: Record<'de' | 'en', Map<string, string>> = {
  de: new Map([
    ['auth.error.externalInUse', 'Konto beim Anbieter, nicht in VereinOS'],
    ['auth.external.errors.externalInUse', 'Konto beim Anbieter, nicht in VereinOS'],
    ['domain.reasons.store_failed', 'ACME-Konto bei der Zertifizierungsstelle'],
    ['backup.offsite.wizard.access.text', 'Speicherkonto beim Anbieter (Storage Box, Nextcloud)'],
    ['auth.error.externalUnknown', 'echter Vorstand: Ansprechpartner für Ausgesperrte'],
    ['auth.external.errors.externalUnknown', 'echter Vorstand: Ansprechpartner für Ausgesperrte'],
    ['auth.error.loginFailed', 'echter Vorstand: Ansprechpartner für Ausgesperrte'],
    ['auth.recover.invalid', 'echter Vorstand: Ansprechpartner für Ausgesperrte'],
    ['accounts.error.unlockLeft', 'echter Vorstand: Neuaufnahme ist Vorstandssache'],
    ['inbox.*', 'echter Vorstand als Absender und Ansprechpartner des Postfachs'],
    ['inboxAdmin.source.board', 'echter Vorstand als Absender'],
    ['records.*', 'echter Vorstand nach § 26 BGB im Verarbeitungsverzeichnis'],
    ['backup.setup.*', 'echter Vorstand verwahrt den Schlüssel auf Papier'],
    ['backup.print.note', 'echter Vorstand verwahrt den Schlüssel auf Papier'],
    ['clubWizard.security.backupKeep', 'echter Vorstand verwahrt den Schlüssel auf Papier'],
    ['unsubscribe.done', 'echter Vorstand als Ansprechpartner für Rundmails'],
    ['unsubscribe.doneNoClub', 'echter Vorstand als Ansprechpartner für Rundmails'],
  ]),
  en: new Map([
    ['auth.error.externalUnknown', 'the real board: whom locked-out people ask'],
    ['auth.external.errors.externalUnknown', 'the real board: whom locked-out people ask'],
    ['auth.error.loginFailed', 'the real board: whom locked-out people ask'],
    ['auth.recover.invalid', 'the real board: whom locked-out people ask'],
    ['accounts.error.unlockLeft', 'the real board: rejoining is up to the board'],
    ['inbox.*', 'the real board as sender and contact of the inbox'],
    ['inboxAdmin.source.board', 'the real board as sender'],
    ['records.*', 'the real board in the record of processing activities'],
    ['backup.setup.*', 'the real board keeps the key on paper'],
    ['backup.print.note', 'the real board keeps the key on paper'],
    ['clubWizard.security.backupKeep', 'the real board keeps the key on paper'],
    ['unsubscribe.done', 'the real board as contact for club mail'],
    ['unsubscribe.doneNoClub', 'the real board as contact for club mail'],
  ]),
};

/**
 * In the club treasury (web/finanzen) "Konto" is a cash box or bank account,
 * so the general rule for it gives way to the phrases that mean a person's
 * access to VereinOS.
 */
const TREASURY_RULES: Record<'de' | 'en', Rule[]> = {
  de: [
    ...FORBIDDEN.de.filter((r) => !r.word.test('Konto')),
    { word: /(zweites|dein|deinem|beantragende|das eigene) Konto|Konto der Person/, hint: 'Zugang (oder Person)' },
  ],
  en: FORBIDDEN.en,
};

/** Texts of the club treasury that keep a word on purpose; see EXCEPTIONS. */
const TREASURY_EXCEPTIONS: Record<'de' | 'en', Map<string, string>> = {
  de: new Map([
    ['overview.chainBrokenAction', 'echter Vorstand: wird bei einer gebrochenen Kette informiert'],
    ['overview.printHint', 'echter Vorstand liest die Übersicht'],
    ['budget.body.BOARD', 'echter Vorstand als Gremium, das den Haushalt beschließt'],
    ['audit.discharge', 'Entlastung des echten Vorstands'],
    ['audit.dischargeName.*', 'Entlastung des echten Vorstands'],
    ['approvals.fourEyesOff.othersDecide', 'Beispiel einer Funktion: „Vorstand“ ist die Vorgabe der Kasse'],
    ['approvals.closeYear.othersDecide', 'Beispiel einer Funktion: „Vorstand“ ist die Vorgabe der Kasse'],
    ['settingChange.card.othersDecide', 'Beispiel einer Funktion: „Vorstand“ ist die Vorgabe der Kasse'],
  ]),
  en: new Map([
    ['overview.chainBrokenAction', 'the real board: told about a broken chain'],
    ['overview.printHint', 'the real board reads the overview'],
    ['budget.body.BOARD', 'the real board as the body that adopts the budget'],
    ['audit.discharge', 'discharge of the real board'],
    ['audit.dischargeName.*', 'discharge of the real board'],
    ['approvals.fourEyesOff.othersDecide', 'example of a role: “Board” is the default of the treasury'],
    ['approvals.closeYear.othersDecide', 'example of a role: “Board” is the default of the treasury'],
    ['settingChange.card.othersDecide', 'example of a role: “Board” is the default of the treasury'],
  ]),
};

/** A core right such as core.members.read; it belongs under "Details", never in a text. */
const CORE_ID = /\bcore\.[a-z]+\.[a-z_]+/;

const manifests = import.meta.glob<{ provides?: { rights?: string[]; guest_rights?: string[] } }>('../../../modules/*/module.json', {
  eager: true,
  import: 'default',
});
const MODULE_RIGHTS = Object.values(manifests).flatMap((m) => [...(m.provides?.rights ?? []), ...(m.provides?.guest_rights ?? [])]);

function flatten(value: unknown, path = ''): [string, string][] {
  if (typeof value === 'string') return [[path, value]];
  if (value && typeof value === 'object') {
    return Object.entries(value).flatMap(([k, v]) => flatten(v, path ? `${path}.${k}` : k));
  }
  return [];
}

/** The exception that covers key, if any. */
function exceptionFor(key: string, exceptions: ReadonlyMap<string, string>): string | undefined {
  for (const pattern of exceptions.keys()) {
    if (pattern.endsWith('.*') ? key.startsWith(pattern.slice(0, -1)) : key === pattern) return pattern;
  }
  return undefined;
}

/** "key: text (use …)" for each text with a forbidden word outside the exceptions. */
function violations(texts: [string, string][], rules: Rule[], exceptions: ReadonlyMap<string, string>): string[] {
  return texts.flatMap(([key, text]) =>
    exceptionFor(key, exceptions) ? [] : rules.filter((r) => r.word.test(text)).map((r) => `${key}: ${text} (${r.word} → ${r.hint})`),
  );
}

/** Exceptions that no longer cover a text with a forbidden word. */
function staleExceptions(texts: [string, string][], rules: Rule[], exceptions: ReadonlyMap<string, string>): string[] {
  return [...exceptions.keys()].filter(
    (pattern) => !texts.some(([key, text]) => exceptionFor(key, new Map([[pattern, '']])) && rules.some((r) => r.word.test(text))),
  );
}

/** The top bar of core and modules (web/topbar) keeps no old word. */
const NONE = new Map<string, string>();

describe.each([
  ['web/app', 'de', de, FORBIDDEN.de, EXCEPTIONS.de, 1000],
  ['web/app', 'en', en, FORBIDDEN.en, EXCEPTIONS.en, 1000],
  ['web/topbar', 'de', topbarDe, FORBIDDEN.de, NONE, 20],
  ['web/topbar', 'en', topbarEn, FORBIDDEN.en, NONE, 20],
  ['web/finanzen', 'de', finanzenDe, TREASURY_RULES.de, TREASURY_EXCEPTIONS.de, 1000],
  ['web/finanzen', 'en', finanzenEn, TREASURY_RULES.en, TREASURY_EXCEPTIONS.en, 1000],
] as const)('words of %s in %s', (_surface, _lang, locale, rules, exceptions, min) => {
  const texts = flatten(locale);

  it('use the words of the surface', () => {
    expect(texts.length).toBeGreaterThan(min);
    expect(violations(texts, rules, exceptions)).toEqual([]);
  });

  it('have a reason for every exception, and none that is stale', () => {
    for (const [key, reason] of exceptions) expect(reason, key).not.toBe('');
    expect(staleExceptions(texts, rules, exceptions)).toEqual([]);
  });

  it('name no ID of a right', () => {
    expect(MODULE_RIGHTS.length).toBeGreaterThan(5);
    const ids = texts.filter(([, text]) => CORE_ID.test(text) || MODULE_RIGHTS.some((r) => text.includes(r)));
    expect(ids).toEqual([]);
  });
});

// The tooltips (hint.*) live in web/app only; the check above covers them, and no exception may.
describe.each([
  ['de', de, EXCEPTIONS.de],
  ['en', en, EXCEPTIONS.en],
] as const)('tooltip texts of web/app in %s', (_lang, locale, exceptions) => {
  it('are checked without exceptions', () => {
    const hints = flatten(locale).filter(([key]) => key.startsWith('hint.'));
    expect(hints.length).toBeGreaterThan(0);
    expect(hints.filter(([key]) => exceptionFor(key, exceptions))).toEqual([]);
  });
});

describe('the vocabulary check', () => {
  const rules = FORBIDDEN.de;
  const exceptions = new Map([
    ['a.kept', 'reason'],
    ['b.*', 'reason'],
    ['c.gone', 'reason'],
  ]);
  const texts: [string, string][] = [
    ['a.kept', 'beim Vorstand'],
    ['a.other', 'die Rolle admin'],
    ['b.x.y', 'dein Konto'],
    ['c.gone', 'deine Funktion'],
    ['d.fine', 'dein Zugang'],
  ];

  it('finds forbidden words outside the exceptions', () => {
    expect(violations(texts, rules, exceptions)).toEqual([
      'a.other: die Rolle admin (/rolle/i → Funktion)',
      'a.other: die Rolle admin (/Rolle admin/ → die Funktion Administration)',
    ]);
  });

  it('finds exceptions that no longer hold a forbidden word', () => {
    expect(staleExceptions(texts, rules, exceptions)).toEqual(['c.gone']);
  });

  it('lets the treasury keep its cash and bank accounts, not a person\'s', () => {
    const treasury: [string, string][] = [
      ['a', 'Konto K1 anlegen'],
      ['b', 'Zu den Konten'],
      ['c', 'So bekommt ein zweites Konto das Recht'],
      ['d', 'unter Verwaltung → Konten vergeben'],
    ];
    expect(violations(treasury, TREASURY_RULES.de, NONE).map((v) => v.split(':')[0])).toEqual(['c', 'd']);
  });
});
