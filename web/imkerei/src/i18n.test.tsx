import { describe, expect, it } from 'vitest';
import de from './locales/de.json';
import en from './locales/en.json';
import { detectLanguage, LANGUAGES } from './i18n';
import { apiary, EMPTY_OBSERVATIONS, FakeServer, hive, inspection } from './test/fake-server';
import { click, renderApp } from './test/helpers';
import { setOnline } from './test/setup';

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
        boxes: [{ id: 'b', position: 0, frameCount: 10, maxFrameCount: 10, type: 'BROOD' }],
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
  }

  for (const language of LANGUAGES) {
    it(`render in ${language} without missing keys`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const server = new FakeServer().install();
      seed(server);
      const paths = [
        '/apiaries',
        '/apiaries/create',
        '/apiaries/a1',
        '/apiaries/a1/edit',
        '/hives/create?apiaryId=a1',
        '/hives/h1',
        '/hives/h1/edit',
        '/hives/h1/inspections/create',
        '/hives/h2/inspections/create',
        '/inspections/i1',
        '/inspections/i1/edit',
        '/inspections/i2',
        '/nirgends',
      ];
      for (const path of paths) {
        const app = await renderApp({ path, language, i18nOptions });
        // Open the dialogs and show the errors of the forms.
        for (const b of app.container.querySelectorAll<HTMLButtonElement>('button')) {
          if (b.closest('dialog') || b.type === 'submit') continue;
          if (/Löschen|Delete|Archivieren|Archive/.test(b.textContent ?? '')) await click(b);
        }
        const submit = app.container.querySelector<HTMLButtonElement>('button[type="submit"]');
        if (submit && path.includes('create')) await click(submit);
      }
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
  }
});
