import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { localInspection, localInspections } from './lib/insp-local';
import { plansKey, saveApiaries, saveHives, savePlans, type StoredPlan } from './lib/offline';
import { enqueue, getMeta, getSnapshot, listCommands, putMeta, replaceOrAdd } from './lib/queue';
import { patchCommand } from './test/queue-store';
import { planCreateCommand, planRecordCommand, planRescheduleCommand, updateInspectionCommand } from './lib/save';
import { plansKeepable, startSync, syncNow } from './lib/sync';
import { apiary, FakeServer, hive, inspection, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, field, flush, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Inspection } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);
const BASE = '2026-11-01T08:00:00.000Z';
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };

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

/** Planned for today, with a note, as the module sends it. */
const PLAN = inspection({ id: 'p1', date: '2026-11-03T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED', notes: 'Weiselzelle prüfen', updatedAt: BASE });

/** The device as after loading the apiary an hour ago. */
async function stored({ role = 'OWNER', plans = [PLAN] }: { role?: ApiaryRole; plans?: Inspection[] } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', [hive()], BEFORE);
  await savePlans('a1', plans, BEFORE);
}

function seed(server: FakeServer, plans: Inspection[] = [PLAN]) {
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = plans.map((p) => structuredClone(p));
  return server;
}

function offline(server = new FakeServer().install()) {
  seed(server);
  server.fail['*'] = 0;
  setOnline(false);
  return server;
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

function named(root: ParentNode, prefix: string): HTMLElement | undefined {
  return [...root.querySelectorAll<HTMLElement>('button, a')].find((e) => e.getAttribute('aria-label')?.startsWith(prefix));
}

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');
const writes = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));

describe('localInspection of a plan', () => {
  it('a plan of plan: with updatedAt and without observations and actions is recordable, with its notes and base', async () => {
    await stored();
    const p = await localInspection('p1', NOW);
    expect(p).toMatchObject({ id: 'p1', hiveId: 'h1', planned: true, recordable: true, notes: 'Weiselzelle prüfen', updatedAt: BASE, status: 'SCHEDULED' });
  });

  it('is not recordable without updatedAt (stored before), with observations or actions, or with a conflict', async () => {
    await stored({ plans: [{ ...PLAN, updatedAt: undefined }] });
    expect(await localInspection('p1', NOW)).toMatchObject({ planned: true });
    expect((await localInspection('p1', NOW))?.recordable).toBeUndefined();

    await stored({ plans: [{ ...PLAN, observations: { ...PLAN.observations, strength: 7 } }] });
    expect((await localInspection('p1', NOW))?.recordable).toBeUndefined();

    await stored();
    const moved = await enqueue({ ...planRescheduleCommand('p1', { date: '2026-11-05T11:00:00.000Z' }), kind: 'plan.reschedule' }, LABEL, 'h1');
    await patchCommand({ ...moved, state: 'conflict', status: 409 });
    expect(await localInspection('p1', NOW)).toMatchObject({ planned: true, conflict: true });
    expect((await localInspection('p1', NOW))?.recordable).toBeUndefined();
  });

  it('a waiting move keeps it recordable, without the base; a plan of a waiting plan.create is recordable', async () => {
    await stored();
    await enqueue({ ...planRescheduleCommand('p1', { date: '2026-11-05T11:00:00.000Z' }), kind: 'plan.reschedule' }, LABEL, 'h1');
    const moved = await localInspection('p1', NOW);
    expect(moved).toMatchObject({ recordable: true, date: '2026-11-05T11:00:00.000Z', pending: true });
    expect(moved?.updatedAt).toBeUndefined();

    const create = await enqueue({ ...planCreateCommand({ hiveId: 'h1', date: '2026-11-06T11:00:00.000Z', isAllDay: true, notes: 'Neu' }), kind: 'plan.create' }, LABEL, 'h1');
    const fresh = await localInspection(String(create.body.id), NOW);
    expect(fresh).toMatchObject({ planned: true, recordable: true, notes: 'Neu', pending: true });
    expect(fresh?.updatedAt).toBeUndefined();
  });

  it('a waiting plan.record lies over it; once completed the hive lists it', async () => {
    await stored();
    await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'Erledigt', date: PLAN.date, isAllDay: true }, BASE), kind: 'plan.record' }, LABEL, 'h1');
    expect(await localInspection('p1', NOW)).toMatchObject({ status: 'COMPLETED', notes: 'Erledigt', pending: true, recordable: true });
    expect((await localInspections('h1', NOW)).map((i) => [i.id, i.status])).toEqual([['p1', 'COMPLETED']]);
  });
});

describe('replaceOrAdd of plan.record', () => {
  it('replaces the body of a waiting plan.record of the same inspection, keeping its preconditions; refused it is a conflict', async () => {
    await stored();
    const r = (cmd: ReturnType<typeof planRecordCommand>) => replaceOrAdd({ ...cmd, kind: 'plan.record' }, LABEL, 'h1');
    expect(await r(planRecordCommand('p1', { status: 'COMPLETED', notes: 'Eins' }, BASE))).toBe('added');
    // An edit of the same inspection is no plan.record: it goes in on its own.
    expect(await replaceOrAdd({ ...updateInspectionCommand('p1', { notes: 'x' }, BASE), kind: 'inspection.update' }, LABEL, 'h1')).toBe('added');
    expect(await r(planRecordCommand('p1', { status: 'COMPLETED', notes: 'Zwei' }))).toBe('replaced');
    const records = (await listCommands()).filter((e) => e.kind === 'plan.record');
    expect(records).toHaveLength(1);
    expect(records[0]!.body).toEqual({ status: 'COMPLETED', notes: 'Zwei', ifOpen: true, ifUpdatedAt: BASE });
    await patchCommand({ ...records[0]!, state: 'conflict', status: 409 });
    expect(await r(planRecordCommand('p1', { status: 'COMPLETED', notes: 'Drei' }, BASE))).toBe('conflict');
    expect((await listCommands()).find((e) => e.kind === 'plan.record')!.body.notes).toBe('Zwei');
  });
});

describe('recording a planned inspection without network', () => {
  it('"Durchsicht erfassen" opens the form with the note; saving puts exactly one plan.record with ifOpen and ifUpdatedAt, a second replaces its body', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    const record = named(section(app.container, 'Geplante Durchsichten')!, 'Durchsicht erfassen: Volk 1');
    expect(record?.getAttribute('href')).toBe('/inspections/p1/record');
    await click(record);
    await until(() => !!app.container.querySelector('textarea'));
    expect(field<HTMLTextAreaElement>(app.container, 'Notizen').value).toBe('Weiselzelle prüfen');
    expect(app.text()).toContain('Ohne Netz – wird später übertragen.');
    await type(field<HTMLSelectElement>(app.container, 'Status'), 'COMPLETED');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 1);
    const [first] = await listCommands();
    expect(first).toMatchObject({ kind: 'plan.record', method: 'PATCH', path: '/api/inspections/p1', hiveId: 'h1', label: LABEL });
    expect(first!.group).toBeUndefined();
    expect(first!.body).toMatchObject({ status: 'COMPLETED', notes: 'Weiselzelle prüfen', ifOpen: true, ifUpdatedAt: BASE });
    await until(() => app.path() === '/hives/h1');
    await until(() => status(app.container).includes('Durchsicht für Volk 1 ohne Netz gespeichert – wird später übertragen.'));
    expect(writes(server)).toEqual([]);

    await app.go('/inspections/p1/edit');
    await until(() => !!app.container.querySelector('textarea'));
    await type(field(app.container, 'Notizen'), 'Weiselzelle gebrochen');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands())[0]?.body.notes === 'Weiselzelle gebrochen');
    const list = await listCommands();
    expect(list).toHaveLength(1);
    expect(list[0]!.id).toBe(first!.id);
    expect(list[0]!.body).toMatchObject({ status: 'COMPLETED', ifOpen: true, ifUpdatedAt: BASE });
    expect(writes(server)).toEqual([]);
  });

  it('after a waiting move of the plan it goes without ifUpdatedAt, after the move', async () => {
    await stored();
    offline();
    const moved = await enqueue({ ...planRescheduleCommand('p1', { date: '2026-11-05T11:00:00.000Z' }), kind: 'plan.reschedule' }, LABEL, 'h1');
    const app = await renderApp({ path: '/inspections/p1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    await type(field<HTMLSelectElement>(app.container, 'Status'), 'COMPLETED');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 2);
    const [first, second] = await listCommands();
    expect(first!.id).toBe(moved.id);
    expect(second).toMatchObject({ kind: 'plan.record', body: { ifOpen: true, status: 'COMPLETED' } });
    expect(second!.body).not.toHaveProperty('ifUpdatedAt');
  });

  it('a plan with observations or a refused entry is not offered; the form says why', async () => {
    await stored({ plans: [{ ...PLAN, actions: [], observations: { ...PLAN.observations, strength: 7 } }] });
    offline();
    let app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    expect(named(section(app.container, 'Geplante Durchsichten')!, 'Durchsicht erfassen')).toBeUndefined();
    app.container.remove();
    app = await renderApp({ path: '/inspections/p1/edit' });
    await until(() => app.text().includes('die nicht auf dem Gerät sind'));
    expect(app.container.querySelector('textarea')).toBeNull();
    expect(button(app.container, 'Zurück zum Volk').getAttribute('href')).toBe('/hives/h1');
    app.container.remove();

    await stored();
    const e = await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED' }, BASE), kind: 'plan.record' }, LABEL, 'h1');
    await patchCommand({ ...e, state: 'conflict', status: 409 });
    app = await renderApp({ path: '/inspections/p1/edit' });
    await until(() => app.text().includes('Ein Eintrag dieser Planung wurde beim Übertragen nicht angenommen.'));
    expect(button(app.container, 'Zur Warteschlange').getAttribute('href')).toBe('/queue');
  });
});

describe('a treatment while recording a planned inspection', () => {
  /** The text a control points at with aria-describedby. */
  const reason = (el: Element) =>
    (el.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .map((x) => document.getElementById(x)?.textContent ?? '')
      .join(' ');
  const saveButton = (root: ParentNode, name: string) => {
    const b = [...root.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((x) => x.textContent?.trim() === name);
    if (!b) throw new Error(`no submit "${name}"`);
    return b;
  };

  it('is not taken without network; one added with network blocks saving once it is gone, without it plan.record goes into the queue', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/inspections/p1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'TREATMENT');
    expect(saveButton(dialog(), 'Übernehmen').disabled).toBe(true);
    expect(reason(saveButton(dialog(), 'Übernehmen'))).toBe('Behandlungen nur mit Netz.');

    setOnline(true);
    await flush();
    await type(field<HTMLSelectElement>(dialog(), 'Mittel'), '__OTHER__');
    await type(field(dialog(), 'Name des Mittels'), 'Oxalsäure');
    await submit(dialog(), 'Übernehmen');
    await until(() => !document.querySelector('dialog[open]'));
    expect(app.text()).toContain('Oxalsäure');

    setOnline(false);
    await flush();
    const save = saveButton(app.container, 'Speichern');
    expect(save.disabled).toBe(true);
    expect(reason(save)).toBe('Behandlungen nur mit Netz.');
    expect(await listCommands()).toEqual([]);

    await click(named(app.container, 'Behandlung Oxalsäure löschen'));
    expect(saveButton(app.container, 'Speichern').disabled).toBe(false);
    await type(field<HTMLSelectElement>(app.container, 'Status'), 'COMPLETED');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 1);
    const [cmd] = await listCommands();
    expect(cmd).toMatchObject({ kind: 'plan.record', body: { status: 'COMPLETED', ifOpen: true } });
  });
});

describe('planning without network', () => {
  it('a plan with a note puts plan.create with notes; the hive shows the note', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    const planned = () => section(app.container, 'Geplante Durchsichten')!;
    // The note of the stored plan shows.
    expect(planned().textContent).toContain('Weiselzelle prüfen');
    await click(button(planned(), 'Durchsicht planen'));
    await type(field(dialog(), 'Datum'), '2026-11-06');
    await type(field(dialog(), 'Notiz (optional)'), 'Honigraum aufsetzen');
    await submit(dialog(), 'Durchsicht planen');
    await until(async () => (await listCommands()).length === 1);
    const [entry] = await listCommands();
    expect(entry).toMatchObject({ kind: 'plan.create', body: { hiveId: 'h1', notes: 'Honigraum aufsetzen', status: 'SCHEDULED' } });
    expect(String(entry!.body.id)).toMatch(UUID_V4);
    await until(() => planned().textContent?.includes('Honigraum aufsetzen') === true);
    expect(writes(server)).toEqual([]);
  });
});

describe('sync of plans', () => {
  it('after plan.create and plan.record went through, plan: follows and keepPlans reads the apiary anew', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'Erledigt', date: PLAN.date, isAllDay: true }, BASE), kind: 'plan.record' }, LABEL, 'h1');
    const create = await enqueue(
      { ...planCreateCommand({ hiveId: 'h1', date: '2026-11-06T11:00:00.000Z', isAllDay: true, notes: 'Honigraum' }), kind: 'plan.create' },
      LABEL,
      'h1',
    );
    const kept: string[] = [];
    const stop = startSync({ keepPlans: async (id) => void kept.push(id) });
    await syncNow({ force: true });
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server)).toEqual(['PATCH /api/inspections/p1', 'POST /api/inspections']);
    expect(server.inspections.find((i) => i.id === 'p1')).toMatchObject({ status: 'COMPLETED', notes: 'Erledigt' });
    const plans = (await getSnapshot<StoredPlan[]>(plansKey('a1')))!.data;
    expect(plans.map((p) => p.id)).toEqual([create.body.id]);
    expect(plans[0]).toMatchObject({ notes: 'Honigraum', hiveId: 'h1' });
    expect(kept).toEqual(['a1']);
    stop();
  });

  it('a move that went through hands its updatedAt to a later plan.record without one', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    await enqueue({ ...planRescheduleCommand('p1', { date: '2026-11-05T11:00:00.000Z' }), kind: 'plan.reschedule' }, LABEL, 'h1');
    vi.setSystemTime(new Date(NOW.getTime() + 60_000));
    await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'Erledigt' }), kind: 'plan.record' }, LABEL, 'h1');
    const answers: unknown[] = [];
    const answer = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) => {
      const r = await answer(input, init);
      if (init?.method === 'PATCH') answers.push(await r.clone().json());
      return r;
    });
    await syncNow({ force: true });
    await until(async () => (await listCommands()).length === 0);
    const [move, record] = server.sent.filter((s) => s.method === 'PATCH');
    expect(move!.body).not.toHaveProperty('ifUpdatedAt');
    const movedAt = (answers[0] as { updatedAt: string }).updatedAt;
    expect(movedAt).not.toBe(BASE);
    expect(record!.body).toMatchObject({ ifOpen: true, status: 'COMPLETED', ifUpdatedAt: movedAt });
    expect(server.inspections.find((i) => i.id === 'p1')).toMatchObject({ status: 'COMPLETED', notes: 'Erledigt' });
  });

  it('keepPlans only for those who may edit hives there, with network and the store of the bound account', async () => {
    await stored({ role: 'VIEWER' });
    expect(await plansKeepable('a1')).toBe(false);
    await stored();
    expect(await plansKeepable('a1')).toBe(true);
    expect(await plansKeepable('a2')).toBe(false);
    setOnline(false);
    expect(await plansKeepable('a1')).toBe(false);
    setOnline(true);
    const meta = (await getMeta())!;
    await putMeta({ ...meta, rights: meta.rights.filter((r) => r !== 'imkerei.staende.schreiben') });
    expect(await plansKeepable('a1')).toBe(false);
    await putMeta({ ...meta, account: 'someone-else' });
    expect(await plansKeepable('a1')).toBe(false);
    // The help right counts like the write right at a shared apiary as EDITOR, never at an own one.
    await putMeta({ ...meta, rights: ['imkerei.helfen'] });
    expect(await plansKeepable('a1')).toBe(false);
    await stored({ role: 'EDITOR' });
    await putMeta({ ...(await getMeta())!, rights: ['imkerei.helfen'] });
    expect(await plansKeepable('a1')).toBe(true);
  });

  it('no keepPlans without editHives', async () => {
    await stored({ role: 'VIEWER' });
    seed(new FakeServer().install());
    await enqueue({ ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'x', date: PLAN.date, isAllDay: true }, BASE), kind: 'plan.record' }, LABEL, 'h1');
    const kept: string[] = [];
    const stop = startSync({ keepPlans: async (id) => void kept.push(id) });
    await syncNow({ force: true });
    await until(async () => (await listCommands()).length === 0);
    expect(kept).toEqual([]);
    stop();
  });
});

describe('a refused plan.record in /queue', () => {
  async function refused(server: FakeServer, code: number) {
    await stored();
    seed(server, [{ ...PLAN, status: 'COMPLETED', notes: 'Anderswo', updatedAt: '2026-11-03T08:00:00.000Z' }]);
    const e = await enqueue(
      { ...planRecordCommand('p1', { status: 'COMPLETED', notes: 'Meine Durchsicht', date: PLAN.date, isAllDay: true, observations: { strength: 6 } }, BASE), kind: 'plan.record' },
      LABEL,
      'h1',
    );
    await patchCommand({ ...e, state: 'conflict', status: code });
    return e;
  }

  it('409 says the plan changed; 404 that it is gone', async () => {
    let server = new FakeServer().install();
    await refused(server, 409);
    let app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Die Planung wurde inzwischen erledigt, abgesagt oder geändert'));
    expect(app.text()).toContain('Geplante Durchsicht erfassen');
    expect(app.text()).not.toContain('Meine Änderung anwenden');
    app.container.remove();

    server = new FakeServer().install();
    await refused(server, 404);
    app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Durchsicht gibt es nicht mehr'));
  });

  it('"Neu erfassen" opens the form filled in, sends a new ID and drops the refused entry', async () => {
    const server = new FakeServer().install();
    const e = await refused(server, 409);
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Neu erfassen'));
    await click(button(app.container, 'Neu erfassen'));
    await until(() => app.path() === '/hives/h1/inspections/create');
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen').value === 'Meine Durchsicht');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 0);
    const body = server.lastBody('POST', '/api/inspections') as Record<string, unknown>;
    expect(String(body.id)).toMatch(UUID_V4);
    expect(body.id).not.toBe('p1');
    expect(body.id).not.toBe(e.id);
    expect(body).toMatchObject({ hiveId: 'h1', notes: 'Meine Durchsicht', status: 'COMPLETED' });
    expect(body).not.toHaveProperty('ifOpen');
    expect(server.inspections).toHaveLength(2);
  });
});
