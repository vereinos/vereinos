import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { detectLanguage, LANGUAGES } from './i18n';
import { action, apiary, box, EMPTY_OBSERVATIONS, FakeServer, feedType, hive, inspection } from './test/fake-server';
import { button, click, field, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import {
  ACTION_TYPES,
  BOX_TYPES,
  BOX_VARIANTS,
  BUILTIN_FEED_TYPES,
  EDITABLE_ACTION_TYPES,
  FEED_ENTRY_UNITS,
  FEED_FORMS,
  HIVE_STATUSES,
  MAINTENANCE_COMPONENTS,
  MAINTENANCE_STATUSES,
} from './types';

function keys(obj: object, prefix = ''): string[] {
  return Object.entries(obj).flatMap(([k, v]) =>
    typeof v === 'object' && v !== null ? keys(v, `${prefix}${k}.`) : [`${prefix}${k}`],
  );
}

describe('locales', () => {
  it('de and en have the same keys', () => {
    expect(keys(de).sort()).toEqual(keys(en).sort());
  });

  it('have no empty texts', () => {
    for (const [name, locale] of Object.entries({ de, en })) {
      const empty = keys(locale).filter(
        (k) => !k.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown>)[p], locale),
      );
      expect(empty, name).toEqual([]);
    }
  });
});

describe('names', () => {
  const lookup = (locale: object, key: string) =>
    key.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], locale);
  const all = [
    ...BOX_VARIANTS.map((v) => `boxVariant.${v}`),
    ...BOX_TYPES.map((v) => `boxType.${v}`),
    ...ACTION_TYPES.map((v) => `actionType.${v}`),
    ...BUILTIN_FEED_TYPES.map((f) => `feedType.${f.id}`),
    ...FEED_ENTRY_UNITS.map((u) => `unit.${u}`),
    ...FEED_FORMS.map((f) => `feedForm.${f}`),
    ...MAINTENANCE_COMPONENTS.map((c) => `maintenance.component.${c}`),
    ...MAINTENANCE_STATUSES.map((c) => `maintenance.status.${c}`),
    ...HIVE_STATUSES.map((c) => `hiveStatus.${c}`),
  ];

  it('cover all 19 variants', () => {
    expect(BOX_VARIANTS).toHaveLength(19);
    expect(BUILTIN_FEED_TYPES).toHaveLength(10);
    expect(FEED_FORMS).toHaveLength(8);
  });

  for (const [name, locale] of Object.entries({ de, en })) {
    it(`${name} names every variant, box and action kind, feed type, form and unit`, () => {
      expect(all.filter((k) => typeof lookup(locale, k) !== 'string')).toEqual([]);
    });
  }
});

describe('detectLanguage', () => {
  it.each([
    [['en-GB', 'de'], 'en'],
    [['fr-FR', 'de-AT'], 'de'],
    [['fr', 'pl'], 'de'],
    [[], 'de'],
  ])('%j → %s', (preferred, want) => {
    expect(detectLanguage(preferred)).toBe(want);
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
      const texts = [...code.matchAll(/>([^<>{}();=[\]`'"]*[A-Za-zÄÖÜäöüß][^<>{}();=[\]`'"]*)</g)]
        .map((m) => m[1]!.trim())
        .filter(Boolean);
      expect(texts).toEqual([]);
    });
  }
});

describe('screens', () => {
  function seed(server: FakeServer) {
    server.apiaries = [apiary(), apiary({ id: 'a2', name: 'Geteilt', role: 'EDITOR', isShared: true, settings: { inspectionType: 'subjective' } })];
    server.hives = [
      hive({
        notes: 'n',
        installationDate: '2026-04-15T00:00:00.000Z',
        lastInspectionDate: '2026-10-25T12:00:00.000Z',
        boxes: [box()],
        hiveScore: { overallScore: 8, populationScore: 7, storesScore: 6, queenScore: null, warnings: [], confidence: 1 },
        lastInspectionWarnings: ['no_brood', 'swarm_preparation', 'supersedure'],
      }),
      hive({ id: 'h2', apiaryId: 'a2', inspectionType: 'subjective' }),
    ];
    server.inspections = [
      inspection({
        notes: 'x',
        observations: {
          ...EMPTY_OBSERVATIONS,
          strength: 12,
          queenSeen: true,
          swarmCells: false,
          broodPattern: 'spotty',
          additionalObservations: ['calm', 'healthy'],
          reminderObservations: ['low_stores'],
        },
        actions: [
          { id: 'x1', date: '2026-10-25T12:00:00.000Z', type: 'FEEDING', details: { type: 'FEEDING', amount: 2, unit: 'l', feedType: 'Sirup' } },
          { id: 'x2', date: '2026-10-25T12:00:00.000Z', type: 'FRAME', details: { type: 'FRAME', quantity: 2 } },
          { id: 'x3', date: '2026-10-25T12:00:00.000Z', type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', toStatus: 'DEAD' } },
          { id: 'x4', date: '2026-10-25T12:00:00.000Z', type: 'TREATMENT', notes: 'Oxalsäure' },
        ],
      }),
      inspection({ id: 'i2', hiveId: 'h2', isAllDay: true, status: 'SCHEDULED' }),
    ];
    server.feedTypes = [feedType()];
    server.actions = [
      action({ id: 'y1', type: 'MAINTENANCE', details: { type: 'MAINTENANCE', component: 'COVER', status: 'REPLACED' } }),
      action({ id: 'y2', type: 'NOTE', notes: 'n', details: { type: 'NOTE', content: 'n' } }),
      action({ id: 'y3', type: 'BOX_CONFIGURATION', details: { type: 'BOX_CONFIGURATION', totalBoxes: 2, totalFrames: 20 } }),
      action({ id: 'y4', type: 'SPLIT', details: { type: 'SPLIT', framesMoved: 1 } }),
      action({ id: 'y5', type: 'OTHER' }),
      action({ id: 'y6', type: 'FRAME', details: { type: 'FRAME', quantity: -1 } }),
      action({ id: 'y7', type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', fromStatus: 'ACTIVE', toStatus: 'SOLD' } }),
    ];
  }

  function missingKeys() {
    const missing: string[] = [];
    const i18nOptions = {
      fallbackLng: false as const,
      parseMissingKeyHandler: (key: string) => {
        missing.push(key);
        return key;
      },
    };
    return { missing, i18nOptions };
  }

  /** Opens every dialog of the page, every kind of action in its dialog, and shows the errors of the forms. */
  async function visit(paths: string[], language: (typeof LANGUAGES)[number], i18nOptions: ReturnType<typeof missingKeys>['i18nOptions']) {
    for (const path of paths) {
      const app = await renderApp({ path, language, i18nOptions });
      for (const b of app.container.querySelectorAll<HTMLButtonElement>('button')) {
        if (b.closest('dialog') || b.type === 'submit') continue;
        const name = b.textContent?.trim() || b.getAttribute('aria-label') || '';
        if (/Löschen|löschen|Delete|Archivieren|Archive|bearbeiten|Edit|Sorte anlegen|Add feed type/i.test(name)) await click(b);
        if (/^(Zarge hinzufügen|Add box)$/.test(name)) await click(b);
        if (/^(Aktion erfassen|Record action|Aktion hinzufügen|Add action)$/.test(name)) {
          // A valid kind saves and closes the dialog; then it opens again.
          const open = async () => {
            let d = [...document.querySelectorAll('dialog[open]')].find((x) => x.querySelector('select'));
            if (!d) {
              await click(b);
              d = [...document.querySelectorAll('dialog[open]')].find((x) => x.querySelector('select'))!;
            }
            return d;
          };
          for (const kind of EDITABLE_ACTION_TYPES) {
            const d = await open();
            await type(d.querySelector<HTMLSelectElement>('select')!, kind);
            await click(d.querySelector('button[type="submit"]'));
          }
          const d = await open();
          await type(d.querySelector<HTMLSelectElement>('select')!, 'FEEDING');
          for (const feed of ['__OTHER__', feedType().id]) {
            const select = [...d.querySelectorAll<HTMLSelectElement>('select')].find((x) => x.querySelector('optgroup'));
            if (select) await type(select, feed);
          }
        }
      }
      const submit = app.container.querySelector<HTMLButtonElement>('button[type="submit"]');
      if (submit && path.includes('create')) await click(submit);
    }
  }

  for (const language of LANGUAGES) {
    it(`render in ${language} without missing keys`, async () => {
      const { missing, i18nOptions } = missingKeys();
      const server = new FakeServer().install();
      seed(server);
      await visit(
        [
          '/apiaries',
          '/apiaries/create',
          '/apiaries/a1',
          '/apiaries/a1/edit',
          '/hives/create?apiaryId=a1',
          '/hives/h1/edit',
          '/hives/h2/inspections/create',
          '/inspections/i1',
          '/inspections/i2',
          '/nirgends',
        ],
        language,
        i18nOptions,
      );
      server.apiaries = [];
      await renderApp({ path: '/apiaries', language, i18nOptions });
      server.fail['GET /api/apiaries'] = 500;
      await renderApp({ path: '/apiaries', language, i18nOptions });
      server.fail['GET /api/apiaries'] = 403;
      await renderApp({ path: '/apiaries', language, i18nOptions });
      server.fail['GET /api/apiaries'] = 0;
      await renderApp({ path: '/apiaries', language, i18nOptions });
      setOnline(false);
      await renderApp({ path: '/apiaries/create', language, i18nOptions });
      server.fail['*'] = 401;
      await renderApp({ path: '/apiaries', language, i18nOptions });
      await renderApp({ path: '/apiaries', language, i18nOptions });
      expect(missing).toEqual([]);
    });

    // Feed types, archived hives, deleting for good and the origin, also offline.
    it(`render feed types and archived hives in ${language} without missing keys`, async () => {
      const { missing, i18nOptions } = missingKeys();
      const server = new FakeServer().install();
      seed(server);
      server.feedTypes = [feedType(), feedType({ id: '99999999-2222-4333-8444-555555555555', label: 'Alt', form: 'CANDY', density: null, archived: true })];
      server.hives.push(
        hive({ id: 'h3', status: 'ARCHIVED', parentHive: { id: 'h1', name: 'Volk 1', status: 'ACTIVE' } }),
        hive({ id: 'h4', status: 'DEAD', offspring: [{ id: 'h3', name: 'Volk 3', status: 'ARCHIVED' }] }),
      );
      await visit(['/feed-types', '/apiaries/a1', '/hives/h3', '/hives/h4'], language, i18nOptions);
      // The form with its errors, a taken name and every form.
      const app = await renderApp({ path: '/feed-types', language, i18nOptions });
      await click(button(app.container, language === 'de' ? 'Sorte anlegen' : 'Add feed type'));
      const d = document.querySelector('dialog[open]')!;
      const select = d.querySelector('select')!;
      for (const f of FEED_FORMS) await type(select, f);
      await type(select, 'SYRUP');
      await type(field(d, language === 'de' ? 'Dichte in g/ml (optional)' : 'Density in g/ml (optional)'), '9');
      await submit(d, language === 'de' ? 'Speichern' : 'Save');
      await type(field(d, 'Name'), 'Mein Sirup');
      await type(field(d, language === 'de' ? 'Zuckergehalt (%)' : 'Sugar content (%)'), '5');
      await type(field(d, language === 'de' ? 'Dichte in g/ml (optional)' : 'Density in g/ml (optional)'), '');
      await submit(d, language === 'de' ? 'Speichern' : 'Save');
      expect(d.textContent).toContain(language === 'de' ? 'Diese Sorte gibt es schon.' : 'This feed type already exists.');
      server.feedTypes = [];
      await renderApp({ path: '/feed-types', language, i18nOptions });
      setOnline(false);
      await visit(['/feed-types', '/apiaries/a1', '/hives/h3'], language, i18nOptions);
      expect(missing).toEqual([]);
    }, 30_000);

    // Boxes and actions: the hive, the configurator and the action dialogs, also offline.
    it(`render boxes and actions in ${language} without missing keys`, async () => {
      const { missing, i18nOptions } = missingKeys();
      const server = new FakeServer().install();
      seed(server);
      await visit(['/hives/h1', '/hives/h1/boxes', '/hives/h1/split', '/hives/h1/inspections/create', '/inspections/i1/edit'], language, i18nOptions);
      setOnline(false);
      await visit(['/hives/h1', '/hives/h1/boxes'], language, i18nOptions);
      expect(missing).toEqual([]);
    }, 30_000);
  }
});
