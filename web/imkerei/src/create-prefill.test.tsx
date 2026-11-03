import type { InitOptions } from 'i18next';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives, saveInspections } from './lib/offline';
import { enqueue } from './lib/queue';
import { createInspectionCommand } from './lib/save';
import { apiary, EMPTY_OBSERVATIONS, FakeServer, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, submit } from './test/helpers';
import { setOnline } from './test/setup';
import type { Language } from './i18n';
import type { Inspection } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);
const BASE = '2026-11-01T08:00:00.000Z';

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

/** Completed ten days ago: strength 7, three honey frames. */
const LAST = inspection({
  id: 'i0',
  date: '2026-10-24T10:00:00.000Z',
  notes: 'Alte Notiz',
  observations: { ...EMPTY_OBSERVATIONS, strength: 7, honeyFrames: 3, queenSeen: true },
});
/** The same, but 91 days ago. */
const OLD = { ...LAST, id: 'i8', date: '2026-08-04T10:00:00.000Z' };

/** Planned for today. */
const PLAN = inspection({ id: 'p1', date: '2026-11-03T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED', updatedAt: BASE });

function seed(server: FakeServer, inspections: Inspection[] = [LAST]) {
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = inspections.map((i) => structuredClone(i));
  return server;
}

/** Rounds rather than time: Date is fake here. */
async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error(`condition not met: ${document.body.textContent?.slice(0, 600)}`);
}

const value = (root: ParentNode, label: string) => field<HTMLInputElement | HTMLSelectElement>(root, label).value;

/** "Neue Durchsicht" on the page of the hive, up to the form. */
async function openNew({ language = 'de', i18nOptions = {} }: { language?: Language; i18nOptions?: InitOptions } = {}) {
  const app = await renderApp({ path: '/hives/h1', language, i18nOptions });
  const link = () => app.container.querySelector('a[href="/hives/h1/inspections/create"]');
  await until(() => !!link());
  await click(link());
  await until(() => app.path() === '/hives/h1/inspections/create' && !!app.container.querySelector('textarea'));
  return app;
}

describe('"Neue Durchsicht" with network', () => {
  it('starts with the carried fields of the last inspection; "Übernommene Werte leeren" empties them', async () => {
    const server = seed(new FakeServer().install());
    const app = await openNew();
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 24.10.2026: Stärke, Honigrähmchen. Bitte prüfen.');
    expect(value(app.container, 'Stärke')).toBe('7');
    expect(value(app.container, 'Honig')).toBe('3');
    // Only the carried fields: the findings of that day stay empty.
    expect(value(app.container, 'Königin gesehen')).toBe('');
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('');
    expect(value(app.container, 'Status')).toBe('COMPLETED');
    expect(value(app.container, 'Datum')).toBe('2026-11-03');
    await click(button(app.container, 'Übernommene Werte leeren'));
    expect(value(app.container, 'Stärke')).toBe('');
    expect(value(app.container, 'Honig')).toBe('');
    expect(app.text()).not.toContain('Vorbelegt aus');
    expect(app.text()).toContain('Übernommene Werte geleert.');
    await submit(app.container, 'Speichern');
    await until(() => server.sent.some((s) => s.method === 'POST'));
    expect(server.lastBody('POST', '/api/inspections')).toMatchObject({ hiveId: 'h1', observations: { strength: null, honeyFrames: null } });
  });

  it('reads the history once: saving does not load the list of the hive anew', async () => {
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!app.container.querySelector('textarea'));
    const lists = () => server.calls().filter((c) => c.startsWith('GET ') && c.includes('/api/inspections?hiveId=h1')).length;
    expect(lists()).toBe(1);
    await submit(app.container, 'Speichern');
    await until(() => app.path().startsWith('/inspections/'));
    await flush();
    expect(lists()).toBe(1);
  });

  it.each([
    ['without an inspection before', []],
    ['with one older than 90 days only', [OLD]],
    ['with a plan only', [PLAN]],
  ])('carries nothing %s', async (_, inspections) => {
    seed(new FakeServer().install(), inspections);
    const app = await openNew();
    expect(value(app.container, 'Stärke')).toBe('');
    expect(app.text()).not.toContain('Vorbelegt aus');
    expect(queryButton(app.container, 'Übernommene Werte leeren')).toBeUndefined();
  });

  it('from "Neu erfassen" in /queue the refused inspection is the start, not the history', async () => {
    await bindTab(ME, BEFORE);
    seed(new FakeServer().install());
    const cmd = createInspectionCommand({
      hiveId: 'h1',
      date: '2026-11-03T08:30:00.000Z',
      isAllDay: false,
      status: 'COMPLETED',
      notes: 'Notiz A',
      observations: { strength: 4 },
    });
    const e = await enqueue({ ...cmd, kind: 'inspection.create' }, { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' }, 'h1');
    const app = await renderApp({ path: '/hives/h1/inspections/create', state: { from: e.id } });
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen')?.value === 'Notiz A');
    expect(value(app.container, 'Stärke')).toBe('4');
    expect(value(app.container, 'Honig')).toBe('');
    expect(app.text()).toContain('Vorbelegt mit der Durchsicht, die nicht angenommen wurde.');
    expect(app.text()).not.toContain('Vorbelegt aus');
  });

  it('a silent module (status 0) takes the inspections on the device', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive()], BEFORE);
    await saveInspections('a1', [LAST], BEFORE);
    // The module would know none: the values can only come from the device.
    const server = seed(new FakeServer().install(), []);
    server.fail['GET /api/inspections'] = 0;
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!app.container.querySelector('textarea'));
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 24.10.2026');
    expect(value(app.container, 'Stärke')).toBe('7');
  });
});

describe('"Neue Durchsicht" without network', () => {
  async function stored(inspections: Inspection[]) {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive()], BEFORE);
    await saveInspections('a1', inspections, BEFORE);
    const server = seed(new FakeServer().install());
    server.fail['*'] = 0;
    setOnline(false);
  }

  it('prefills from the inspections on the device', async () => {
    await stored([LAST]);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!app.container.querySelector('textarea'));
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 24.10.2026: Stärke, Honigrähmchen. Bitte prüfen.');
    expect(value(app.container, 'Stärke')).toBe('7');
    expect(value(app.container, 'Honig')).toBe('3');
    await click(button(app.container, 'Übernommene Werte leeren'));
    expect(value(app.container, 'Stärke')).toBe('');
  });

  it('carries nothing from an inspection on the device older than 90 days', async () => {
    await stored([OLD]);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!app.container.querySelector('textarea'));
    expect(value(app.container, 'Stärke')).toBe('');
    expect(app.text()).not.toContain('Vorbelegt aus');
  });
});

describe('the prefill of "Neue Durchsicht" in every language', () => {
  it.each(['de', 'en'] as const)('%s has no missing keys', async (language) => {
    const missing: string[] = [];
    const i18nOptions = {
      fallbackLng: false as const,
      parseMissingKeyHandler: (key: string) => {
        missing.push(key);
        return key;
      },
    };
    seed(new FakeServer().install());
    const app = await openNew({ language, i18nOptions });
    expect(app.text()).toContain(language === 'de' ? 'Vorbelegt aus' : 'Prefilled from');
    await click(button(app.container, language === 'de' ? 'Übernommene Werte leeren' : 'Clear values taken over'));
    expect(missing).toEqual([]);
  });
});
