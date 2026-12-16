import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { initialPicked } from './pages/batch/batch-new';
import { saveApiaries, saveHives, savePlans, saveRound } from './lib/offline';
import { getSnapshot, listCommands, queueState } from './lib/queue';
import { apiary, FakeServer, hive, inspection, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, submit } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Round, RoundHive } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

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

function roundHive(over: Partial<RoundHive> & Pick<RoundHive, 'id' | 'name'>): RoundHive {
  return { status: 'ok', alerts: [], last: null, lastFeeding: null, lastTreatment: null, openInspectionId: null, doneInspectionId: null, ...over };
}

/** A overdue (Volk 1), B today (Volk 2), C without a plan (Volk 3). */
const ROUND: Round = {
  apiary: { id: 'a1', name: 'Garten am Bach' },
  hives: [
    roundHive({ id: 'h1', name: 'Volk 1', status: 'warn', openInspectionId: 'i1' }),
    roundHive({ id: 'h2', name: 'Volk 2', openInspectionId: 'i2' }),
    roundHive({ id: 'h3', name: 'Volk 3' }),
  ],
};
const HIVES = ROUND.hives.map((h) => hive({ id: h.id, name: h.name }));
const PLANS = [
  inspection({ id: 'i1', hiveId: 'h1', date: '2026-10-30T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
  inspection({ id: 'i2', hiveId: 'h2', date: '2026-11-02T15:00:00.000Z', status: 'SCHEDULED' }),
];

function seed(server: FakeServer, role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role })];
  server.hives = HIVES.map((h) => ({ ...h }));
  server.rounds = { a1: structuredClone(ROUND) };
  server.inspections = PLANS.map((i) => ({ ...i }));
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

const box = (app: { container: HTMLElement }, name: string) => field(app.container, name);
const ticked = (app: { container: HTMLElement }) => ['Volk 1', 'Volk 2', 'Volk 3'].filter((n) => box(app, n).checked);
const HINT = 'Vorausgewählt sind die fälligen Völker. Du kannst die Auswahl ändern.';
const sent = (server: FakeServer) => server.sent.map((s) => `${s.method} ${s.path}`);
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';

describe('initialPicked', () => {
  it('ticks all without the parameter, else only listed hives of the round, each once', () => {
    expect([...initialPicked(ROUND, null)]).toEqual(['h1', 'h2', 'h3']);
    expect([...initialPicked(ROUND, 'h2')]).toEqual(['h2']);
    // Order of the round, not of the parameter; unknown and repeated IDs drop out.
    expect([...initialPicked(ROUND, 'h3,hx,h1,h3')]).toEqual(['h1', 'h3']);
    expect([...initialPicked(ROUND, 'hx')]).toEqual([]);
    expect([...initialPicked(ROUND, '')]).toEqual([]);
  });
});

describe('a new batch inspection with ?hives=', () => {
  it('ticks only the hives listed, says so, and creates exactly the selection changed before the start', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/batch/new?hives=h2' });
    expect(ticked(app)).toEqual(['Volk 2']);
    expect(app.text()).toContain(HINT);
    // All active hives of the round stay in the list.
    expect([...app.container.querySelectorAll('fieldset ol li')].map((li) => li.textContent?.trim())).toEqual(['Volk 1', 'Volk 2', 'Volk 3']);
    const hint = app.container.querySelector('#batch-preselected')!;
    expect(app.container.querySelector('fieldset')?.getAttribute('aria-describedby')?.split(' ')).toContain(hint.id);

    await click(box(app, 'Volk 1').closest('label'));
    await click(box(app, 'Volk 2').closest('label'));
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect'));
    const id = server.batches[0]!.id;
    expect(id).toMatch(UUID_V4);
    expect(server.lastBody('POST', '/api/batch-inspections')).toEqual({
      id,
      name: 'Durchsicht 02.11.2026',
      apiaryId: 'a1',
      hiveIds: ['h1'],
    });
    expect(sent(server).slice(-2)).toEqual(['POST /api/batch-inspections', `POST /api/batch-inspections/${id}/start`]);
    expect(app.path()).toBe(`/batch-inspections/${id}/inspect`);
  });

  it('drops an unknown ID; only unknown ones tick nothing and "Starten" asks for a hive', async () => {
    let server = new FakeServer().install();
    seed(server);
    let app = await renderApp({ path: '/apiaries/a1/batch/new?hives=hx,h3' });
    expect(ticked(app)).toEqual(['Volk 3']);

    server = new FakeServer().install();
    seed(server);
    app = await renderApp({ path: '/apiaries/a1/batch/new?hives=hx' });
    expect(ticked(app)).toEqual([]);
    expect(app.text()).toContain(HINT);
    await submit(app.container, 'Starten');
    expect(app.text()).toContain('Bitte mindestens ein Volk auswählen.');
    expect(server.sent).toEqual([]);
  });

  it('without the parameter ticks all, without the hint', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1/batch/new' });
    expect(ticked(app)).toEqual(['Volk 1', 'Volk 2', 'Volk 3']);
    expect(app.text()).not.toContain(HINT);
    expect(app.container.querySelector('fieldset')?.getAttribute('aria-describedby')).toBe('batch-hives-hint');
  });

  it('is a forbidden page for viewers, with the parameter too', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    const app = await renderApp({ path: '/apiaries/a1/batch/new?hives=h2' });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(server.sent).toEqual([]);
  });
});

describe('from "Heute" at the apiary to the end', () => {
  it('preselects hive B, starts and completes its planned inspection', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    const due = section(app.container, 'Fällige Durchsichten')!;
    await click(button(due, 'Sammel-Durchsicht starten mit den Völkern unter „Heute“'));
    expect(app.path()).toBe('/apiaries/a1/batch/new?hives=h2');
    await until(() => !!queryButton(app.container, 'Starten'));
    expect(ticked(app)).toEqual(['Volk 2']);
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect') && app.text().includes('Volk 1 von 1'));
    const id = server.batches[0]!.id;
    // The label names the day once the planned inspection has loaded.
    await until(() => app.text().includes('Geplante Durchsicht vom 02.11.2026 damit erledigen'));
    const tick = field(app.container, 'Geplante Durchsicht vom 02.11.2026 damit erledigen');
    expect(tick.checked).toBe(true);
    await submit(app.container, 'Speichern und weiter');
    expect(sent(server).slice(-2)).toEqual([`POST /api/batch-inspections/${id}/inspect`, 'PATCH /api/inspections/i2']);
    expect(server.lastBody('PATCH', '/api/inspections/i2')).toEqual({ status: 'CANCELLED', ifOpen: true });
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    // Hive A stays planned: it was not in the batch.
    expect(server.inspections.find((i) => i.id === 'i1')!.status).toBe('OVERDUE');
  });
});

describe('from the due inspections without network', () => {
  /** The device as after opening the apiary and its batch inspection with network an hour ago. */
  async function stored({ round = true }: { round?: boolean } = {}) {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', HIVES, BEFORE);
    await savePlans('a1', PLANS, BEFORE);
    if (round) await saveRound(structuredClone(ROUND), BEFORE);
  }

  function offline() {
    const server = new FakeServer().install();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    return server;
  }

  it('queues create and start with the preselection, and completing the plan', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!section(app.container, 'Fällige Durchsichten') && !!queryButton(app.container, 'Sammel-Durchsicht starten'));
    await click(button(section(app.container, 'Fällige Durchsichten')!, 'Sammel-Durchsicht starten mit den Völkern unter „Heute“'));
    expect(app.path()).toBe('/apiaries/a1/batch/new?hives=h2');
    await until(() => !!app.container.querySelector('fieldset'));
    expect(ticked(app)).toEqual(['Volk 2']);
    await submit(app.container, 'Starten');
    await until(() => app.path().endsWith('/inspect') && app.text().includes('Volk 1 von 1'));
    await until(() => !!app.container.querySelector('input[type="checkbox"]:checked'));
    await submit(app.container, 'Speichern und weiter');
    await until(() => app.text().includes('Sammel-Durchsicht fertig'));
    const entries = await listCommands();
    expect(entries.map((e) => e.kind)).toEqual(['batch.create', 'batch.start', 'batch.inspect', 'plan.cancel']);
    expect(entries[0]!.body).toMatchObject({ apiaryId: 'a1', hiveIds: ['h2'] });
    expect(entries[3]!.body).toEqual({ status: 'CANCELLED', ifOpen: true });
    await until(() => chip() === '4 warten auf Übertragung');
    expect(server.sent).toEqual([]);
    expect(queueState().entries).toHaveLength(4);
  });

  it('shows no button without the round on the device', async () => {
    await stored({ round: false });
    offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    await flush();
    expect(await getSnapshot('round:a1')).toBeUndefined();
    expect(queryButton(app.container, 'Sammel-Durchsicht starten')).toBeUndefined();
  });

  it('with network but a silent module (status 0) shows the button only with the round on the device', async () => {
    await stored({ round: false });
    const server = new FakeServer().install();
    seed(server);
    server.fail['*'] = 0;
    let app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!section(app.container, 'Fällige Durchsichten') && app.text().includes('Volk 2'));
    await flush();
    expect(queryButton(app.container, 'Sammel-Durchsicht starten')).toBeUndefined();

    app.container.remove();
    await saveRound(structuredClone(ROUND), BEFORE);
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!queryButton(app.container, 'Sammel-Durchsicht starten'));
  });
});
