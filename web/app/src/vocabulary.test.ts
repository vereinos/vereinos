import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';

// The words of the surface for people and what they may do
// (factory/entwurf-personen/entwurf.md, decisions 1 and 2): "Funktion"
// instead of "Rolle", "Zugang" instead of "Konto", "Administration" instead
// of "Rolle admin", "Admin" or "Vorstand" as the one who hands out rights.
// English keeps "role" and "account" and only drops "admin" and "board".

type Rule = { word: RegExp; hint: string };

const FORBIDDEN: Record<'de' | 'en', Rule[]> = {
  de: [
    { word: /(?<!kont|sc)rolle/i, hint: 'Funktion' },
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
 * Where "Konto" is a cash box, bank or booking account – the club treasury
 * (modules/finanzen/web), direct debits (modules/beitraege/web) and the DATEV
 * export of the beekeeping (modules/imkerei/web) – the general rule for it gives way to the phrases
 * that mean a person's access to VereinOS.
 */
const MONEY_RULES: Record<'de' | 'en', Rule[]> = {
  de: [
    ...FORBIDDEN.de.filter((r) => !r.word.test('Konto')),
    {
      word: /(zweites|dein|deinem|beantragende|das eigene|anderen|vorigen) Kontos?\b|Konto der Person|(mit|ohne) Konto\b|Konto →/,
      hint: 'Zugang (oder Person)',
    },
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

/** Texts of the beekeeping that keep a word in another meaning; see EXCEPTIONS. */
const BEEKEEPING_EXCEPTIONS: Record<'de' | 'en', Map<string, string>> = {
  de: new Map(),
  en: new Map([
    ['maintenance.component.BOTTOM_BOARD', 'bottom board of a hive, not a body of the club'],
    ['varroa.intro', 'the board under the screened bottom for the mite fall'],
    ['varroa.methodNames.NATURAL_FALL', 'the board under the screened bottom for the mite fall'],
    ['varroa.days', 'the board under the screened bottom for the mite fall'],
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

const NONE = new Map<string, string>();

type Lang = 'de' | 'en';
type Surface = { rules: Record<Lang, Rule[]>; exceptions: Record<Lang, ReadonlyMap<string, string>>; min: number };

/**
 * How each surface is checked. A surface not listed here (the top bar, the
 * donations, the chat, a new module) gets the general rules without
 * exceptions and needs more than 20 texts.
 */
const SURFACES: Record<string, Surface> = {
  'web/app': { rules: FORBIDDEN, exceptions: EXCEPTIONS, min: 1000 },
  'modules/finanzen/web': { rules: MONEY_RULES, exceptions: TREASURY_EXCEPTIONS, min: 1000 },
  'modules/beitraege/web': { rules: MONEY_RULES, exceptions: { de: NONE, en: NONE }, min: 500 },
  'modules/imkerei/web': { rules: MONEY_RULES, exceptions: BEEKEEPING_EXCEPTIONS, min: 1000 },
};
const GENERAL: Surface = { rules: FORBIDDEN, exceptions: { de: NONE, en: NONE }, min: 20 };

// Every locale of every surface: the core under web/ (web/app/src/locales
// included), the modules under modules/<id>/web.
const locales = import.meta.glob<Record<string, unknown>>(['../../*/src/locales/{de,en}.json', '../../../modules/*/web/src/locales/{de,en}.json'], {
  eager: true,
  import: 'default',
});
const checked = Object.entries(locales).map(([path, locale]) => {
  const [, name, lang] = /\/(web\/[^/]+|modules\/[^/]+\/web)\/src\/locales\/(de|en)\.json$/.exec(new URL(path, import.meta.url).pathname) ?? [];
  if (!name || (lang !== 'de' && lang !== 'en')) throw new Error(`unexpected locale ${path}`);
  const surface = SURFACES[name] ?? GENERAL;
  return [name, lang, locale, surface.rules[lang], surface.exceptions[lang], surface.min] as const;
});

describe('the locales checked', () => {
  it('are those of every surface, in de and en', () => {
    const names = checked.map(([name, lang]) => `${name} ${lang}`);
    const modules = ['finanzen', 'spenden', 'chat', 'beitraege', 'imkerei'].map((id) => `modules/${id}/web`);
    for (const name of ['web/app', 'web/topbar', ...modules]) {
      expect(names).toContain(`${name} de`);
      expect(names).toContain(`${name} en`);
    }
  });

  it('cover every surface with its own rules', () => {
    const names = new Set<string>(checked.map(([name]) => name));
    expect(Object.keys(SURFACES).filter((name) => !names.has(name))).toEqual([]);
  });
});

describe.each(checked)('words of %s in %s', (_surface, _lang, locale, rules, exceptions, min) => {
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
      'a.other: die Rolle admin (/(?<!kont|sc)rolle/i → Funktion)',
      'a.other: die Rolle admin (/Rolle admin/ → die Funktion Administration)',
    ]);
  });

  it('finds exceptions that no longer hold a forbidden word', () => {
    expect(staleExceptions(texts, rules, exceptions)).toEqual(['c.gone']);
  });

  it('lets money surfaces keep their cash, bank and booking accounts, not a person\'s', () => {
    const money: [string, string][] = [
      ['a', 'Konto K1 anlegen'],
      ['b', 'Zu den Konten'],
      ['c', 'So bekommt ein zweites Konto das Recht'],
      ['d', 'unter Verwaltung → Konten vergeben'],
      ['e', 'Konto erloschen'],
      ['f', 'Die Einträge gehören zu einem anderen Konto.'],
      ['g', 'Einträge eines anderen Kontos'],
      ['h', 'Unter Konto → Meine Helfer'],
      ['i', 'Mitglieder ohne Konto'],
      ['j', 'Die Konten sind geprüft.'],
    ];
    expect(violations(money, MONEY_RULES.de, NONE).map((v) => v.split(':')[0])).toEqual(['c', 'd', 'f', 'g', 'h', 'i']);
  });

  it('lets a check of a beehive and scrolling pass', () => {
    expect(violations([['a', 'Schnellkontrolle'], ['b', 'Rollen verwalten'], ['c', 'waagerecht scrollen']], FORBIDDEN.de, NONE).map((v) => v.split(':')[0])).toEqual(['b']);
  });
});
