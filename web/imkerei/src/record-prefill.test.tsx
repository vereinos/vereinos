import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { offlineHiveById, saveApiaries, saveHives, saveInspections, savePlans } from './lib/offline';
import { getSnapshot, listCommands, putSnapshot } from './lib/queue';
import { action, apiary, EMPTY_OBSERVATIONS, FakeServer, hive, inspection, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { Hive, Inspection } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);
const BASE = '2026-11-01T08:00:00.000Z';
const WEEKLY = { inspection: { frequencyDays: 7, calendarEnabled: true } };

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** The last completed inspection a week ago: what is carried and what is not. */
const LAST = inspection({
  id: 'i0',
  date: '2026-10-27T10:00:00.000Z',
  notes: 'Alte Notiz',
  observations: {
    ...EMPTY_OBSERVATIONS,
    strength: 8,
    totalFrames: 10,
    honeyFrames: 3,
    pollenFrames: 2,
    queenSeen: true,
    swarmCells: false,
    eggsFrames: 2,
    cappedBroodFrames: 4,
    additionalObservations: ['calm'],
    reminderObservations: ['needs_super'],
  },
  actions: [action({ id: 'y1', type: 'OTHER', inspectionId: 'i0' })],
});

/** Planned for today, with a note. */
const PLAN = inspection({
  id: 'p1',
  date: '2026-11-03T11:00:00.000Z',
  isAllDay: true,
  status: 'SCHEDULED',
  notes: 'Weiselzelle prüfen',
  updatedAt: BASE,
  observations: { ...EMPTY_OBSERVATIONS, additionalObservations: [], reminderObservations: [] },
});

function seed(server: FakeServer, { inspections = [LAST, PLAN], hive: over = {} }: { inspections?: Inspection[]; hive?: Partial<Hive> } = {}) {
  server.apiaries = [apiary()];
  server.hives = [hive({ settings: WEEKLY, ...over })];
  server.inspections = inspections.map((i) => structuredClone(i));
  return server;
}

const value = (root: ParentNode, label: string) => field<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>(root, label).value;
const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');

function card(root: ParentNode): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === 'Nächste Durchsicht planen');
  return h?.closest('section') ?? undefined;
}

async function openRecord(path = '/inspections/p1/record') {
  const app = await renderApp({ path });
  await until(() => !!app.container.querySelector('textarea'));
  return app;
}

describe('recording a planned inspection with network', () => {
  it('starts completed, today, now, with the note of the plan and the carried fields of the last inspection, marked', async () => {
    seed(new FakeServer().install());
    const app = await openRecord();
    expect(app.container.querySelector('h1')?.textContent).toBe('Durchsicht erfassen');
    expect(value(app.container, 'Status')).toBe('COMPLETED');
    expect(value(app.container, 'Datum')).toBe('2026-11-03');
    expect(value(app.container, 'Uhrzeit')).toBe('10:00');
    expect(value(app.container, 'Notizen')).toBe('Weiselzelle prüfen');
    expect(value(app.container, 'Stärke')).toBe('8');
    expect(value(app.container, 'Rähmchen gesamt')).toBe('10');
    expect(value(app.container, 'Honig')).toBe('3');
    expect(value(app.container, 'Pollen')).toBe('2');
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 27.10.2026: Rähmchen gesamt, Stärke, Honigrähmchen, Pollenrähmchen. Bitte prüfen.');
    const strength = field(app.container, 'Stärke');
    expect(document.getElementById(strength.getAttribute('aria-describedby')!.split(' ')[0]!)?.textContent).toContain(
      'Übernommen aus der Durchsicht vom 27.10.2026.',
    );
    // Findings of the day, brood, behaviour, notes and actions of the last one stay empty.
    expect(value(app.container, 'Königin gesehen')).toBe('');
    expect(value(app.container, 'Schwarmzellen')).toBe('');
    expect(value(app.container, 'Eier')).toBe('');
    expect(value(app.container, 'Verdeckelte Brut')).toBe('');
    expect(field<HTMLInputElement>(app.container, 'Ruhig').checked).toBe(false);
    expect(app.text()).not.toContain('Alte Notiz');
    expect(app.text()).toContain('Noch keine Aktionen an dieser Durchsicht.');
  });

  it('"Übernommene Werte leeren" empties only the carried fields', async () => {
    const server = seed(new FakeServer().install());
    const app = await openRecord();
    await type(field(app.container, 'Eier'), '2');
    await click(button(app.container, 'Übernommene Werte leeren'));
    for (const label of ['Stärke', 'Rähmchen gesamt', 'Honig', 'Pollen']) expect(value(app.container, label)).toBe('');
    expect(value(app.container, 'Eier')).toBe('2');
    expect(value(app.container, 'Notizen')).toBe('Weiselzelle prüfen');
    expect(app.text()).not.toContain('Vorbelegt aus');
    expect(status(app.container)).toContain('Übernommene Werte geleert.');
    await submit(app.container, 'Speichern');
    await until(() => server.sent.length > 0);
    expect(server.lastBody('PATCH', '/api/inspections/p1')).toMatchObject({
      status: 'COMPLETED',
      observations: { strength: null, totalFrames: null, eggsFrames: 2 },
    });
  });

  it('saving without a change sends PATCH with COMPLETED and ifUpdatedAt, then the hive suggests the next one', async () => {
    const server = seed(new FakeServer().install());
    const app = await openRecord();
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/hives/h1');
    const body = server.lastBody('PATCH', '/api/inspections/p1') as Record<string, unknown>;
    expect(body).toMatchObject({
      status: 'COMPLETED',
      isAllDay: false,
      notes: 'Weiselzelle prüfen',
      ifUpdatedAt: BASE,
      observations: { strength: 8, totalFrames: 10, honeyFrames: 3, pollenFrames: 2, queenSeen: null, eggsFrames: null },
    });
    expect(body.date).toBe(NOW.toISOString());
    expect(body).not.toHaveProperty('actions');
    await until(() => !!card(app.container));
    const c = card(app.container)!;
    expect(document.activeElement).toBe(c.querySelector('h2'));
    expect(value(c, 'Datum')).toBe('2026-11-10');
    expect(c.textContent).toContain('Vorschlag: 7 Tage nach dieser Durchsicht');
  });

  it('keeps the observations of a plan that has some, and carries nothing', async () => {
    const own = { ...PLAN, observations: { ...PLAN.observations, strength: 5, queenSeen: true } };
    seed(new FakeServer().install(), { inspections: [LAST, own] });
    const app = await openRecord();
    expect(value(app.container, 'Stärke')).toBe('5');
    expect(value(app.container, 'Königin gesehen')).toBe('yes');
    expect(value(app.container, 'Rähmchen gesamt')).toBe('');
    expect(app.text()).not.toContain('Vorbelegt aus');
    expect(queryButton(app.container, 'Übernommene Werte leeren')).toBeUndefined();
  });

  it('carries only what the subjective mode shows', async () => {
    const last = { ...LAST, observations: { ...LAST.observations, honeyStores: 6, pollenStores: 4 } };
    const server = seed(new FakeServer().install(), { inspections: [last, PLAN], hive: { inspectionType: 'subjective' } });
    const app = await openRecord();
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 27.10.2026: Stärke, Honigvorräte, Pollenvorräte. Bitte prüfen.');
    expect(value(app.container, 'Honigvorräte')).toBe('6');
    await submit(app.container, 'Speichern');
    await until(() => server.sent.length > 0);
    expect(server.lastBody('PATCH', '/api/inspections/p1')).toMatchObject({ observations: { strength: 8, honeyStores: 6, pollenStores: 4, totalFrames: null } });
  });

  it('goes to /edit for an inspection that is completed already, without prefill', async () => {
    seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/i0/record' });
    await until(() => !!app.container.querySelector('textarea'));
    expect(app.path()).toBe('/inspections/i0/edit');
    expect(app.container.querySelector('h1')?.textContent).toBe('Durchsicht bearbeiten');
    expect(value(app.container, 'Notizen')).toBe('Alte Notiz');
    expect(value(app.container, 'Datum')).toBe('2026-10-27');
    expect(app.text()).not.toContain('Vorbelegt aus');
  });

  it('carries nothing without an inspection before, or with one older than 90 days, cancelled or planned', async () => {
    const old = { ...LAST, id: 'i8', date: '2026-08-04T10:00:00.000Z' };
    const cancelled = { ...LAST, id: 'i9', status: 'CANCELLED' as const };
    const later = { ...LAST, id: 'i7', date: '2026-11-03T12:00:00.000Z' };
    seed(new FakeServer().install(), { inspections: [old, cancelled, later, PLAN] });
    const app = await openRecord();
    expect(value(app.container, 'Status')).toBe('COMPLETED');
    expect(value(app.container, 'Stärke')).toBe('');
    expect(app.text()).not.toContain('Vorbelegt aus');
  });
});

describe('the card "Nächste Durchsicht planen"', () => {
  /** Records the plan on the day before; ends on the page of the hive. */
  async function recorded() {
    const app = await openRecord();
    await type(field(app.container, 'Datum'), '2026-11-02');
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/hives/h1');
    await until(() => app.text().includes('Geplante Durchsichten'));
    return app;
  }

  it('suggests the day recorded plus the frequency; "Planen" sends one plan, SCHEDULED and all day', async () => {
    const server = seed(new FakeServer().install());
    const app = await recorded();
    await until(() => !!card(app.container));
    const c = card(app.container)!;
    expect(value(c, 'Datum')).toBe('2026-11-09');
    await submit(c, 'Planen');
    await until(() => !card(app.container));
    const plan = server.lastBody('POST', '/api/inspections') as Record<string, unknown>;
    expect(plan).toMatchObject({ hiveId: 'h1', isAllDay: true, status: 'SCHEDULED', date: '2026-11-09T11:00:00.000Z' });
    expect(plan.id).toMatch(UUID_V4);
    expect(status(app.container)).toContain('Nächste Durchsicht für den 09.11.2026 geplant.');
    expect(app.state()).toBeNull();
  });

  it('"Jetzt nicht" closes it; it does not come back on a reload', async () => {
    const server = seed(new FakeServer().install());
    const app = await recorded();
    await until(() => !!card(app.container));
    await click(button(card(app.container)!, 'Jetzt nicht'));
    expect(card(app.container)).toBeUndefined();
    expect(server.sent.filter((s) => s.method === 'POST')).toEqual([]);
    expect(app.state()).toBeNull();
    app.container.remove();
    const again = await renderApp({ path: '/hives/h1' });
    await until(() => again.text().includes('Geplante Durchsichten'));
    expect(card(again.container)).toBeUndefined();
  });

  it('is not there while an open plan of the hive lies after the day recorded', async () => {
    const next = inspection({ id: 'p2', date: '2026-11-08T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' });
    seed(new FakeServer().install(), { inspections: [LAST, PLAN, next] });
    const app = await recorded();
    await flush();
    expect(card(app.container)).toBeUndefined();
  });

  it('is not there for a viewer or an archived hive', async () => {
    const server = seed(new FakeServer().install());
    server.apiaries = [apiary({ role: 'VIEWER' })];
    let app = await renderApp({ path: '/hives/h1', state: { planNext: { day: '2026-11-03', recorded: 'p1' } } });
    await until(() => app.text().includes('Geplante Durchsichten'));
    expect(card(app.container)).toBeUndefined();
    app.container.remove();
    server.apiaries = [apiary()];
    server.hives = [hive({ settings: WEEKLY, status: 'ARCHIVED' })];
    app = await renderApp({ path: '/hives/h1', state: { planNext: { day: '2026-11-03', recorded: 'p1' } } });
    await until(() => app.text().includes('Volk 1'));
    await flush();
    expect(card(app.container)).toBeUndefined();
  });
});

describe('recording a planned inspection without network', () => {
  async function stored(hives: Hive[] = [hive({ settings: WEEKLY })]) {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', hives, BEFORE);
    await savePlans('a1', [PLAN], BEFORE);
    await saveInspections('a1', [LAST], BEFORE);
  }

  function offline() {
    const server = seed(new FakeServer().install());
    server.fail['*'] = 0;
    setOnline(false);
    return server;
  }

  it('prefills from insp:, saves exactly one plan.record with ifOpen and COMPLETED, no request; the card plans into the queue', async () => {
    await stored();
    const server = offline();
    const app = await openRecord();
    expect(value(app.container, 'Status')).toBe('COMPLETED');
    expect(value(app.container, 'Stärke')).toBe('8');
    expect(value(app.container, 'Königin gesehen')).toBe('');
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 27.10.2026');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 1);
    const [first] = await listCommands();
    expect(first).toMatchObject({ kind: 'plan.record', path: '/api/inspections/p1' });
    expect(first!.body).toMatchObject({ status: 'COMPLETED', ifOpen: true, ifUpdatedAt: BASE, observations: { strength: 8, queenSeen: null } });
    await until(() => app.path() === '/hives/h1');
    await until(() => !!card(app.container));
    const c = card(app.container)!;
    expect(value(c, 'Datum')).toBe('2026-11-10');
    expect(c.textContent).toContain('Ohne Netz – wird später übertragen.');
    await submit(c, 'Planen');
    await until(async () => (await listCommands()).length === 2);
    const plans = (await listCommands()).filter((e) => e.kind === 'plan.create');
    expect(plans).toHaveLength(1);
    expect(plans[0]!.body).toMatchObject({ hiveId: 'h1', status: 'SCHEDULED', isAllDay: true, date: '2026-11-10T11:00:00.000Z' });
    await until(() => !card(app.container));
    expect(status(app.container)).toContain('Planung für Volk 1 ohne Netz gespeichert – wird später übertragen.');
    expect(server.calls().filter((c) => !c.startsWith('GET'))).toEqual([]);
  });

  it('without the frequency in hives: (older snapshot) the day starts at today with a hint, never at 7 days', async () => {
    await stored();
    const snap = await getSnapshot<Record<string, unknown>[]>('hives:a1');
    await putSnapshot({ ...snap!, data: snap!.data.map(({ frequencyDays: _, ...h }) => h) });
    offline();
    const app = await renderApp({ path: '/hives/h1', state: { planNext: { day: '2026-11-03', recorded: 'p1' } } });
    await until(() => !!card(app.container));
    const c = card(app.container)!;
    expect(value(c, 'Datum')).toBe('2026-11-03');
    expect(c.textContent).toContain('Ohne Netz ist die Häufigkeit nicht bekannt – Tag selbst wählen.');
  });

  it('is not there while a plan on the device lies after the day recorded', async () => {
    await stored();
    await savePlans('a1', [PLAN, { ...PLAN, id: 'p2', date: '2026-11-07T11:00:00.000Z', notes: null }], BEFORE);
    offline();
    const app = await renderApp({ path: '/hives/h1', state: { planNext: { day: '2026-11-03', recorded: 'p1' } } });
    await until(() => app.text().includes('Geplante Durchsichten'));
    await flush();
    expect(card(app.container)).toBeUndefined();
  });
});

describe('the frequency in hives:', () => {
  it('saveHives keeps frequencyDays and the minimal hive reads it; an older snapshot without it still works', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive({ settings: { inspection: { frequencyDays: 3, calendarEnabled: false } } })], BEFORE);
    expect((await getSnapshot<Record<string, unknown>[]>('hives:a1'))?.data[0]).toMatchObject({ id: 'h1', frequencyDays: 3 });
    expect((await offlineHiveById('h1', NOW))?.settings?.inspection?.frequencyDays).toBe(3);

    await putSnapshot({ key: 'hives:a1', at: BEFORE.toISOString(), data: [{ id: 'h1', name: 'Volk 1', status: 'ACTIVE', apiaryId: 'a1', inspectionType: 'data_driven' }] });
    const old = await offlineHiveById('h1', NOW);
    expect(old).toMatchObject({ id: 'h1', name: 'Volk 1' });
    expect(old?.settings).toBeUndefined();
  });

  it('without settings from the module it keeps the default of the module', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive()], BEFORE);
    expect((await getSnapshot<Record<string, unknown>[]>('hives:a1'))?.data[0]?.frequencyDays).toBe(7);
  });
});
