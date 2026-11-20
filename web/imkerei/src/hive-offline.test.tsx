import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { offlineHiveById, saveApiaries, saveHives } from './lib/offline';
import { getSnapshot, listCommands, queueState } from './lib/queue';
import { apiary, FakeServer, hive, ME, UUID_V4 } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');
const DAY = 24 * 60 * 60 * 1000;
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

const HIVES = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2', status: 'INACTIVE' })];
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };
const QUEUED = 'Durchsicht für Volk 1 ohne Netz gespeichert – wird später übertragen.';
const OWN_FEED_FAILED = 'Die Futterarten des Stands konnten nicht geladen werden. Die Standard-Futterarten stehen zur Wahl.';

/** The device as after loading the apiaries an hour ago: account, apiary and, with hives, its hives. */
async function stored({ role = 'OWNER', hives = true }: { role?: ApiaryRole; hives?: boolean } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  if (hives) await saveHives('a1', HIVES, BEFORE);
}

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = HIVES.map((h) => ({ ...h }));
}

/** Network off: the browser says so and the module (with apiary and hives) answers nothing. */
function offline(server = new FakeServer().install()) {
  seed(server);
  server.fail['*'] = 0;
  setOnline(false);
  return server;
}

function online(server: FakeServer) {
  delete server.fail['*'];
  setOnline(true);
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? document.getElementById(id)?.textContent : undefined;
}

/** The link of the hive page to the queue, not the chip. */
const waitingLink = (root: ParentNode) =>
  [...root.querySelectorAll('a[href="/queue"]')].find((a) => !a.closest('[aria-live]'))?.textContent ?? null;
const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');

/** In the form: a feeding with a built-in feed type, as a person adds it. */
async function addFeeding(root: ParentNode) {
  await click(button(root, 'Aktion hinzufügen'));
  await type(field<HTMLSelectElement>(dialog(), 'Art'), 'FEEDING');
  const feed = field<HTMLSelectElement>(dialog(), 'Futterart');
  await type(feed, 'SYRUP_3_2');
  await type(field(dialog(), 'Menge'), '2,5');
  await type(field<HTMLSelectElement>(dialog(), 'Einheit'), 'l');
  return feed;
}

describe('offlineHiveById', () => {
  it('finds a hive in any hives:* with the five fields, the frequency, an empty score and offlineAt', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary(), apiary({ id: 'a2', name: 'Waldrand' })], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive({ id: 'h1' })], BEFORE);
    await saveHives('a2', [hive({ id: 'h9', name: 'Volk 9', apiaryId: 'a2', inspectionType: 'subjective', notes: 'nie', boxes: [] })], BEFORE);
    expect(await offlineHiveById('h9', NOW)).toEqual({
      id: 'h9',
      name: 'Volk 9',
      status: 'ACTIVE',
      apiaryId: 'a2',
      inspectionType: 'subjective',
      settings: { inspection: { frequencyDays: 7, calendarEnabled: true } },
      hiveScore: { overallScore: null, populationScore: null, storesScore: null, queenScore: null, warnings: [], confidence: 0 },
      lastInspectionWarnings: [],
      offlineAt: BEFORE.toISOString(),
    });
  });

  it('is null for an unknown hive or a snapshot older than 7 days', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', [hive({ id: 'h1' })], BEFORE);
    expect(await offlineHiveById('hx', NOW)).toBeNull();
    expect(await offlineHiveById('h1', new Date(BEFORE.getTime() + 7 * DAY + 1))).toBeNull();
    expect(await offlineHiveById('h1', new Date(BEFORE.getTime() + 7 * DAY))).not.toBeNull();
  });
});

describe('the hive page without network', () => {
  it('shows name, status, the steps that work offline and the hint from the snapshot, nothing that needs the network', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Weitere Angaben zum Volk gibt es nur mit Netz.'));
    expect(app.container.querySelector('h1')?.textContent).toBe('Volk 1');
    expect(app.text()).toContain('Aktiv');
    expect(app.text()).toContain('Ohne Netz – Stand vom 02.11.2026, 09:00');
    expect(button(app.container, 'Garten am Bach').getAttribute('href')).toBe('/apiaries/a1');
    expect(button(app.container, 'Durchsicht erfassen').getAttribute('href')).toBe('/hives/h1/inspections/create');
    expect(controls(app.container)).toContain('Schnellkontrolle');
    // New actions of their own wait in the queue; the stored ones need the network.
    await until(() => app.text().includes('Die gespeicherten Aktionen gibt es nur mit Netz.'));
    expect(controls(app.container)).toContain('Aktion erfassen');
    for (const gone of ['Durchsichten', 'Zargen', 'Bewertung', 'Geplante Durchsichten', 'Herkunft']) {
      expect(app.container.querySelector(`h2`)?.textContent).not.toBe(gone);
      expect([...app.container.querySelectorAll('h2')].map((h) => h.textContent)).not.toContain(gone);
    }
    for (const gone of ['Bearbeiten', 'Archivieren', 'Ableger bilden', 'Zargen einrichten']) expect(queryButton(app.container, gone)).toBeUndefined();
    // No entry waits yet: no link to the queue on the page.
    expect(waitingLink(app.container)).toBeNull();
  });

  it('has no buttons without the right to edit hives', async () => {
    await stored({ role: 'VIEWER' });
    offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Weitere Angaben zum Volk gibt es nur mit Netz.'));
    await flush();
    expect(queryButton(app.container, 'Durchsicht erfassen')).toBeUndefined();
    expect(queryButton(app.container, 'Schnellkontrolle')).toBeUndefined();
  });

  it('shows the error for a hive not on the device', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/hives/hx' });
    await until(() => app.text().includes('Keine Verbindung'));
    expect(app.text()).not.toContain('Weitere Angaben zum Volk');
  });

  it('a quick check waits in the queue, the page says so and counts the entry of the hive', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Schnellkontrolle'));
    await click(button(app.container, 'Schnellkontrolle'));
    expect(dialog().textContent).toContain('Ohne Netz – wird später übertragen.');
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz (optional)'), 'Flugloch voll');
    await submit(dialog(), 'Speichern');
    await until(() => status(app.container).includes('Schnellkontrolle für Volk 1 ohne Netz gespeichert – wird später übertragen.'));
    const entries = await listCommands();
    expect(entries.map((e) => [e.kind, e.hiveId])).toEqual([['quickCheck.create', 'h1']]);
    expect(entries[0]!.label).toEqual(LABEL);
    expect(server.sent).toEqual([]);
    await until(() => waitingLink(app.container) === '1 Eintrag dieses Volks wartet auf Übertragung');
  });

  it('never puts the minimal hive under keys.hive: editing still shows the error', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Weitere Angaben zum Volk gibt es nur mit Netz.'));
    await app.go('/hives/h1/edit');
    await until(() => app.text().includes('Keine Verbindung'));
    expect(app.text()).not.toContain('Volk bearbeiten');
    expect(app.container.querySelector('form')).toBeNull();
  });
});

describe('"Durchsicht erfassen" at the hive without network', () => {
  it('queues one inspection.create with the actions, sends nothing and lands on the hive with the notice', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Durchsicht erfassen'));
    await click(button(app.container, 'Durchsicht erfassen'));
    await until(() => app.text().includes('Ohne Netz – wird später übertragen.'));
    expect(app.path()).toBe('/hives/h1/inspections/create');
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'ohne Netz');
    // The own feed types do not come without network; the built-in ones do.
    const feed = await addFeeding(app.container);
    expect(reason(feed)).toBe(OWN_FEED_FAILED);
    await submit(dialog(), 'Übernehmen');
    const save = [...app.container.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent === 'Speichern')!;
    expect(save.disabled).toBe(false);
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/hives/h1' && status(app.container).includes(QUEUED));

    const entries = await listCommands();
    expect(entries).toHaveLength(1);
    const [e] = entries;
    expect(e).toMatchObject({ kind: 'inspection.create', hiveId: 'h1', label: LABEL, method: 'POST', path: '/api/inspections' });
    expect(e!.group).toBeUndefined();
    expect(String(e!.body.id)).toMatch(UUID_V4);
    expect(e!.body).toMatchObject({ hiveId: 'h1', notes: 'ohne Netz', status: 'COMPLETED' });
    expect(e!.body.actions).toEqual([
      {
        type: 'FEEDING',
        details: {
          type: 'FEEDING',
          feedType: 'Syrup 3:2',
          feedTypeId: 'SYRUP_3_2',
          concentration: '3:2',
          amount: 2.5,
          unit: 'l',
          enteredAmount: 2.5,
          enteredUnit: 'l',
        },
      },
    ]);
    expect(server.sent).toEqual([]);
    await until(() => waitingLink(app.container) === '1 Eintrag dieses Volks wartet auf Übertragung');

    // Network back: it goes out with its actions.
    online(server);
    await until(() => queueState().entries.length === 0);
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['POST /api/inspections']);
    expect(server.inspections.map((i) => [i.id, i.hiveId, i.notes, i.actions.length])).toEqual([[e!.body.id, 'h1', 'ohne Netz', 1]]);
  });

  it('"Abbrechen" goes back to the hive page', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!queryButton(app.container, 'Abbrechen'));
    await click(button(app.container, 'Abbrechen'));
    await until(() => app.text().includes('Weitere Angaben zum Volk gibt es nur mit Netz.'));
    expect(app.path()).toBe('/hives/h1');
  });
});

describe('"Durchsicht erfassen" with network', () => {
  it('without an answer (status 0) queues the same command it tried', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!queryButton(app.container, 'Abbrechen'));
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'verloren');
    server.fail['POST /api/inspections'] = 0;
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/hives/h1' && status(app.container).includes(QUEUED));
    const entries = await listCommands();
    expect(entries.map((e) => e.kind)).toEqual(['inspection.create']);
    expect(server.sent).toHaveLength(1);
    expect(entries[0]!.body.id).toBe(server.sent[0]!.body?.id);
    expect(entries[0]!.label).toEqual(LABEL);
  });

  it('with 201 goes to the inspection as before, nothing waits', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!queryButton(app.container, 'Abbrechen'));
    await submit(app.container, 'Speichern');
    await until(() => app.path().startsWith('/inspections/'));
    expect(app.path()).toBe(`/inspections/${String(server.sent[0]!.body?.id)}`);
    expect(await listCommands()).toEqual([]);
  });
});

describe('the apiary page and the hives on the device', () => {
  it('without network lists the hives of hives:<apiaryId> with links', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => !!app.container.querySelector('a[href="/hives/h2"]'));
    expect(button(app.container, 'Volk 1').getAttribute('href')).toBe('/hives/h1');
    expect(button(app.container, 'Volk 2').getAttribute('href')).toBe('/hives/h2');
    expect(app.text()).toContain('Inaktiv');
    await click(button(app.container, 'Volk 1'));
    await until(() => app.text().includes('Weitere Angaben zum Volk gibt es nur mit Netz.'));
    expect(app.path()).toBe('/hives/h1');
  });

  it('lists nothing without the hives on the device or without the right to edit hives', async () => {
    await stored({ hives: false });
    offline();
    let app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Ohne Netz – Stand vom'));
    await flush();
    expect(app.container.querySelector('a[href^="/hives/"]')).toBeNull();

    await stored({ role: 'VIEWER' });
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Ohne Netz – Stand vom'));
    await flush();
    expect(app.container.querySelector('a[href^="/hives/"]')).toBeNull();
  });

  it('with network keeps the active hives of the apiary for the way without network', async () => {
    const server = new FakeServer().install();
    seed(server);
    await renderApp({ path: '/apiaries/a1' });
    await until(async () => !!(await getSnapshot('hives:a1')));
    const snap = await getSnapshot<{ id: string }[]>('hives:a1');
    // GET /api/hives?apiaryId= of the fake answers the active ones only.
    expect(snap!.data.map((h) => h.id)).toEqual(['h1']);
  });
});
