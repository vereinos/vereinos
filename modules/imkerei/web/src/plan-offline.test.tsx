import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives, savePlans, type StoredPlan } from './lib/offline';
import { getSnapshot, listCommands } from './lib/queue';
import { patchCommand } from './test/queue-store';
import { apiary, FakeServer, hive, inspection, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 00:30 local: in UTC still 1 November. */
const NOW = new Date('2026-11-01T23:30:00.000Z');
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

const HIVES = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' }), hive({ id: 'h3', name: 'Volk 3' })];

/** Volk 1 today (local, 00:15 – the UTC day before), Volk 2 overdue, Volk 3 tomorrow, and one of a hive not on the device. */
const PLANS: StoredPlan[] = [
  { id: 'p1', hiveId: 'h1', date: '2026-11-01T23:15:00.000Z', isAllDay: false },
  { id: 'p2', hiveId: 'h2', date: '2026-10-30T11:00:00.000Z', isAllDay: true },
  { id: 'p3', hiveId: 'h3', date: '2026-11-03T11:00:00.000Z', isAllDay: true },
  { id: 'p4', hiveId: 'hx', date: '2026-11-01T11:00:00.000Z', isAllDay: true },
];

/** The device as after loading the apiaries an hour ago. */
async function stored({ role = 'OWNER', plans = true }: { role?: ApiaryRole; plans?: boolean } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', HIVES, BEFORE);
  if (plans) await savePlans('a1', PLANS, BEFORE);
}

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = HIVES.map((h) => ({ ...h }));
  server.inspections = PLANS.filter((p) => p.hiveId !== 'hx').map((p) =>
    inspection({ ...p, status: Date.parse(p.date) < Date.parse('2026-11-01T00:00:00Z') ? 'OVERDUE' : 'SCHEDULED' }),
  );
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

function group(root: ParentNode, heading: string): HTMLUListElement | undefined {
  const h = [...root.querySelectorAll('h3')].find((e) => e.textContent?.trim() === heading);
  return h ? (document.querySelector<HTMLUListElement>(`ul[aria-labelledby="${h.id}"]`) ?? undefined) : undefined;
}

function named(root: ParentNode, prefix: string): HTMLElement {
  const b = [...root.querySelectorAll<HTMLElement>('button, a')].find((e) => e.getAttribute('aria-label')?.startsWith(prefix));
  if (!b) throw new Error(`no control "${prefix}…"`);
  return b;
}

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';

describe('the apiary page without network', () => {
  it('shows overdue and today by the local day, with the names of the device; nothing later, no unknown hive', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    const due = section(app.container, 'Fällige Durchsichten')!;
    // 00:15 local is today, though the UTC day is the one before.
    expect(group(due, 'Heute')?.textContent).toContain('Volk 1');
    expect(group(due, 'Heute')?.textContent).toContain('02.11.2026, 00:15');
    expect(group(due, 'Überfällig')?.textContent).toContain('Volk 2');
    expect(due.textContent).not.toContain('Volk 3');
    expect(group(due, 'Demnächst')).toBeUndefined();
    expect(due.querySelectorAll('li')).toHaveLength(2);
    // Without network: no form to record, no inspection page.
    expect(queryButton(due, 'Durchsicht erfassen')).toBeUndefined();
    expect(due.querySelector('a[href^="/inspections/"]')).toBeNull();
    expect(named(due, 'Verschieben: Volk 1').hasAttribute('disabled')).toBe(false);
    expect(document.body.innerHTML).not.toContain('p1');
  });

  it('shows no section without the snapshot of plans or without the right to edit hives', async () => {
    await stored({ plans: false });
    offline();
    let app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Völker'));
    await flush();
    expect(section(app.container, 'Fällige Durchsichten')).toBeUndefined();
    app.container.remove();

    await stored({ role: 'VIEWER' });
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Garten am Bach'));
    await flush();
    expect(section(app.container, 'Fällige Durchsichten')).toBeUndefined();
  });

  it('moving and cancelling each put one entry into the queue, with ifOpen, and send nothing', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!section(app.container, 'Fällige Durchsichten'));
    const due = () => section(app.container, 'Fällige Durchsichten')!;

    await click(named(due(), 'Verschieben: Volk 1'));
    const d = dialog();
    expect(d.textContent).toContain('Ohne Netz – wird später übertragen.');
    await type(field(d, 'Datum'), '2026-11-04');
    await submit(d, 'Verschieben');
    await until(async () => (await listCommands()).length === 1);
    expect(document.querySelector('dialog[open]')).toBeNull();
    await until(() => status(app.container).includes('Verschiebung für Volk 1 ohne Netz gespeichert – wird später übertragen.'));

    await click(named(due(), 'Absagen: Volk 2'));
    await click(button(dialog(), 'Absagen'));
    await until(async () => (await listCommands()).length === 2);
    await until(() => status(app.container).includes('Absage für Volk 2 ohne Netz gespeichert – wird später übertragen.'));

    const [moved, cancelled] = await listCommands();
    expect(moved).toMatchObject({
      kind: 'plan.reschedule',
      method: 'PATCH',
      path: '/api/inspections/p1',
      body: { date: '2026-11-03T23:15:00.000Z', status: 'SCHEDULED', ifOpen: true },
      hiveId: 'h1',
      label: { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' },
    });
    expect(moved!.group).toBeUndefined();
    expect(cancelled).toMatchObject({ kind: 'plan.cancel', path: '/api/inspections/p2', body: { status: 'CANCELLED', ifOpen: true }, hiveId: 'h2' });
    expect(server.sent).toEqual([]);
    // The page shows the plans on the device: Volk 1 went to a later day, Volk 2 is cancelled.
    await until(() => !group(due(), 'Heute'));
    expect(due().textContent).toContain('Heute ist nichts fällig.');
    expect(chip()).toBe('2 warten auf Übertragung');
  });
});

describe('a page loaded with network, then without', () => {
  it('shows the plans on the device with what waits', async () => {
    await stored();
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!group(section(app.container, 'Fällige Durchsichten') ?? document, 'Heute'));
    server.fail['*'] = 0;
    setOnline(false);
    await flush();
    const due = () => section(app.container, 'Fällige Durchsichten')!;
    await click(named(due(), 'Verschieben: Volk 1'));
    await type(field(dialog(), 'Datum'), '2026-11-04');
    await submit(dialog(), 'Verschieben');
    await until(async () => (await listCommands()).length === 1);
    await until(() => !group(due(), 'Heute'));
    expect(group(due(), 'Überfällig')?.textContent).toContain('Volk 2');
    expect(server.sent).toEqual([]);
  });
});

describe('the hive page without network', () => {
  it('shows the plans of the hive with "wartet"; planning starts today with the hint and queues one entry', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    const planned = () => section(app.container, 'Geplante Durchsichten')!;
    expect(group(planned(), 'Demnächst')?.textContent).toContain('03.11.2026');
    // No frequency without network: it is not on the device.
    expect(queryButton(planned(), 'Ändern')).toBeUndefined();
    expect(planned().textContent).not.toContain('Durchsicht alle');
    expect(queryButton(planned(), 'Durchsicht erfassen')).toBeUndefined();

    await click(button(planned(), 'Durchsicht planen'));
    const d = dialog();
    expect(field(d, 'Datum').value).toBe('2026-11-02');
    expect(d.textContent).toContain('Ohne Netz kein Vorschlag');
    // The notes wait with the plan (decision of 2026-11-03); none typed, none sent.
    expect(field(d, 'Notiz (optional)')).toBeDefined();
    await submit(d, 'Durchsicht planen');
    await until(async () => (await listCommands()).length === 1);
    await until(() => status(app.container).includes('Planung für Volk 3 ohne Netz gespeichert – wird später übertragen.'));
    const [entry] = await listCommands();
    expect(entry).toMatchObject({
      kind: 'plan.create',
      method: 'POST',
      path: '/api/inspections',
      body: { hiveId: 'h3', date: '2026-11-02T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' },
      hiveId: 'h3',
    });
    expect(String(entry!.body.id)).toMatch(UUID_V4);
    expect(entry!.body).not.toHaveProperty('notes');
    expect(server.sent).toEqual([]);
    await until(() => !!group(planned(), 'Heute'));
    expect(group(planned(), 'Heute')?.textContent).toContain('wartet');
    expect(group(planned(), 'Demnächst')?.textContent).not.toContain('wartet');
  });

  it('a refused cancel shows "Konflikt" with a link to the queue', async () => {
    await stored();
    offline();
    let app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(named(section(app.container, 'Geplante Durchsichten')!, 'Absagen: Volk 3'));
    await click(button(dialog(), 'Absagen'));
    await until(async () => (await listCommands()).length === 1);
    const [entry] = await listCommands();
    await patchCommand({ ...entry!, state: 'conflict', status: 409 });
    app.container.remove();

    app = await renderApp({ path: '/hives/h3' });
    await until(() => app.text().includes('Konflikt'));
    const planned = section(app.container, 'Geplante Durchsichten')!;
    const mark = [...planned.querySelectorAll('a')].find((a) => a.textContent === 'Konflikt');
    expect(mark?.getAttribute('href')).toBe('/queue');
    expect(queryButton(planned, 'Absagen: Volk 3, 03.11.2026')).toBeUndefined();
  });
});

describe('with network', () => {
  it('status 0 queues the same command with the same IDs', async () => {
    await stored();
    const server = new FakeServer().install();
    seed(server);
    server.fail['POST /api/inspections'] = 0;
    const app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(button(section(app.container, 'Geplante Durchsichten')!, 'Durchsicht planen'));
    await submit(dialog(), 'Durchsicht planen');
    await until(async () => (await listCommands()).length === 1);
    const sent = server.sent.filter((s) => s.path === '/api/inspections');
    expect(sent).toHaveLength(1);
    const [entry] = await listCommands();
    expect(entry!.kind).toBe('plan.create');
    expect(entry!.body).toEqual(sent[0]!.body);
    await until(() => status(app.container).includes('Planung für Volk 3 ohne Netz gespeichert'));
  });

  it('a plan that went through rewrites plan:<apiaryId>', async () => {
    await stored();
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(named(section(app.container, 'Geplante Durchsichten')!, 'Absagen: Volk 3'));
    await click(button(dialog(), 'Absagen'));
    expect(server.lastBody('PATCH', '/api/inspections/p3')).toEqual({ status: 'CANCELLED', ifOpen: true });
    await until(async () => !(await getSnapshot<StoredPlan[]>('plan:a1'))?.data.some((p) => p.id === 'p3'));
    const snap = await getSnapshot<StoredPlan[]>('plan:a1');
    expect(snap?.data.map((p) => p.id)).toEqual(['p2', 'p1']);
    expect(snap?.at).toBe(NOW.toISOString());
    expect(await listCommands()).toEqual([]);
  });

  it('a 409 of a cancel says the inspection is no longer planned', async () => {
    await stored();
    const server = new FakeServer().install();
    seed(server);
    server.fail['PATCH /api/inspections/p3'] = 409;
    const app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(named(section(app.container, 'Geplante Durchsichten')!, 'Absagen: Volk 3'));
    await click(button(dialog(), 'Absagen'));
    await until(() => dialog().textContent?.includes('inzwischen erledigt oder abgesagt') ?? false);
    expect(await listCommands()).toEqual([]);
  });
});

describe('the queue page', () => {
  it('names the kinds of plans and why a cancel was refused; "Neu erfassen" goes to the hive', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h3' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(named(section(app.container, 'Geplante Durchsichten')!, 'Absagen: Volk 3'));
    await click(button(dialog(), 'Absagen'));
    await until(async () => (await listCommands()).length === 1);
    const [entry] = await listCommands();
    app.container.remove();

    for (const [code, text] of [
      [409, 'Die Durchsicht wurde inzwischen erledigt oder abgesagt. Prüfe die Planung am Volk'],
      [404, 'Durchsicht gibt es nicht mehr'],
    ] as const) {
      await patchCommand({ ...entry!, state: 'conflict', status: code });
      const q = await renderApp({ path: '/queue' });
      await until(() => q.text().includes(text));
      expect(q.text()).toContain('Durchsicht absagen');
      expect(q.text()).toContain('Volk 3');
      expect(controls(q.container)).toContain('Neu erfassen');
      q.container.remove();
    }
    // With network "Neu erfassen" leads to the hive.
    delete server.fail['*'];
    setOnline(true);
    const q = await renderApp({ path: '/queue' });
    await until(() => q.text().includes('Durchsicht gibt es nicht mehr'));
    await click(button(q.container, 'Neu erfassen'));
    expect(q.path()).toBe('/hives/h3');
  });
});
