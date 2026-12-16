import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { createI18n, detectLanguage, followTopbarLanguage } from './i18n';
import { ApiError } from './lib/api';
import { ERROR_CODES, errorKey } from './lib/errors';
import {
  ACCOUNT_KINDS,
  AREAS,
  AUDIT_CHANGE_ACTIONS,
  AUDIT_RESULTS,
  AUDITOR_RIGHTS,
  DISCHARGES,
  BOOK_KINDS,
  CASH_MODES,
  DIRECTIONS,
  ENTRY_KINDS,
  KEY_STATES,
  LIGHT_KEYS,
  LIGHT_REASONS,
  LIGHT_STATES,
  OVERVIEW_NOTES,
  SOURCES,
  TEMPLATES,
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

  it('name every area, kind, source and key state', () => {
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng);
      const all = [
        ...AREAS.map((a) => `area.name.${a}`),
        ...BOOK_KINDS.map((k) => `form.kindName.${k}`),
        ...ENTRY_KINDS.map((k) => `ledger.kind.${k}`),
        ...SOURCES.map((s) => `ledger.source.${s}`),
        ...KEY_STATES.filter((s) => s !== 'ok').map((s) => `banner.key.${s}`),
        ...ACCOUNT_KINDS.map((k) => `accounts.kind.${k}`),
        ...CASH_MODES.flatMap((m) => [`accounts.cashMode.${m}`, `accounts.cashModeHint.${m}`]),
        ...DIRECTIONS.flatMap((d) => [`categories.directionName.${d}`, `categories.list.direction.${d}`]),
        ...TEMPLATES.flatMap((tpl) => [`categories.template.name.${tpl}`, `categories.template.hint.${tpl}`]),
      ];
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('name every light, state, reason, red sentence and note of the overview', () => {
    const all = [
      ...LIGHT_KEYS.flatMap((k) => [`overview.light.name.${k}`, `overview.light.red.${k}`, `overview.lights.basisOf.${k}`]),
      ...LIGHT_STATES.map((s) => `overview.light.state.${s}`),
      ...LIGHT_REASONS.map((r) => `overview.light.reason.${r}`),
      ...OVERVIEW_NOTES.map((n) => `overview.notes.${n}`),
      'overview.light.yellow',
      'overview.chainBroken',
      'overview.chainBrokenAction',
      'overview.reportBroken',
      ...['report', 'print', 'csv'].map((k) => `overview.${k}Hint`),
      'overview.popupBlocked',
    ];
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
    // The UI says its sentences itself: never the § 23a UStG of the page to print.
    expect(JSON.stringify(de.overview)).not.toContain('23a');
  });

  it('name every action, result, discharge and right of the audit', () => {
    const all = [
      ...AUDIT_CHANGE_ACTIONS.map((a) => `audit.action.${a}`),
      ...AUDIT_RESULTS.flatMap((r) => [`audit.resultName.${r}`, `audit.resultChoice.${r}`]),
      ...DISCHARGES.flatMap((d) => [`audit.dischargeName.${d}`, `audit.dischargeChoice.${d}`]),
      ...AUDITOR_RIGHTS.map((r) => `audit.right.${r.replace('finanzen.', '')}`),
      ...['CREATED', 'UPDATED', 'DEACTIVATED', 'REACTIVATED', 'CONFIRMED', 'CARRIED', 'FOUR_EYES_ON', 'FOUR_EYES_OFF', 'NOTIFY_ROLE'].map((d) => `audit.detail.${d}`),
    ];
    for (const lng of ['de', 'en'] as const) {
      const i18n = createI18n(lng, { fallbackLng: false });
      for (const key of all) expect(i18n.exists(key), `${lng} ${key}`).toBe(true);
    }
    // The sentences of the discharge are the ones of the report (R13-g).
    expect(de.audit.dischargeName.YES).toBe('Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands.');
    expect(de.audit.dischargeName.NO).toBe('Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.');
  });

  it('write the areas out', () => {
    const t = createI18n('de').t;
    expect(AREAS.map((a) => t(`area.name.${a}`))).toEqual(['ideeller Bereich', 'Vermögensverwaltung', 'Zweckbetrieb', 'wirtschaftlicher Geschäftsbetrieb']);
    expect(t('form.textHint')).toBe('Für Mitglieder genügt die Belegnummer; Einzelheiten stehen in Beiträge, Spenden, Ehrenamt.');
  });

  it('have the text of every check of the form', () => {
    for (const key of Object.keys(booking).filter((k) => k.startsWith('form.'))) {
      for (const lng of ['de', 'en'] as const) expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('call optional fields "(optional)", never "(frei)"', () => {
    for (const [lng, locale, word] of [
      ['de', de, '(optional)'],
      ['en', en, '(optional)'],
    ] as const) {
      for (const text of [locale.categories.form.nameEn, locale.categories.form.chart, locale.accounts.form.iban, locale.form.costCenter]) {
        expect(text, lng).toContain(word);
      }
      expect(JSON.stringify(locale), lng).not.toContain('(frei)');
    }
  });

  it('have the text of every check of the setup', () => {
    const keys = Object.values(setupSources).flatMap((src) => [...src.matchAll(/'((?:accounts|categories|costCenters|settings|form)\.form\.[a-zA-Z]+|form\.[a-zA-Z]+)'/g)].map((m) => m[1]!));
    expect(keys.length).toBeGreaterThan(10);
    for (const key of keys) {
      for (const lng of ['de', 'en'] as const) expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
  });
});

// The checks of the setup hand back keys too.
const setupSources = import.meta.glob(['./lib/setup.ts', './components/*-dialog.tsx', './components/settings-form.tsx', './components/template-picker.tsx', './components/year-card.tsx'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

// Since F2a-ii the setup has its pages: nothing says one "follows" any more
// (the help: TestWording in docs/hilfe/hilfe_test.go).

describe('the setup is there', () => {
  const FOLLOWS = /(Oberfläche|screen) (dafür|for it) (folgt|will follow)|kommen mit F2a|comes with F2a|F2a-ii(?!i)/i;
  it.each([
    ['de.json', JSON.stringify(de)],
    ['en.json', JSON.stringify(en)],
    ['README', readme],
  ])('%s says no "folgt" of the setup and no F2a-ii', (_, text) => {
    expect(text).not.toMatch(FOLLOWS);
  });

  it('the empty cash book says nothing follows', () => {
    for (const locale of [de, en]) expect(locale.ledger.emptyText).not.toMatch(/folgt|follow/i);
  });
});

// The keys the checks of lib/booking.ts hand back.
const booking = Object.fromEntries(
  [...(Object.values(import.meta.glob('./lib/booking.ts', { query: '?raw', import: 'default', eager: true }))[0] as string).matchAll(/'(form\.[a-zA-Z]+)'/g)].map((m) => [m[1]!, true]),
);

// The README names the codes of every route; each code the UI knows is one of them.
import readme from '../../../../modules/finanzen/README.md?raw';

describe('error texts', () => {
  it.each(ERROR_CODES)('%s has a text of its own in de and en and is a code of the README', (code) => {
    expect(readme).toMatch(new RegExp(`\`[^\`]*\\b${code}\\b[^\`]*\``));
    for (const lng of ['de', 'en'] as const) {
      const key = errorKey(new ApiError(409, code));
      expect(key).toBe(`error.code.${code}`);
      expect(createI18n(lng).exists(key), `${lng} ${key}`).toBe(true);
    }
  });

  it('cash_negative names the day', () => {
    const t = createI18n('de').t;
    expect(t('error.code.cash_negative', { day: '20.11.2026' })).toContain('am 20.11.2026');
  });

  it('invalid and not_found name the form', () => {
    expect(errorKey(new ApiError(400, 'invalid'), 'reverse')).toBe('error.code.invalid_reverse');
    expect(errorKey(new ApiError(400, 'invalid'), 'restore')).toBe('error.code.invalid_restore');
    expect(errorKey(new ApiError(404, 'not_found'), 'entry')).toBe('error.code.not_found_entry');
    expect(errorKey(new ApiError(0))).toBe('error.offline');
    expect(errorKey(new ApiError(500))).toBe('error.save');
    expect(errorKey(new ApiError(409, 'what'))).toBe('error.conflict');
  });

  it.each(['de', 'en'] as const)('the key banners in %s name neither the core nor core.key', (lng) => {
    const locale = lng === 'de' ? de : en;
    for (const text of Object.values(locale.banner.key)) expect(text).not.toMatch(/\bKern|\bcore\b|core\.key/i);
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
const sources = import.meta.glob(['./**/*.{ts,tsx}', '!./**/*.test.{ts,tsx}', '!./test/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>;

describe('sources', () => {
  it('found the pages', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
  });

  for (const [file, content] of Object.entries(sources)) {
    if (!file.endsWith('.tsx')) continue;
    it(`${file} has no fixed text in JSX`, () => {
      const code = content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '');
      const texts = [...code.matchAll(/>([^<>{}();=[\]`'"]*[A-Za-zÄÖÜäöüß][^<>{}();=[\]`'"]*)</g)].map((m) => m[1]!.trim()).filter(Boolean);
      expect(texts).toEqual([]);
    });
  }

  // Booking texts may hold names: never in an address, never in the console.
  it('put only IDs and the year into addresses and log nothing', () => {
    const all = Object.entries(sources);
    for (const [file, content] of all) {
      expect(content, file).not.toMatch(/console\.(log|info|warn|error|debug)/);
      for (const m of content.matchAll(/to=\{`([^`]*)`\}|setParams\(([^)]*)\)/g)) {
        expect(m[0], file).not.toMatch(/text|amount|reason|name/i);
      }
    }
  });

  it('link every section of the help', () => {
    const all = Object.values(sources).join('\n');
    for (const section of ['kassenbuch', 'buchen', 'bereich', 'storno', 'entwuerfe', 'wiederherstellung', 'einrichten']) {
      expect(all).toContain(`/hilfe/finanzen#${section}`);
    }
    for (const section of ['geschaeftsjahr', 'einstellungen', 'konten', 'anfangsbestand', 'kategorien', 'kostenstellen', 'assistent', 'teilkassen']) {
      expect(all).toContain(`/hilfe/finanzen-einrichten#${section}`);
    }
    for (const section of ['zaehlen', 'tageslosung', 'differenz', 'bericht']) expect(all).toContain(`/hilfe/finanzen-zaehlen#${section}`);
    for (const section of ['kassenbuch', 'was-fehlt', 'zuordnung']) expect(all).toContain(`/hilfe/finanzen-teilkasse#${section}`);
    // closing.tsx builds the links from HELP.
    for (const section of ['abschluss', 'pruefliste', 'bankbestand', 'nachweis', 'wiederoeffnen']) expect(all).toContain(`\${HELP}#${section}`);
    expect(all).toContain("'/hilfe/finanzen-abschluss'");
    // audit.tsx too, its own HELP.
    for (const section of ['pruefseite', 'befangen', 'entwurf', 'stichprobe', 'unterschreiben', 'bericht']) expect(sources['./pages/audit.tsx']).toContain(`\${HELP}#${section}`);
    expect(all).toContain("'/hilfe/finanzen-pruefung'");
  });
});
