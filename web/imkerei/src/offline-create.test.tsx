// Actions of their own and harvest drafts without network
// (imkerei-offline-aktionen): action.create and harvest.create with the
// id of the entry as clientId, their refusals on the queue page and the
// snapshot treat:<apiaryId>.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  bindAccount,
  forgetApiary,
  offlineTreatmentProducts,
  saveApiaries,
  saveFeedTypes,
  saveHives,
  saveTreatmentProducts,
  treatKey,
} from './lib/offline';
import { enqueue, listCommands, queueState, snapshotKeys } from './lib/queue';
import { actionCreateCommand } from './lib/save';
import { syncNow } from './lib/sync';
import { apiary, box, FakeServer, hive, ME, treatmentProduct } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, type Rendered, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole } from './types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const NOW = new Date('2026-11-02T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

async function until(check: () => boolean | Promise<boolean>, rounds = 120) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

const SAVE_OFFLINE = 'Speichern – wird übertragen, sobald Netz da ist';
const OXAL = treatmentProduct({ id: '33333333-2222-4333-8444-555555555555', name: 'Oxalsäure 3,5 %', defaultUnit: 'ml', withdrawalPeriodDays: 0 });
const OWN_LOT = '77777777-2222-4333-8444-555555555555';
const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };

function seed(server: FakeServer, role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
  server.hives = [
    hive({ id: 'h1', name: 'Volk 1', boxes: [box({ id: 'b1', type: 'BROOD' }), box({ id: 'b2', position: 1, type: 'HONEY', frameCount: 6 })] }),
    hive({ id: 'h2', name: 'Volk 2' }),
  ];
  server.treatmentProducts = [{ ...OXAL }];
}

/** The device as after the apiary page with network an hour ago: account, apiary, hives, feed types and products. */
async function stored(server: FakeServer, role: ApiaryRole = 'OWNER') {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: server.apiaries, pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', server.hives, BEFORE);
  await saveFeedTypes('a1', [], BEFORE);
  await saveTreatmentProducts('a1', role, [OXAL], BEFORE);
}

function offline(server: FakeServer) {
  server.fail['*'] = 0;
  setOnline(false);
}

function online(server: FakeServer) {
  delete server.fail['*'];
  setOnline(true);
}

/** One run, until it refused an entry. */
async function sendUntilConflict() {
  await until(async () => {
    await syncNow({ force: true });
    return (await listCommands()).some((e) => e.state === 'conflict');
  });
}

/** "Jetzt senden" until nothing waits but conflicts. */
async function sendAll() {
  await until(async () => {
    await syncNow({ force: true });
    return queueState().entries.every((e) => e.state === 'conflict');
  });
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

const waitingList = (root: ParentNode) => root.querySelector<HTMLUListElement>('ul[aria-label="Wartende Aktionen"]');

async function feeding(app: Rendered) {
  await click(button(app.container, 'Aktion erfassen'));
  const d = dialog();
  await type(field<HTMLSelectElement>(d, 'Art'), 'FEEDING');
  await type(field<HTMLSelectElement>(d, 'Futterart'), 'SYRUP_3_2');
  await type(field(d, 'Menge'), '2');
  await submit(d, SAVE_OFFLINE);
}

async function treatment(app: Rendered) {
  await click(button(app.container, 'Aktion erfassen'));
  const d = dialog();
  await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
  await until(() => [...field<HTMLSelectElement>(dialog(), 'Mittel').options].some((o) => o.value === OXAL.id));
  await type(field<HTMLSelectElement>(dialog(), 'Mittel'), OXAL.id);
  await type(field(dialog(), 'Menge (optional)'), '30');
  await type(field(dialog(), 'Charge des Mittels (optional)'), 'L-7');
  await submit(dialog(), SAVE_OFFLINE);
}

describe('actions of their own without network', () => {
  it('a feeding and a treatment wait with clientId = entry id, show as waiting and go once the network is back', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    offline(server);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Die gespeicherten Aktionen gibt es nur mit Netz.'));

    await feeding(app);
    await until(() => app.text().includes('Fütterung ohne Netz gespeichert'));
    await treatment(app);
    await until(async () => (await listCommands()).length === 2);

    const entries = await listCommands();
    expect(entries.map((e) => e.kind)).toEqual(['action.create', 'action.create']);
    for (const e of entries) {
      expect(e.body.clientId).toBe(e.id);
      expect(e.hiveId).toBe('h1');
      expect(e.group).toBeUndefined();
    }
    expect(entries[1]!.body).toMatchObject({ type: 'TREATMENT', details: { productId: OXAL.id, product: OXAL.name, lotNumber: 'L-7' } });
    await until(() => waitingList(app.container)?.querySelectorAll('li').length === 2);
    const waiting = waitingList(app.container)!;
    expect(waiting.textContent).toContain('Fütterung');
    expect(waiting.textContent).toContain('Behandlung');
    expect([...waiting.querySelectorAll('li')].every((li) => li.textContent?.includes('wartet'))).toBe(true);
    expect(server.sent).toEqual([]);

    online(server);
    await sendAll();
    expect(await listCommands()).toEqual([]);
    expect(server.actions.map((a) => a.type).sort()).toEqual(['FEEDING', 'TREATMENT']);
    // The page loads anew from the module: the actions are stored, nothing waits.
    await until(() => !waitingList(app.container) && app.text().includes('L-7'));
    expect(app.text()).not.toContain('wartet');
  });

  it('a lost answer repeats the same clientId; the module keeps one action', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Aktion erfassen'));
    server.lose['POST /api/actions'] = 1;
    await click(button(app.container, 'Aktion erfassen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'NOTE');
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz'), 'Ruhig');
    await submit(dialog(), 'Speichern');
    await sendAll();
    const posts = server.sent.filter((s) => s.path === '/api/actions');
    expect(posts).toHaveLength(2);
    expect(posts[1]!.body).toEqual(posts[0]!.body);
    expect(server.actions).toHaveLength(1);
  });

  it('the dialog at an inspection stays online only for treatments', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!queryButton(app.container, 'Aktion hinzufügen'));
    setOnline(false);
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'TREATMENT');
    await flush();
    expect(dialog().textContent).toContain('Behandlungen nur mit Netz.');
  });
});

describe('refusals on the queue page', () => {
  /** Two waiting actions of Volk 1: a treatment with productId, then a note. */
  async function twoWaiting(productId: string) {
    const first = actionCreateCommand({
      hiveId: 'h1',
      type: 'TREATMENT',
      date: BEFORE.toISOString(),
      details: { type: 'TREATMENT', product: 'Altes Mittel', productId, quantity: 5, unit: 'ml' },
    });
    await enqueue({ ...first, kind: 'action.create' }, LABEL, 'h1');
    const second = actionCreateCommand({ hiveId: 'h1', type: 'NOTE', date: NOW.toISOString(), details: { type: 'NOTE', content: 'danach' } });
    await enqueue({ ...second, kind: 'action.create' }, LABEL, 'h1');
    return first;
  }

  it('an unknown product is a conflict with its own text, holds back the next entry of the hive and is edited into a new entry', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    await twoWaiting(OWN_LOT);
    await sendUntilConflict();
    const [refused, held] = await listCommands();
    expect(refused?.state).toBe('conflict');
    expect(refused?.status).toBe(400);
    expect(refused?.reason).toBe('unknownProduct');
    expect(held?.state).toBe('waiting');
    expect(server.sent.filter((s) => s.path === '/api/actions')).toHaveLength(1);

    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Das Mittel gibt es auf diesem Stand nicht mehr – bitte ein anderes wählen.'));
    expect(app.text()).toContain('Aktion: Behandlung');
    expect(queryButton(app.container, 'Bearbeiten')).toBeDefined();
    expect(queryButton(app.container, 'Verwerfen')).toBeDefined();

    await click(button(app.container, 'Bearbeiten'));
    await until(() => app.path() === '/hives/h1' && !!document.querySelector('dialog[open]'));
    const d = dialog();
    // The product is gone: the dialog shows it as "Anderes Mittel" with its name.
    await until(() => field<HTMLSelectElement>(dialog(), 'Mittel').value === '__OTHER__');
    expect(field(d, 'Name des Mittels').value).toBe('Altes Mittel');
    await type(field<HTMLSelectElement>(dialog(), 'Mittel'), OXAL.id);
    await submit(dialog(), 'Speichern');
    await sendAll();
    expect(await listCommands()).toEqual([]);
    expect(server.actions.map((a) => a.type).sort()).toEqual(['NOTE', 'TREATMENT']);
    expect(server.actions.find((a) => a.type === 'TREATMENT')?.details?.productId).toBe(OXAL.id);
  });

  it('a clientId taken with other content is a conflict with its own text; "Verwerfen" drops it', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    const first = await twoWaiting(OXAL.id);
    server.clientIds.set(`action:${ME.account}:${first.id}`, { id: 'x-old', body: '{}' });
    await sendUntilConflict();
    const [refused] = await listCommands();
    expect(refused?.status).toBe(409);
    expect(refused?.reason).toBe('clientIdReused');
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Dieser Eintrag wurde schon mit anderem Inhalt übertragen'));
    await click(button(app.container, 'Verwerfen'));
    await click(button(dialog(), 'Verwerfen'));
    await until(async () => (await listCommands()).every((e) => e.id !== first.id));
  });
});

describe('a harvest draft without network', () => {
  async function wizard(app: Rendered, label: string) {
    await until(() => !!queryButton(app.container, 'Weiter'));
    await submit(app.container, 'Weiter');
    await submit(app.container, 'Weiter');
    await submit(app.container, label);
  }

  it('fills the wizard from hives:, waits as harvest.create and goes to the harvests of the apiary', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    offline(server);
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    await until(() => app.text().includes('Ohne Netz: Die Völker kommen vom Gerät'));
    // Without boxes on the device nothing is preselected.
    expect(field(app.container, 'Volk 1').checked).toBe(false);
    await click(field(app.container, 'Volk 1'));
    await wizard(app, SAVE_OFFLINE);
    await until(() => app.text().includes('Ernte wartet auf Übertragung.'));
    expect(app.path()).toBe('/harvests?apiaryId=a1');
    const [e] = await listCommands();
    expect(e).toMatchObject({ kind: 'harvest.create', group: 'harvest:a1', hiveId: '' });
    expect(e?.body).toMatchObject({ apiaryId: 'a1', clientId: e?.id, harvestHives: [{ hiveId: 'h1', framesTaken: 1 }] });

    online(server);
    await sendAll();
    expect(server.harvests).toHaveLength(1);
    expect(await listCommands()).toEqual([]);
  });

  it('a repeat after a lost answer leaves one draft on the module', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    server.lose['POST /api/harvests'] = 1;
    await wizard(app, 'Ernte anlegen');
    await until(() => app.text().includes('Ernte wartet auf Übertragung.'));
    await sendAll();
    const posts = server.sent.filter((s) => s.path === '/api/harvests');
    expect(posts).toHaveLength(2);
    expect(posts[1]!.body).toEqual(posts[0]!.body);
    expect(server.harvests).toHaveLength(1);
  });

  it('an unknown hive is a conflict with its own text and "Bearbeiten" opens the wizard with the entry', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    offline(server);
    let app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    await until(() => !!queryButton(app.container, 'Weiter'));
    await click(field(app.container, 'Volk 2'));
    await wizard(app, SAVE_OFFLINE);
    await until(async () => (await listCommands()).length === 1);
    // Volk 2 moved away meanwhile.
    server.hives = server.hives.filter((h) => h.id !== 'h2');
    online(server);
    await sendAll();
    expect((await listCommands())[0]?.reason).toBe('unknownHive');

    app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Ein Volk gehört nicht mehr zu diesem Stand – bitte die Völker prüfen.'));
    expect(app.text()).toContain('Ernte-Entwurf');
    await click(button(app.container, 'Bearbeiten'));
    await until(() => app.path() === '/apiaries/a1/harvests/new' && !!queryButton(app.container, 'Weiter'));
    // Volk 2 is not offered any more; Volk 1 was not in the entry.
    expect(field(app.container, 'Volk 1').checked).toBe(false);
    await click(field(app.container, 'Volk 1'));
    await wizard(app, 'Ernte anlegen');
    await until(() => server.harvests.length === 1);
    await until(async () => (await listCommands()).length === 0);
  });
});

describe('the snapshot treat:', () => {
  it('keeps built-in and the keeper\'s products with name, unit and withdrawal period only', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary({ role: 'EDITOR', isShared: true })], pendingMemberships: 0 }, BEFORE);
    const keeper = treatmentProduct({ id: '44444444-2222-4333-8444-555555555555', name: 'Vom Halter', userId: null, withdrawalPeriodDays: 14 });
    const mine = treatmentProduct({ id: '55555555-2222-4333-8444-555555555555', name: 'Meins' });
    await saveTreatmentProducts('a1', 'EDITOR', [keeper, mine], BEFORE);
    const list = await offlineTreatmentProducts('a1', true, NOW);
    expect(list?.map((p) => [p.name, p.defaultUnit, p.withdrawalPeriodDays, p.userId])).toEqual([['Vom Halter', 'ml', 14, null]]);
  });

  it('goes with the apiary, when the write right goes and with another account, as feed: does', async () => {
    const server = new FakeServer().install();
    seed(server);
    await stored(server);
    expect(await snapshotKeys()).toContain(treatKey('a1'));
    // The share became read only.
    await saveApiaries({ apiaries: [apiary({ role: 'VIEWER', isShared: true })], pendingMemberships: 0 });
    expect(await snapshotKeys()).not.toContain(treatKey('a1'));

    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 });
    await saveTreatmentProducts('a1', 'OWNER', [OXAL]);
    await forgetApiary('a1');
    expect(await snapshotKeys()).not.toContain(treatKey('a1'));

    await saveTreatmentProducts('a1', 'OWNER', [OXAL]);
    expect(await snapshotKeys()).toContain(treatKey('a1'));
    // Another account signs in on the device (Abmelden, Kontowechsel).
    await bindAccount({ ...ME, account: 'other-account' });
    expect(await snapshotKeys()).not.toContain(treatKey('a1'));
  });

  it('is kept by the apiary page for those who may edit its hives only', async () => {
    for (const [role, kept] of [
      ['OWNER', true],
      ['VIEWER', false],
    ] as const) {
      const server = new FakeServer().install();
      seed(server, role);
      await bindTab(ME, BEFORE);
      const app = await renderApp({ path: '/apiaries/a1' });
      await until(() => app.text().includes('Volk 1'));
      for (let i = 0; i < 10; i++) await flush();
      expect((await snapshotKeys()).includes(treatKey('a1'))).toBe(kept);
      await bindAccount({ ...ME, account: `x-${role}` });
    }
  });
});
