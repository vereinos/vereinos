import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act } from 'react';
import { apiary, FakeServer, harvest, hive, ME } from './test/fake-server';
import { saveApiaries, saveHives, savePlans } from './lib/offline';
import { bindTab, button, click, flush, queryButton, renderApp, type Rendered, until } from './test/helpers';
import { MESSAGE_MS } from './components/task-list';
import { setOnline } from './test/setup';
import { task } from './test/tasks-server';
import { type Me, RIGHT_HELP, type Task } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Saturday 31 October 2026, 10:00 local. */
const NOW = new Date('2026-10-31T09:00:00Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
  sessionStorage.clear();
});
afterEach(() => {
  vi.useRealTimers();
});

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function section(root: ParentNode, heading: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  if (!h) throw new Error(`no section "${heading}"`);
  return h.closest('section')!;
}

const rows = (root: ParentNode) => [...root.querySelectorAll('ul[aria-labelledby] li')].map((li) => li.textContent ?? '');
const writes = (server: FakeServer) => server.sent.filter((c) => c.path.startsWith('/api/tasks')).map((c) => `${c.method} ${c.path} ${JSON.stringify(c.body)}`);

function seed(server: FakeServer, tasks: Task[]) {
  server.apiaries = [apiary({ id: 'a1', name: 'Garten' }), apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER' })];
  server.hives = [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' }), hive({ id: 'h2', name: 'Volk 2', apiaryId: 'a2' })];
  server.tasks = tasks;
}

// Fresh each time: the fake module changes the tasks it holds.
const FEED = () => task({ id: 't1', kind: 'FEED', dueDate: '2026-10-28' });
const SUPER = () => task({ id: 't2', kind: 'ADD_SUPER', dueDate: '2026-11-02' });
const OTHER = () => task({ id: 't3', kind: 'CHECK_QUEEN', hiveId: 'h2', hiveName: 'Volk 2', apiaryId: 'a2', dueDate: '2026-10-31' });

/** The text of the status message with this text, if one shows. */
const status = (root: ParentNode, text: string) => [...root.querySelectorAll('[role="status"]')].some((e) => e.textContent === text);

async function overview(server: FakeServer): Promise<{ app: Rendered; tasks: () => HTMLElement }> {
  void server;
  const app = await renderApp({ path: '/' });
  await until(() => !!app.container.querySelector('h2') && [...app.container.querySelectorAll('h2')].some((h) => h.textContent === 'Aufgaben'));
  const tasks = () => section(app.container, 'Aufgaben');
  await until(() => rows(tasks()).length > 0 || tasks().textContent!.includes('Keine offenen Aufgaben.'));
  return { app, tasks };
}

describe('tasks in the overview', () => {
  it('lists the open tasks with kind, hive, apiary and "Überfällig"; a viewer gets no buttons', async () => {
    const server = new FakeServer().install();
    seed(server, [FEED(), SUPER(), OTHER()]);
    const { tasks } = await overview(server);
    expect(rows(tasks())).toEqual([
      expect.stringContaining('Füttern'),
      expect.stringContaining('Königin prüfen'),
      expect.stringContaining('Honigraum geben'),
    ]);
    const [feed, queen, add] = [...tasks().querySelectorAll('ul[aria-labelledby] li')];
    expect(feed!.textContent).toContain('Volk 1 · Garten');
    expect(feed!.textContent).toContain('fällig 28.10.2026');
    expect(feed!.textContent).toContain('Überfällig');
    expect(queen!.textContent).not.toContain('Überfällig');
    expect(add!.textContent).not.toContain('Überfällig');
    expect(queryButton(feed!, 'Erledigt: Füttern bei Volk 1')).toBeDefined();
    expect(queryButton(queen!, 'Erledigt: Königin prüfen bei Volk 2')).toBeUndefined();
    expect(queryButton(queen!, 'Ändern: Königin prüfen bei Volk 2')).toBeUndefined();
  });

  it('"Erledigt" takes the task off at once with "Rückgängig", which brings it back', async () => {
    const server = new FakeServer().install();
    seed(server, [FEED(), SUPER()]);
    const { tasks } = await overview(server);
    await click(button(tasks(), 'Erledigt: Füttern bei Volk 1'));
    expect(writes(server)).toEqual(['PATCH /api/tasks/t1 {"status":"DONE"}']);
    expect(rows(tasks())).toHaveLength(1);
    expect(status(tasks(), '„Füttern“ bei Volk 1 erledigt.')).toBe(true);
    await click(button(tasks(), 'Rückgängig'));
    expect(writes(server).at(-1)).toBe('PATCH /api/tasks/t1 {"status":"OPEN"}');
    await until(() => rows(tasks()).length === 2);
    expect(status(tasks(), '„Füttern“ bei Volk 1 ist wieder offen.')).toBe(true);
    expect(queryButton(tasks(), 'Rückgängig')).toBeUndefined();
  });

  it('the menu moves a task (tomorrow, in a week) and marks one "Nicht nötig", without a reload', async () => {
    const server = new FakeServer().install();
    seed(server, [FEED(), SUPER()]);
    const { tasks } = await overview(server);
    await click(button(tasks(), 'Ändern: Füttern bei Volk 1'));
    expect(dialog().querySelector('h2')?.textContent).toBe('Füttern bei Volk 1');
    await click(button(dialog(), 'In 1 Woche'));
    expect(dialog().querySelector<HTMLInputElement>('input[type="date"]')?.value).toBe('2026-11-07');
    await click(button(dialog(), 'Morgen'));
    await click(button(dialog(), 'Verschieben'));
    expect(writes(server)).toEqual(['PATCH /api/tasks/t1 {"dueDate":"2026-11-01"}']);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(rows(tasks())[0]).toContain('fällig 01.11.2026');
    expect(rows(tasks())[0]).not.toContain('Überfällig');
    expect(status(tasks(), '„Füttern“ bei Volk 1 auf 01.11.2026 verschoben.')).toBe(true);

    await click(button(tasks(), 'Ändern: Honigraum geben bei Volk 1'));
    await click(button(dialog(), 'Nicht nötig'));
    expect(writes(server).at(-1)).toBe('PATCH /api/tasks/t2 {"status":"DISMISSED"}');
    expect(rows(tasks())).toHaveLength(1);
    expect(server.calls().filter((c) => c.startsWith('GET /api/tasks?')).length).toBeGreaterThanOrEqual(1);
    // "Nicht nötig" by mistake: "Rückgängig" opens it again.
    expect(status(tasks(), '„Honigraum geben“ bei Volk 1 als nicht nötig markiert.')).toBe(true);
    await click(button(tasks(), 'Rückgängig'));
    expect(writes(server).at(-1)).toBe('PATCH /api/tasks/t2 {"status":"OPEN"}');
    await until(() => rows(tasks()).length === 2);
  });

  it('the message and "Rückgängig" go after a while', async () => {
    const server = new FakeServer().install();
    seed(server, [FEED(), SUPER()]);
    const { tasks } = await overview(server);
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'], now: NOW });
    await click(button(tasks(), 'Erledigt: Füttern bei Volk 1'));
    await until(() => !!queryButton(tasks(), 'Rückgängig'));
    await act(() => vi.advanceTimersByTimeAsync(MESSAGE_MS - 1000));
    expect(queryButton(tasks(), 'Rückgängig')).toBeDefined();
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(queryButton(tasks(), 'Rückgängig')).toBeUndefined();
    expect(status(tasks(), '„Füttern“ bei Volk 1 erledigt.')).toBe(false);
  });

  it('a setting that does not load says so with "Noch einmal versuchen"', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    server.fail['GET /api/tasks/settings'] = 500;
    const { tasks } = await overview(server);
    await until(() => tasks().textContent!.includes('Die Einstellung zu Benachrichtigungen konnte nicht geladen werden.'));
    delete server.fail['GET /api/tasks/settings'];
    await click(button(tasks(), 'Noch einmal versuchen'));
    await until(() => !!tasks().querySelector('input[role="switch"]'));
  });

  it('the switch turns notifications on and links to the settings of the core', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    const { tasks } = await overview(server);
    await until(() => !!tasks().querySelector('input[role="switch"]'));
    const sw = tasks().querySelector<HTMLInputElement>('input[role="switch"]')!;
    expect(sw.checked).toBe(false);
    expect(tasks().textContent).toContain('Fällige Aufgaben als Benachrichtigung');
    expect(tasks().textContent).toContain('Push auf dem Handy schaltest du in VereinOS unter Benachrichtigungen ein.');
    expect(tasks().querySelector('a')?.getAttribute('href')).toBe('https://verein.example/einstellungen/benachrichtigungen');
    await click(sw);
    expect(server.taskNotify).toBe(true);
    await until(() => status(tasks(), 'Du bekommst eine Benachrichtigung, wenn Aufgaben fällig sind.'));
  });

  it('without network says that tasks need it', async () => {
    await bindTab(ME, NOW);
    await saveApiaries({ apiaries: [apiary({ id: 'a1', name: 'Garten' })], pendingMemberships: 0 }, NOW);
    await saveHives('a1', [hive({ id: 'h1', name: 'Volk 1', apiaryId: 'a1' })], NOW);
    await savePlans('a1', [], NOW);
    const server = new FakeServer().install();
    seed(server, [FEED()]);
    server.fail['*'] = 0;
    setOnline(false);
    try {
      const app = await renderApp({ path: '/' });
      await until(() => app.text().includes('Aufgaben gibt es nur mit Internetverbindung. Sobald du wieder Netz hast, erscheinen sie hier.'));
      expect(server.calls().some((c) => c.startsWith('GET /api/tasks'))).toBe(false);
    } finally {
      setOnline(true);
    }
  });
});

describe('tasks on "Heute"', () => {
  const TOM: Me = { ...ME, name: 'Tom Gartenfreund', rights: [RIGHT_HELP], account: 'sub-tom' };

  it('shows the tasks of each apiary on its card; an editor ticks them off', async () => {
    const server = new FakeServer().install();
    server.me = { ...TOM };
    seed(server, [FEED(), OTHER()]);
    server.apiaries = [apiary({ id: 'a1', name: 'Garten', role: 'EDITOR', isShared: true }), apiary({ id: 'a2', name: 'Waldrand', role: 'VIEWER', isShared: true })];
    const app = await renderApp({ path: '/' });
    const card = (name: string) => [...app.container.querySelectorAll('h2')].find((h) => h.textContent?.trim() === name)!.closest('section')!;
    await until(() => rows(card('Garten')).length === 1 && rows(card('Waldrand')).length === 1);
    expect(rows(card('Garten'))[0]).toContain('Überfällig');
    expect(queryButton(card('Waldrand'), 'Erledigt: Königin prüfen bei Volk 2')).toBeUndefined();
    await click(button(card('Garten'), 'Erledigt: Füttern bei Volk 1'));
    expect(rows(card('Garten'))).toHaveLength(0);
    expect(card('Garten').textContent).toContain('Keine offenen Aufgaben.');
    expect(queryButton(card('Garten'), 'Rückgängig')).toBeDefined();
  });
});

describe('the follow-up wizard of a harvest', () => {
  function seedHarvest(server: FakeServer) {
    server.apiaries = [apiary({ id: 'a1', name: 'Garten am Bach' })];
    server.hives = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' })];
    server.harvests = [
      harvest({
        status: 'IN_PROGRESS',
        totalWeight: 12.4,
        harvestHives: [
          { id: 'hh1', hiveId: 'h1', hiveName: 'Volk 1', framesTaken: 8, honeyAmount: 9.9, honeyAmountUnit: 'kg', honeyPercentage: 80 },
          { id: 'hh2', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 2, honeyAmount: 2.5, honeyAmountUnit: 'kg', honeyPercentage: 20 },
        ],
      }),
    ];
  }

  async function finish(server: FakeServer) {
    seedHarvest(server);
    const app = await renderApp({ path: '/harvests/hv1' });
    await click(button(app.container, 'Abschließen'));
    await until(() => !!document.querySelector('dialog[open]'));
    return app;
  }

  it('offers the three steps, all chosen with their days; "Übernehmen" adds them for every hive', async () => {
    const server = new FakeServer().install();
    await finish(server);
    expect(dialog().querySelector('h2')?.textContent).toBe('Wie geht es weiter?');
    const boxes = [...dialog().querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(boxes.map((b) => [b.closest('label')?.textContent, b.checked])).toEqual([
      ['Honigräume abnehmen', true],
      ['Auffütterung planen', true],
      ['Sommerbehandlung planen', true],
    ]);
    expect([...dialog().querySelectorAll<HTMLInputElement>('input[type="date"]')].map((d) => d.value)).toEqual(['2026-10-31', '2026-11-03', '2026-11-07']);
    await click(boxes[1]);
    await click(button(dialog(), 'Übernehmen'));
    const posted = server.sent.filter((c) => c.method === 'POST' && c.path === '/api/tasks').map((c) => c.body);
    expect(posted).toEqual([
      { hiveId: 'h1', kind: 'REMOVE_SUPERS', dueDate: '2026-10-31', source: 'harvest', sourceId: 'hv1' },
      { hiveId: 'h2', kind: 'REMOVE_SUPERS', dueDate: '2026-10-31', source: 'harvest', sourceId: 'hv1' },
      { hiveId: 'h1', kind: 'PLAN_TREATMENT', dueDate: '2026-11-07', source: 'harvest', sourceId: 'hv1' },
      { hiveId: 'h2', kind: 'PLAN_TREATMENT', dueDate: '2026-11-07', source: 'harvest', sourceId: 'hv1' },
    ]);
    await until(() => !document.querySelector('dialog[open]'));
    expect(server.tasks).toHaveLength(4);
    expect(status(document.body, 'Aufgaben angelegt. Du findest sie auf „Heute“ und in der Übersicht.')).toBe(true);
  });

  it('"Übernehmen" without a chosen step is locked and says why', async () => {
    const server = new FakeServer().install();
    await finish(server);
    for (const box of dialog().querySelectorAll<HTMLInputElement>('input[type="checkbox"]')) await click(box);
    const accept = button(dialog(), 'Übernehmen') as HTMLButtonElement;
    expect(accept.disabled).toBe(true);
    const why = document.getElementById(accept.getAttribute('aria-describedby') ?? '');
    expect(why?.textContent).toBe('Wähle mindestens einen Schritt, oder schließe mit „Jetzt nicht“.');
  });

  it('"Später" adds nothing and offers it again on the next visit; "Jetzt nicht" adds nothing and never again', async () => {
    const server = new FakeServer().install();
    const app = await finish(server);
    await click(button(dialog(), 'Später'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await app.go('/harvests');
    await app.go('/harvests/hv1');
    await until(() => !!document.querySelector('dialog[open]'));
    await click(button(dialog(), 'Jetzt nicht'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    await app.go('/harvests');
    await app.go('/harvests/hv1');
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(server.sent.filter((c) => c.path === '/api/tasks')).toEqual([]);
    // Changed one's mind: "Folgeschritte planen" offers it again.
    await until(() => !!queryButton(app.container, 'Folgeschritte planen'));
    await click(button(app.container, 'Folgeschritte planen'));
    await until(() => !!document.querySelector('dialog[open]'));
    expect(dialog().querySelector('h2')?.textContent).toBe('Wie geht es weiter?');
    await click(button(dialog(), 'Übernehmen'));
    await until(() => server.tasks.length === 6);
  });

  it('a harvest without hives offers no follow-ups', async () => {
    const server = new FakeServer().install();
    seedHarvest(server);
    server.harvests = [harvest({ ...server.harvests[0], status: 'COMPLETED', harvestHives: [{ ...server.harvests[0]!.harvestHives[0]!, hiveId: null }] })];
    sessionStorage.setItem('imkerei.harvestFollowUp.hv1', 'pending');
    const app = await renderApp({ path: '/harvests/hv1' });
    await until(() => !!queryButton(app.container, 'Wiedereröffnen') || app.text().includes('Abgeschlossen'));
    await flush();
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(queryButton(app.container, 'Folgeschritte planen')).toBeUndefined();
  });
});
