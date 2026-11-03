import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { toActionInput } from './lib/actions';
import { applyUpdate, changedFields, localInspection, localInspections, type StoredInspection, storedOnly } from './lib/insp-local';
import { treatmentDefaults, treatmentDetails } from './components/treatment-fields';
import { bindAccount, feedKey, inspKey, saveApiaries, saveFeedTypes, saveHives, saveInspections } from './lib/offline';
import { enqueue, getSnapshot, listCommands, replaceOrAdd, snapshotKeys } from './lib/queue';
import { patchCommand } from './test/queue-store';
import { updateInspectionCommand } from './lib/save';
import { accountBound, startSync, syncNow } from './lib/sync';
import { action, apiary, FakeServer, feedType, hive, inspection, ME } from './test/fake-server';
import { bindTab, button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Inspection } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);
const DAY = 24 * 60 * 60 * 1000;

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

const OLD_SYRUP = feedType({ id: 'f0000000-0000-4000-8000-000000000001', label: 'Alter Sirup', archived: true });
const SYRUP = feedType({ id: 'f0000000-0000-4000-8000-000000000002', label: 'Mein Sirup' });
const BASE = '2026-11-01T12:00:00.000Z';
const FEEDING = action({
  id: 'x1',
  type: 'FEEDING',
  inspectionId: 'i1',
  date: '2026-11-01T10:00:00.000Z',
  details: { type: 'FEEDING', feedType: 'Alter Sirup', feedTypeId: OLD_SYRUP.id, amount: 2, unit: 'L', enteredAmount: 2, enteredUnit: 'l' },
});
const I1 = inspection({ id: 'i1', date: '2026-11-01T10:00:00.000Z', notes: 'Ruhig, viel Pollen', actions: [FEEDING], updatedAt: BASE });

/** The device as after loading the apiaries an hour ago. */
async function stored({ role = 'OWNER' }: { role?: ApiaryRole } = {}) {
  await bindTab(ME, BEFORE);
  await saveApiaries({ apiaries: [apiary({ role })], pendingMemberships: 0 }, BEFORE);
  await saveHives('a1', [hive()], BEFORE);
  await saveInspections('a1', [I1], BEFORE);
  await saveFeedTypes('a1', [SYRUP, OLD_SYRUP], BEFORE);
}

function seed(server: FakeServer, over: Partial<Inspection> = {}) {
  server.apiaries = [apiary()];
  server.hives = [hive()];
  server.inspections = [{ ...structuredClone(I1), ...over }];
  server.feedTypes = [SYRUP, OLD_SYRUP];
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

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');
const chip = () => document.querySelector('[aria-live="polite"] a[href="/queue"]')?.textContent ?? '';
const writes = (server: FakeServer) => server.calls().filter((c) => !c.startsWith('GET'));

describe('the snapshot insp:', () => {
  const at = (days: number, over: Partial<Inspection> = {}) =>
    inspection({ id: `i-${over.hiveId ?? 'h1'}-${days}`, date: new Date(NOW.getTime() - days * DAY).toISOString(), ...over });

  it('keeps the 3 newest completed inspections of each hive from 90 days, without authors', async () => {
    await bindTab(ME, BEFORE);
    await saveInspections('a1', [
      at(1),
      at(5),
      at(2, { status: 'SCHEDULED' }),
      at(10),
      at(20),
      at(3, { hiveId: 'h2' }),
      at(91, { hiveId: 'h2' }),
      at(4, { hiveId: 'h3', actions: [FEEDING] }),
    ]);
    const snap = await getSnapshot<StoredInspection[]>(inspKey('a1'));
    expect(snap!.data.map((i) => i.id)).toEqual(['i-h1-1', 'i-h2-3', 'i-h3-4', 'i-h1-5', 'i-h1-10']);
    expect(JSON.stringify(snap!.data)).not.toContain('createdByUserName');
    expect(JSON.stringify(snap!.data)).not.toContain('Bernd Helfer');
    expect(JSON.stringify(snap!.data)).not.toContain('Anna Imkerin');
    expect(snap!.data.find((i) => i.id === 'i-h3-4')!.actions[0]!.details).toEqual(FEEDING.details);
  });

  it('keeps at most 300 of an apiary', async () => {
    await bindTab(ME, BEFORE);
    const many = Array.from({ length: 120 }, (_, n) => [1, 2, 3].map((d) => at(d, { hiveId: `h${n}` }))).flat();
    await saveInspections('a1', many);
    expect((await getSnapshot<StoredInspection[]>(inspKey('a1')))!.data).toHaveLength(300);
  });

  it('writes nothing while the tab binds no account', async () => {
    await bindAccount(ME, BEFORE);
    await saveInspections('a1', [I1]);
    await saveFeedTypes('a1', [SYRUP]);
    expect(await snapshotKeys()).toEqual([]);
  });

  it('shows nothing of a snapshot older than 7 days', async () => {
    await bindTab(ME, BEFORE);
    await saveInspections('a1', [I1], new Date(NOW.getTime() - 7 * DAY - 1));
    expect(await localInspection('i1')).toBeNull();
    expect(await localInspections('h1')).toEqual([]);
    await saveInspections('a1', [I1], new Date(NOW.getTime() - 7 * DAY + 60_000));
    expect((await localInspection('i1'))?.notes).toBe('Ruhig, viel Pollen');
  });

  it('goes with its apiary, as feed: does', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary(), apiary({ id: 'a2' })], pendingMemberships: 0 });
    for (const id of ['a1', 'a2']) {
      await saveInspections(id, [I1]);
      await saveFeedTypes(id, [SYRUP]);
    }
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 });
    const keys = await snapshotKeys();
    expect(keys).toContain(inspKey('a1'));
    expect(keys).toContain(feedKey('a1'));
    expect(keys).not.toContain(inspKey('a2'));
    expect(keys).not.toContain(feedKey('a2'));
  });
});

describe('a treatment in insp:', () => {
  it('keeps the quantity as stored, also after an edit of its lot, so the dialog starts from 2.5 ml', () => {
    const treatment = action({
      id: 'x5',
      type: 'TREATMENT',
      inspectionId: 'i1',
      details: { type: 'TREATMENT', product: 'Milchsäure', quantity: 3, unit: 'ml', enteredQuantity: 2.5, enteredUnit: 'ml' },
    });
    const snap = storedOnly({ ...structuredClone(I1), actions: [treatment] });
    expect(snap.actions[0]?.details).toMatchObject({ quantity: 3, enteredQuantity: 2.5, enteredUnit: 'ml' });
    expect(treatmentDefaults(snap.actions[0]?.details, 'en')).toMatchObject({ dose: '2.5', treatmentUnit: 'ml' });
    const input = toActionInput(treatment);
    const edited = applyUpdate(snap, { actions: [{ ...input, details: { ...input.details, lotNumber: 'L2' } }] });
    expect(edited.actions[0]?.details).toMatchObject({ quantity: 2.5, unit: 'ml', enteredQuantity: 2.5, lotNumber: 'L2' });
    expect(treatmentDefaults(edited.actions[0]?.details, 'en')).toMatchObject({ dose: '2.5', lot: 'L2' });
  });
});

describe('a treatment in an insp: copy from before enteredQuantity', () => {
  // 2.5 ml stored; the copy only has the 3 ml the answer showed.
  const treatment = action({
    id: 'x5',
    type: 'TREATMENT',
    inspectionId: 'i1',
    details: { type: 'TREATMENT', product: 'Milchsäure', quantity: 3, unit: 'ml', lotNumber: 'L1' },
  });
  const snap = storedOnly({ ...structuredClone(I1), actions: [treatment] });
  const initial = snap.actions[0]?.details;

  it('a new lot sends the 3 ml it read without enteredQuantity, so the module keeps 2.5 ml', () => {
    const start = treatmentDefaults(initial, 'en');
    expect(start).toMatchObject({ dose: '3', treatmentUnit: 'ml' });
    const sent = treatmentDetails({ ...start, lot: 'L2' }, start, [], initial);
    expect(sent).toMatchObject({ type: 'TREATMENT', product: 'Milchsäure', quantity: 3, unit: 'ml', lotNumber: 'L2' });
    expect(sent).not.toHaveProperty('enteredQuantity');
    expect(sent).not.toHaveProperty('enteredUnit');
  });

  it('a quantity or unit changed goes as entered', () => {
    const start = treatmentDefaults(initial, 'en');
    expect(treatmentDetails({ ...start, dose: '2,5' }, start, [], initial)).toMatchObject({ quantity: 2.5, enteredQuantity: 2.5, enteredUnit: 'ml' });
    expect(treatmentDetails({ ...start, treatmentUnit: 'g' }, start, [], initial)).toMatchObject({ quantity: 3, enteredQuantity: 3, enteredUnit: 'g' });
  });
});

describe('an edit in the queue', () => {
  const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };
  const edit = (notes: string, base = BASE) => {
    const cmd = updateInspectionCommand('i1', { notes }, base);
    return { ...cmd, kind: 'inspection.update' as const };
  };

  it('a second one replaces the body of the waiting one and keeps its ifUpdatedAt', async () => {
    await bindAccount(ME);
    expect(await replaceOrAdd(edit('eins'), LABEL, 'h1', { group: 'edit:i1' })).toBe('added');
    const first = (await listCommands())[0]!;
    expect(await replaceOrAdd({ ...edit('zwei', '2026-11-02T00:00:00.000Z'), body: { notes: 'zwei', date: NOW.toISOString(), ifUpdatedAt: 'x' } }, LABEL, 'h1')).toBe(
      'replaced',
    );
    const list = await listCommands();
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({ id: first.id, createdAt: first.createdAt, group: 'edit:i1' });
    expect(list[0]!.body).toEqual({ notes: 'zwei', date: NOW.toISOString(), ifUpdatedAt: BASE });
  });

  it('one the module refused is not replaced', async () => {
    await bindAccount(ME);
    const e = await enqueue(edit('eins'), LABEL, 'h1');
    await patchCommand({ ...e, state: 'conflict', status: 409 });
    expect(await replaceOrAdd(edit('zwei'), LABEL, 'h1')).toBe('conflict');
    expect((await listCommands()).map((x) => x.body.notes)).toEqual(['eins']);
  });

  it('names the parts it changes against the module, never values', () => {
    const current = { ...I1, notes: 'Vom Tablet', updatedAt: '2026-11-02T08:00:00.000Z' };
    expect(changedFields({ notes: 'Ruhig, viel Pollen' }, current)).toEqual(['notes']);
    expect(changedFields({ notes: 'Vom Tablet', date: I1.date, isAllDay: false, actions: [{ type: 'NOTE', details: { type: 'NOTE' } }] }, current)).toEqual([
      'actions',
    ]);
    expect(
      changedFields(
        { observations: { ...I1.observations, strength: 8, additionalObservations: [] }, weatherConditions: 'sonnig', date: '2026-11-02T10:00:00.000Z' },
        current,
      ),
    ).toEqual(['date', 'observations', 'weather']);
    // The actions as the form sends them back unchanged are no change.
    expect(changedFields({ actions: [toActionInput(FEEDING)] }, current)).toEqual([]);
  });
});

describe('editing with network', () => {
  it('sends ifUpdatedAt; a 409 says that something changed meanwhile, the inspection on the device follows a success', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    // Someone else saves first.
    server.inspections[0]!.updatedAt = '2026-11-02T08:00:00.000Z';
    await type(field(app.container, 'Notizen'), 'Meine Notiz');
    await submit(app.container, 'Speichern');
    await until(() => app.text().includes('Das ging nicht, weil sich gerade etwas geändert hat.'));
    expect(server.lastBody('PATCH', '/api/inspections/i1')).toMatchObject({ notes: 'Meine Notiz', ifUpdatedAt: BASE });
    expect(server.inspections[0]!.notes).toBe('Ruhig, viel Pollen');
    expect(await listCommands()).toEqual([]);

    server.inspections[0]!.updatedAt = BASE;
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/inspections/i1');
    expect(server.inspections[0]!.notes).toBe('Meine Notiz');
    const snap = await getSnapshot<StoredInspection[]>(inspKey('a1'));
    expect(snap!.data[0]).toMatchObject({ notes: 'Meine Notiz', updatedAt: server.inspections[0]!.updatedAt });
  });
});

describe('an inspection without network', () => {
  it('the hive lists its latest inspections; the inspection shows notes and actions, "Löschen" (2g-ii-c-ii-b-iii), no author', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Letzte Durchsichten'));
    const recent = section(app.container, 'Letzte Durchsichten')!;
    await click(button(recent, '01.11.2026, 11:00'));
    expect(app.path()).toBe('/inspections/i1');
    await until(() => app.text().includes('Ruhig, viel Pollen'));
    expect(app.text()).toContain('Ohne Netz – Stand vom');
    expect(section(app.container, 'Aktionen')?.textContent).toContain('Fütterung');
    expect(section(app.container, 'Aktionen')?.textContent).toContain('Alter Sirup');
    expect(controls(app.container)).toContain('Bearbeiten');
    expect(button(app.container, 'Löschen')).toHaveProperty('disabled', false);
    expect(app.text()).not.toContain('Anna Imkerin');
    expect(app.text()).not.toContain('Bernd Helfer');
  });

  it('a hive page loaded with network lists the inspections of the device once its list gets no answer', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    server.fail['GET /api/inspections'] = 0;
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Ohne Netz nur die letzten Durchsichten auf diesem Gerät.'));
    const list = section(app.container, 'Durchsichten')!;
    expect(button(list, '01.11.2026, 11:00').getAttribute('href')).toBe('/inspections/i1');
    expect(list.textContent).toContain('Ohne Netz – Stand vom');
  });

  it('an inspection seen with network comes from the device once the network is gone', async () => {
    await stored();
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => !!queryButton(app.container, 'Löschen'));
    server.fail['*'] = 0;
    setOnline(false);
    await app.go('/hives/h1');
    await app.go('/inspections/i1');
    await until(() => app.text().includes('Ohne Netz – Stand vom'));
    expect(button(app.container, 'Löschen')).toHaveProperty('disabled', false);
    expect(app.text()).not.toContain('Anna Imkerin');
  });

  it('without the right to edit hives there is no "Bearbeiten"', async () => {
    await stored({ role: 'VIEWER' });
    offline();
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => app.text().includes('Ruhig, viel Pollen'));
    expect(queryButton(app.container, 'Bearbeiten')).toBeUndefined();
  });

  it('editing puts one update with the base into the queue and sends nothing; a second edit replaces it; with network it goes', async () => {
    await stored();
    const server = offline();
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    expect(app.text()).toContain('Ohne Netz – wird später übertragen.');
    await type(field(app.container, 'Notizen'), 'Erste Änderung');
    await submit(app.container, 'Speichern');
    await until(async () => (await listCommands()).length === 1);
    const [first] = await listCommands();
    expect(first).toMatchObject({ kind: 'inspection.update', path: '/api/inspections/i1', group: 'edit:i1', label: { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' } });
    expect(first!.body).toMatchObject({ notes: 'Erste Änderung', ifUpdatedAt: BASE });
    expect(first!.body.actions).toBeUndefined();
    await until(() => app.path() === '/inspections/i1' && app.text().includes('Erste Änderung'));
    expect(status(app.container)).toContain('Änderung ohne Netz gespeichert – wird später übertragen.');
    expect(app.text()).toContain('wartet');
    await until(() => chip().includes('1 wartet'));
    expect(writes(server)).toEqual([]);

    await click(button(app.container, 'Bearbeiten'));
    await until(() => field<HTMLTextAreaElement>(app.container, 'Notizen').value === 'Erste Änderung');
    await type(field(app.container, 'Notizen'), 'Zweite Änderung');
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/inspections/i1' && app.text().includes('Zweite Änderung'));
    const list = await listCommands();
    expect(list).toHaveLength(1);
    expect(list[0]!.id).toBe(first!.id);
    expect(list[0]!.body).toMatchObject({ notes: 'Zweite Änderung', ifUpdatedAt: BASE });
    expect(chip()).toContain('1 wartet');
    expect(writes(server)).toEqual([]);

    server.fail = {};
    setOnline(true);
    await until(async () => (await listCommands()).length === 0);
    expect(writes(server)).toEqual(['PATCH /api/inspections/i1']);
    const ins = server.inspections[0]!;
    expect(ins.notes).toBe('Zweite Änderung');
    expect(ins.actions[0]!.details?.feedTypeId).toBe(OLD_SYRUP.id);
    // The inspection on the device follows, with the new base.
    const snap = await getSnapshot<StoredInspection[]>(inspKey('a1'));
    expect(snap!.data[0]).toMatchObject({ notes: 'Zweite Änderung', updatedAt: ins.updatedAt });
    expect(ins.updatedAt).not.toBe(BASE);
  });

  it('a refused edit locks the form and points to the queue', async () => {
    await stored();
    offline();
    const e = await enqueue({ ...updateInspectionCommand('i1', { notes: 'x' }, BASE), kind: 'inspection.update' }, { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' }, 'h1');
    await patchCommand({ ...e, state: 'conflict', status: 409 });
    const app = await renderApp({ path: '/inspections/i1' });
    await until(() => app.text().includes('Konflikt'));
    await click(button(app.container, 'Bearbeiten'));
    await until(() => app.text().includes('Kläre das zuerst in der Warteschlange.'));
    expect(app.container.querySelector('textarea')).toBeNull();
    expect(button(app.container, 'Zur Warteschlange').getAttribute('href')).toBe('/queue');
    expect(button(app.container, 'Zurück zur Durchsicht').getAttribute('href')).toBe('/inspections/i1');
  });

  it('the feeding takes the feed types of feed:, an archived one of an existing action too', async () => {
    await stored();
    offline();
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    const edit = [...app.container.querySelectorAll('button')].find((b) => /^Fütterung.* bearbeiten$/.test(b.getAttribute('aria-label') ?? ''));
    await click(edit);
    await until(() => !!document.querySelector('dialog[open] optgroup'));
    const feed = field<HTMLSelectElement>(dialog(), 'Futterart');
    const names = [...feed.options].map((o) => o.textContent);
    expect(names).toContain('Mein Sirup');
    expect(names).toContain('Alter Sirup');
    expect(feed.value).toBe(OLD_SYRUP.id);
    // Its density comes from feed: as well: litres stay a choice.
    expect([...field<HTMLSelectElement>(dialog(), 'Einheit').options].map((o) => o.value)).toContain('l');
  });
});

describe('a refused edit in /queue', () => {
  const NEWER = '2026-11-02T08:00:00.000Z';

  async function refused(server: FakeServer) {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveInspections('a1', [I1], BEFORE);
    seed(server, { notes: 'Vom Tablet', updatedAt: NEWER });
    const e = await enqueue(
      { ...updateInspectionCommand('i1', { notes: 'Meine Notiz', observations: I1.observations }, BASE), kind: 'inspection.update' },
      { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' },
      'h1',
      { group: 'edit:i1' },
    );
    await patchCommand({ ...e, state: 'conflict', status: 409 });
  }

  it('says why and offers both ways out; "Server-Stand übernehmen" drops the edit and reads the inspection anew', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Die Durchsicht wurde inzwischen anderswo geändert'));
    expect(app.text()).toContain('Durchsicht ändern');
    expect(queryButton(app.container, 'Meine Änderung anwenden')).toBeDefined();
    await click(button(app.container, 'Server-Stand übernehmen'));
    await until(async () => (await listCommands()).length === 0);
    await until(async () => (await getSnapshot<StoredInspection[]>(inspKey('a1')))?.data[0]?.notes === 'Vom Tablet');
    expect((await getSnapshot<StoredInspection[]>(inspKey('a1')))!.data[0]!.updatedAt).toBe(NEWER);
    expect(writes(server)).toEqual([]);
  });

  it('"Meine Änderung anwenden" names what it overwrites and sends with the current updatedAt', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Meine Änderung anwenden'));
    await click(button(app.container, 'Meine Änderung anwenden'));
    await until(() => !!document.querySelector('dialog[open]'));
    expect(dialog().textContent).toContain('bei: Notizen.');
    expect(dialog().textContent).not.toContain('Beobachtungen');
    expect(dialog().textContent).not.toContain('Vom Tablet');
    await click(button(dialog(), 'Anwenden'));
    await until(async () => (await listCommands()).length === 0);
    expect(server.lastBody('PATCH', '/api/inspections/i1')).toMatchObject({ notes: 'Meine Notiz', ifUpdatedAt: NEWER });
    expect(server.inspections[0]!.notes).toBe('Meine Notiz');
  });

  it('says it loads the current version until the dialog opens', async () => {
    const server = new FakeServer().install();
    await refused(server);
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    const real = server.fetch.getMockImplementation()!;
    server.fetch.mockImplementation(async (input, init) => {
      if ((init?.method ?? 'GET') === 'GET' && new URL(String(input), 'https://imkerei.example').pathname === '/api/inspections/i1') await gate;
      return real(input, init);
    });
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Meine Änderung anwenden'));
    const status = () => [...app.container.querySelectorAll('li [role="status"]')].map((p) => p.textContent).join('');
    expect(status()).toBe('');
    await click(button(app.container, 'Meine Änderung anwenden'));
    expect(status()).toBe('Aktueller Stand wird geladen …');
    expect(document.querySelector('dialog[open]')).toBeNull();
    release();
    await until(() => !!document.querySelector('dialog[open]'));
    expect(status()).toBe('');
  });

  it('"Abbrechen" sends nothing; without network the button is off', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const app = await renderApp({ path: '/queue' });
    await until(() => !!queryButton(app.container, 'Meine Änderung anwenden'));
    await click(button(app.container, 'Meine Änderung anwenden'));
    await until(() => !!document.querySelector('dialog[open]'));
    await click(button(dialog(), 'Abbrechen'));
    expect(writes(server)).toEqual([]);
    expect(await listCommands()).toHaveLength(1);
    setOnline(false);
    await flush();
    expect(button(app.container, 'Meine Änderung anwenden').hasAttribute('disabled')).toBe(true);
  });

  it('404 says the inspection is gone', async () => {
    const server = new FakeServer().install();
    await refused(server);
    const [e] = await listCommands();
    await patchCommand({ ...e!, status: 404 });
    const app = await renderApp({ path: '/queue' });
    await until(() => app.text().includes('Die Durchsicht gibt es nicht mehr'));
    expect(queryButton(app.container, 'Meine Änderung anwenden')).toBeUndefined();
  });
});

describe('sync', () => {
  it('a forced run asked for while one is on follows it, without the waits', async () => {
    await bindAccount(ME);
    const LABEL = { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' };
    const first = await enqueue({ ...updateInspectionCommand('i1', { notes: 'a' }, BASE), kind: 'inspection.update' }, LABEL, 'h1');
    const sent: string[] = [];
    let release = () => {};
    const stop = startSync({
      send: (e) => {
        sent.push(e.id);
        return e.id === first.id ? new Promise<void>((resolve) => (release = resolve)) : Promise.resolve();
      },
    });
    accountBound(ME.account!);
    await until(() => sent.length === 1);
    // An entry that waits after a failure, put in while the run is on.
    const later = await enqueue({ ...updateInspectionCommand('i2', { notes: 'b' }, BASE), kind: 'inspection.update' }, LABEL, 'h2');
    await patchCommand({ ...later, attempts: 1, nextTryAt: NOW.getTime() + 10 * 60_000 });
    const forced = syncNow({ force: true });
    release();
    await forced;
    await until(() => sent.length === 2);
    expect(sent).toEqual([first.id, later.id]);
    stop();
  });
});
