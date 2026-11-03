import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives } from './lib/offline';
import { getSnapshot, putSnapshot } from './lib/queue';
import { apiary, FakeServer, hive, ME } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Hive } from './types';

// 2f-iii: the layout of the hives at an apiary, the place in the hive form
// and the layout without network from hives:<apiaryId>.

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

const HIVES: Hive[] = [
  hive({ id: 'h1', name: 'Volk 1', positionRow: 0, positionCol: 1 }),
  hive({ id: 'h2', name: 'Volk 2', positionRow: 0, positionCol: 0, status: 'INACTIVE' }),
  hive({ id: 'h3', name: 'Volk 3' }),
  hive({ id: 'h4', name: 'Volk 4', positionRow: 2, positionCol: 0, status: 'ARCHIVED' }),
];

function seed(role: ApiaryRole = 'OWNER', hives = HIVES) {
  const server = new FakeServer().install();
  server.apiaries = [apiary({ role })];
  server.hives = hives.map((h) => ({ ...h }));
  return server;
}

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** The region of the grid. */
const region = (root: ParentNode) => root.querySelector<HTMLElement>('[role="region"][aria-label="Lageplan"]');
/** The tiles of the grid in DOM order: href and text. */
const tiles = (root: ParentNode) =>
  [...(region(root)?.querySelectorAll('a') ?? [])].map((a) => [a.getAttribute('href'), a.textContent]);
/** The links under "Ohne Platz". */
const unplaced = (root: ParentNode) =>
  [...root.querySelectorAll('section[aria-labelledby="layout-unplaced"] a')].map((a) => a.textContent);

describe('the apiary page', () => {
  it('shows the list without ?view, "Lageplan" switches to the grid in the URL', async () => {
    seed();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Volk 3'));
    const [list, plan] = [button(app.container, 'Liste'), button(app.container, 'Lageplan')];
    expect(list.getAttribute('aria-pressed')).toBe('true');
    expect(plan.getAttribute('aria-pressed')).toBe('false');
    expect(region(app.container)).toBeNull();
    expect(app.text()).not.toContain('Ohne Platz');

    await click(plan);
    expect(app.path()).toBe('/apiaries/a1?view=plan');
    expect(button(app.container, 'Lageplan').getAttribute('aria-pressed')).toBe('true');
    const grid = region(app.container)!;
    expect(grid.tabIndex).toBe(0);
    expect(grid.className).toContain('overflow-x-auto');
    expect(document.getElementById(grid.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Lässt sich waagerecht scrollen, auch mit den Pfeiltasten.',
    );
    // Volk 2 left of Volk 1, by the round; the inactive one with its badge, the active one without.
    expect(tiles(app.container)).toEqual([
      ['/hives/h2', 'Volk 2Reihe 1 · Platz 1Inaktiv'],
      ['/hives/h1', 'Volk 1Reihe 1 · Platz 2'],
    ]);
    // Archived hives stay in their own section, not in the grid or "Ohne Platz".
    expect(unplaced(app.container)).toEqual(['Volk 3']);
    expect(app.text()).toContain('Archivierte Völker (1)');

    await click(button(app.container, 'Liste'));
    expect(app.path()).toBe('/apiaries/a1');
    expect(region(app.container)).toBeNull();
  });

  it('places tiles with the grid lines in style and free places hidden from screen readers', async () => {
    seed('OWNER', [hive({ id: 'h1', name: 'A', positionRow: 0, positionCol: 0 }), hive({ id: 'h2', name: 'B', positionRow: 1, positionCol: 2 })]);
    const app = await renderApp({ path: '/apiaries/a1?view=plan' });
    await until(() => region(app.container) !== null);
    const grid = region(app.container)!.firstElementChild as HTMLElement;
    expect(grid.style.gridTemplateColumns).toBe('repeat(3, minmax(7rem, 1fr))');
    const cells = [...grid.children] as HTMLElement[];
    expect(cells).toHaveLength(6);
    expect(cells.filter((c) => c.getAttribute('aria-hidden') === 'true')).toHaveLength(4);
    const last = cells.at(-1)!;
    expect([last.style.gridRow, last.style.gridColumn]).toEqual(['2', '3']);
    expect(last.textContent).toContain('Reihe 2 · Platz 3');
  });

  it('shows two hives on one place with "2 Völker auf diesem Platz", by name', async () => {
    seed('OWNER', [hive({ id: 'h1', name: 'Zeder', positionRow: 0, positionCol: 0 }), hive({ id: 'h2', name: 'Ahorn', positionRow: 0, positionCol: 0 })]);
    const app = await renderApp({ path: '/apiaries/a1?view=plan' });
    await until(() => region(app.container) !== null);
    expect(region(app.container)!.textContent).toContain('2 Völker auf diesem Platz');
    expect(tiles(app.container).map(([href]) => href)).toEqual(['/hives/h2', '/hives/h1']);
  });

  it('without any place: the hint and all hives under "Ohne Platz"', async () => {
    seed('OWNER', [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2', positionRow: 3 })]);
    const app = await renderApp({ path: '/apiaries/a1?view=plan' });
    await until(() => app.text().includes('Ohne Platz'));
    expect(region(app.container)).toBeNull();
    expect(app.text()).toContain('Noch kein Volk hat einen Platz. Den Platz legst du unter ‚Bearbeiten‘ am Volk fest.');
    expect(unplaced(app.container)).toEqual(['Volk 1', 'Volk 2']);
  });

  it('shows no switch without hives', async () => {
    seed('OWNER', []);
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('An diesem Stand gibt es noch keine Völker.'));
    expect(queryButton(app.container, 'Lageplan')).toBeUndefined();
  });

  it('shows the layout to a VIEWER, without any way to edit', async () => {
    seed('VIEWER');
    const app = await renderApp({ path: '/apiaries/a1?view=plan' });
    await until(() => region(app.container) !== null);
    expect(tiles(app.container)).toHaveLength(2);
    expect(controls(app.container)).not.toContain('Bearbeiten');
    expect(controls(app.container)).not.toContain('Volk anlegen');
    await click(button(region(app.container)!, 'Volk 1Reihe 1 · Platz 2'));
    expect(app.path()).toBe('/hives/h1');
    await until(() => app.text().includes('Reihe 1 · Platz 2'));
    expect(controls(app.container)).not.toContain('Bearbeiten');
  });
});

describe('the hive page', () => {
  it('shows "Platz" with the place counting from 1, nothing without one', async () => {
    seed('OWNER', [hive({ id: 'h1', positionRow: 1, positionCol: 2 }), hive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Reihe 2 · Platz 3'));
    const dt = [...app.container.querySelectorAll('dt')].find((e) => e.textContent === 'Platz');
    expect(dt?.nextElementSibling?.textContent).toBe('Reihe 2 · Platz 3');
    await app.go('/hives/h2');
    await until(() => app.container.querySelector('h1')?.textContent === 'Volk 2');
    expect([...app.container.querySelectorAll('dt')].map((e) => e.textContent)).not.toContain('Platz');
  });
});

describe('the hive form', () => {
  const error = (el: HTMLElement) =>
    (el.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .map((id) => document.getElementById(id)?.textContent)
      .filter(Boolean)
      .join(' ');

  it('is filled with the place plus one and sends it minus one', async () => {
    const server = seed('OWNER', [hive({ id: 'h1', positionRow: 1, positionCol: 2 })]);
    const app = await renderApp({ path: '/hives/h1/edit' });
    await until(() => app.text().includes('Platz in der Reihe'));
    const [row, col] = [field(app.container, 'Reihe'), field(app.container, 'Platz in der Reihe')];
    expect([row.value, col.value]).toEqual(['2', '3']);
    expect(row.inputMode).toBe('numeric');
    const fieldset = row.closest('fieldset')!;
    expect(fieldset.querySelector('legend')?.textContent).toBe('Platz (optional)');
    expect(document.getElementById(fieldset.getAttribute('aria-describedby')!)?.textContent).toBe(
      'Beide leer lassen, wenn das Volk keinen festen Platz hat.',
    );
    await type(row, '1');
    await type(col, '3');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('PATCH', '/api/hives/h1')).toMatchObject({ positionRow: 0, positionCol: 2, name: 'Volk 1' });
    expect(app.path()).toBe('/hives/h1');
  });

  it('sends null for both when both are empty', async () => {
    const server = seed('OWNER', [hive({ id: 'h1', positionRow: 1, positionCol: 2 })]);
    const app = await renderApp({ path: '/hives/h1/edit' });
    await until(() => app.text().includes('Platz in der Reihe'));
    await type(field(app.container, 'Reihe'), '');
    await type(field(app.container, 'Platz in der Reihe'), '');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('PATCH', '/api/hives/h1')).toMatchObject({ positionRow: null, positionCol: null });
    // The server leaves a null place out: the hive page shows none.
    await until(() => app.path() === '/hives/h1');
    expect(app.text()).not.toContain('Reihe 2 · Platz 3');
  });

  it('wants both or none: the error at the empty field, no request', async () => {
    const server = seed('OWNER', [hive({ id: 'h1' })]);
    const app = await renderApp({ path: '/hives/h1/edit' });
    await until(() => app.text().includes('Platz in der Reihe'));
    const [row, col] = [field(app.container, 'Reihe'), field(app.container, 'Platz in der Reihe')];
    expect([row.value, col.value]).toEqual(['', '']);
    await type(row, '4');
    await submit(app.container, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(col.getAttribute('aria-invalid')).toBe('true');
    expect(error(col)).toBe('Bitte auch hier eine Zahl angeben oder beide Felder leer lassen.');
    expect(row.getAttribute('aria-invalid')).toBeNull();
  });

  it.each([
    ['0', '1'],
    ['1002', '1'],
    ['1', '2,5'],
    ['x', '1'],
  ])('rejects %s / %s', async (r, c) => {
    const server = seed('OWNER', [hive({ id: 'h1' })]);
    const app = await renderApp({ path: '/hives/h1/edit' });
    await until(() => app.text().includes('Platz in der Reihe'));
    await type(field(app.container, 'Reihe'), r);
    await type(field(app.container, 'Platz in der Reihe'), c);
    await submit(app.container, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('Bitte eine ganze Zahl von 1 bis 1001 angeben.');
  });

  it('takes 1001 as the largest place (stored 1000) when creating', async () => {
    const server = seed('OWNER', []);
    const app = await renderApp({ path: '/hives/create?apiaryId=a1' });
    await until(() => app.text().includes('Platz in der Reihe'));
    await type(field(app.container, 'Name'), 'Volk Linde');
    await type(field(app.container, 'Reihe'), '1001');
    await type(field(app.container, 'Platz in der Reihe'), ' 1 ');
    await submit(app.container, 'Anlegen');
    expect(server.lastBody('POST', '/api/hives')).toMatchObject({ positionRow: 1000, positionCol: 0 });
  });
});

describe('the layout without network', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(NOW);
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  async function offlineApp(snapshot: 'new' | 'old') {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    const active = HIVES.filter((h) => h.status === 'ACTIVE' || h.status === 'INACTIVE');
    if (snapshot === 'new') await saveHives('a1', active, BEFORE);
    else {
      await putSnapshot({
        key: 'hives:a1',
        at: BEFORE.toISOString(),
        data: active.map((h) => ({ id: h.id, name: h.name, status: h.status, apiaryId: h.apiaryId, inspectionType: h.inspectionType })),
      });
    }
    const server = seed();
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Volk 3'));
    return app;
  }

  it('keeps exactly the fields of the form, the layout and the frequency in hives:, null without a place', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive({ id: 'h1', notes: 'geheim', positionRow: 1, positionCol: 2 }), hive({ id: 'h3', name: 'Volk 3' })], BEFORE);
    const snap = await getSnapshot<Record<string, unknown>[]>('hives:a1');
    expect(snap?.data).toEqual([
      { id: 'h1', name: 'Volk 1', status: 'ACTIVE', apiaryId: 'a1', inspectionType: 'data_driven', positionRow: 1, positionCol: 2, frequencyDays: 7 },
      { id: 'h3', name: 'Volk 3', status: 'ACTIVE', apiaryId: 'a1', inspectionType: 'data_driven', positionRow: null, positionCol: null, frequencyDays: 7 },
    ]);
    for (const h of snap!.data) {
      expect(Object.keys(h).sort()).toEqual(['apiaryId', 'frequencyDays', 'id', 'inspectionType', 'name', 'positionCol', 'positionRow', 'status']);
    }
  });

  it('shows the layout from a new snapshot, without a way to edit', async () => {
    const app = await offlineApp('new');
    expect(button(app.container, 'Liste').getAttribute('aria-pressed')).toBe('true');
    await click(button(app.container, 'Lageplan'));
    expect(app.path()).toBe('/apiaries/a1?view=plan');
    expect(tiles(app.container)).toEqual([
      ['/hives/h2', 'Volk 2Reihe 1 · Platz 1Inaktiv'],
      ['/hives/h1', 'Volk 1Reihe 1 · Platz 2'],
    ]);
    expect(unplaced(app.container)).toEqual(['Volk 3']);
    expect(controls(app.container)).not.toContain('Bearbeiten');
  });

  it('says so for an old snapshot without the fields, no error', async () => {
    const app = await offlineApp('old');
    await click(button(app.container, 'Lageplan'));
    expect(app.text()).toContain('Lageplan ohne Netz erst, nachdem du den Stand einmal mit Netz geöffnet hast.');
    expect(region(app.container)).toBeNull();
    // The list still works from the same snapshot.
    await click(button(app.container, 'Liste'));
    expect(app.text()).toContain('Volk 1');
  });
});
