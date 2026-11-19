import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { toActionInput } from './lib/actions';
import { formatDate } from './lib/format';
import { listCommands, queueState } from './lib/queue';
import {
  action,
  apiary,
  BUILTIN_PRODUCTS,
  FakeServer,
  hive,
  inspection,
  ME_SUB,
  shownTreatmentQuantity,
  treatmentProduct,
} from './test/fake-server';
import { button, click, controls, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { type Action, type ApiaryRole, type Batch, type BatchHive, RIGHT_READ } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const NOW = new Date('2026-11-02T09:00:00.000Z');
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

const [VARROMED, OXALIC, APIVAR, CHECKMITE] = BUILTIN_PRODUCTS.map((p) => p.id) as [string, string, string, string];
const MINE = treatmentProduct();
const KEEPERS = treatmentProduct({ id: '55555555-2222-4333-8444-555555555555', name: 'Thymovar vom Halter', userId: 'sub-keeper', withdrawalPeriodDays: 14 });

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

/** The groups of a select as label → option texts. */
function groups(select: HTMLSelectElement) {
  return Object.fromEntries([...select.querySelectorAll('optgroup')].map((g) => [g.label, [...g.querySelectorAll('option')].map((o) => o.text)]));
}

function saveButton(root: ParentNode, name: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((x) => x.textContent?.trim() === name);
  if (!b) throw new Error(`no submit "${name}"`);
  return b;
}

async function until(check: () => boolean | Promise<boolean>, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

function seed(server: FakeServer, actions: Action[] = [], role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
  server.hives = [hive()];
  server.actions = actions;
  server.treatmentProducts = [{ ...MINE }];
  server.keeperProducts = [{ ...KEEPERS }];
}

/** The hive page with the dialog of a new treatment open. */
async function newTreatment(_server: FakeServer, day = '2026-10-28') {
  const app = await renderApp({ path: '/hives/h1' });
  await click(button(app.container, 'Aktion erfassen'));
  const d = dialog();
  await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
  await type(field(d, 'Datum'), day);
  await flush();
  return { app, d };
}

describe('a treatment at a hive', () => {
  it('sends product, amount with a comma, unit of the product and lot; the list shows them as entered', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { app, d } = await newTreatment(server);
    expect(server.calls()).toContain('GET /api/treatment-products?apiaryId=a1');
    const product = field<HTMLSelectElement>(d, 'Mittel');
    expect(groups(product)).toEqual({ Eingebaut: ['VarroMed', 'Oxalic Acid', 'Apivar', 'CheckMite+'], Eigene: ['Oxalsäure 3,5 %'] });
    // The unit follows the product.
    await type(product, OXALIC);
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('g');
    await type(product, APIVAR);
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('pcs');
    await type(product, VARROMED);
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('ml');
    await type(field(d, 'Menge (optional)'), '2,5');
    await type(field(d, 'Charge des Mittels (optional)'), ' AB12 ');
    await submit(d, 'Speichern');
    const body = server.lastBody('POST', '/api/actions');
    expect(body.type).toBe('TREATMENT');
    expect(body.details).toEqual({
      type: 'TREATMENT',
      product: 'VarroMed',
      productId: VARROMED,
      quantity: 2.5,
      unit: 'ml',
      enteredQuantity: 2.5,
      enteredUnit: 'ml',
      lotNumber: 'AB12',
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    // The list shows the quantity as entered, not the 3 ml the module rounds it to.
    expect(app.text()).toContain('2,5 ml VarroMed Ch.-B. AB12');
    expect(controls(app.container)).toContain('Behandlung 2,5 ml VarroMed Ch.-B. AB12 bearbeiten');
  });

  it('"Anderes Mittel" needs a name, then sends productId null; without amount quantity is null', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { app, d } = await newTreatment(server);
    await type(field<HTMLSelectElement>(d, 'Mittel'), '__OTHER__');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    expect(server.sent).toEqual([]);
    await type(field(d, 'Name des Mittels'), '  Milchsäure 15 %  ');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'l');
    await type(field(d, 'Dauer (optional)'), '2 Wochen');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toEqual({
      type: 'TREATMENT',
      product: 'Milchsäure 15 %',
      productId: null,
      quantity: null,
      unit: 'l',
      duration: '2 Wochen',
    });
    expect(app.text()).toContain('Milchsäure 15 %');
  });

  it('checks amount, lot and duration like the server and sends nothing then', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment(server);
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte ausfüllen.');
    await type(field<HTMLSelectElement>(d, 'Mittel'), VARROMED);
    for (const bad of ['0', 'abc', '1000001', '-2']) {
      await type(field(d, 'Menge (optional)'), bad);
      await submit(d, 'Speichern');
      expect(d.textContent, bad).toContain('Bitte eine Menge größer als 0 angeben, z. B. 2,5.');
    }
    await type(field(d, 'Menge (optional)'), '1');
    await type(field(d, 'Charge des Mittels (optional)'), 'x'.repeat(101));
    await type(field(d, 'Dauer (optional)'), 'y'.repeat(101));
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Das ist zu lang.');
    expect(server.sent).toEqual([]);
  });

  it('shows the withdrawal period of the product, with the date until it ends', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { d } = await newTreatment(server, '2026-10-28');
    const product = field<HTMLSelectElement>(d, 'Mittel');
    await type(product, VARROMED);
    expect(reason(product)).toBe(`Wartezeit: 0 Tage, bis ${formatDate(new Date('2026-10-28T12:00:00').toISOString(), 'de')}`);
    await type(product, CHECKMITE);
    // 42 days on: 9 December.
    expect(reason(product)).toBe(`Wartezeit: 42 Tage, bis ${formatDate(new Date('2026-12-09T12:00:00').toISOString(), 'de')}`);
    expect(reason(product)).toContain('09.12.2026');
    await type(field(d, 'Datum'), '2026-11-01');
    expect(reason(product)).toContain('13.12.2026');
    // Without a withdrawal period no hint.
    await type(product, APIVAR);
    expect(reason(product)).toBeUndefined();
    expect(d.textContent).not.toContain('Wartezeit');
  });

  it('changing only the note sends the details as toActionInput has them, mite counts included', async () => {
    const server = new FakeServer().install();
    const stored = action({
      id: 'x1',
      type: 'TREATMENT',
      notes: 'erste',
      details: {
        type: 'TREATMENT',
        product: 'VarroMed',
        productId: VARROMED,
        quantity: 50,
        unit: 'ml',
        lotNumber: 'L1',
        duration: '3 Wochen',
        miteCountMethod: 'NATURAL_DROP',
        miteCountBefore: 12,
        miteCountAfter: 3,
        miteSampleSize: 300,
        withdrawalPeriodDays: 0,
      },
    });
    seed(server, [stored]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Behandlung 50 ml VarroMed Ch.-B. L1 bearbeiten'));
    let d = dialog();
    expect(field<HTMLSelectElement>(d, 'Mittel').value).toBe(VARROMED);
    expect(field(d, 'Menge (optional)').value).toBe('50');
    expect(field(d, 'Charge des Mittels (optional)').value).toBe('L1');
    expect(field(d, 'Dauer (optional)').value).toBe('3 Wochen');
    await type(field<HTMLTextAreaElement>(d, 'Notizen (optional)'), 'nur die Notiz');
    await submit(d, 'Speichern');
    const put = server.lastBody('PUT', '/api/actions/x1');
    expect(put.details).toEqual(toActionInput(stored).details);
    expect(put.notes).toBe('nur die Notiz');

    // A changed amount sends new details; the mite counts stay as they were.
    await click(button(app.container, 'Behandlung 50 ml VarroMed Ch.-B. L1 bearbeiten'));
    d = dialog();
    await type(field(d, 'Menge (optional)'), '40');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', '/api/actions/x1').details).toEqual({
      type: 'TREATMENT',
      product: 'VarroMed',
      productId: VARROMED,
      quantity: 40,
      unit: 'ml',
      enteredQuantity: 40,
      enteredUnit: 'ml',
      lotNumber: 'L1',
      duration: '3 Wochen',
      miteCountMethod: 'NATURAL_DROP',
      miteCountBefore: 12,
      miteCountAfter: 3,
      miteSampleSize: 300,
    });
  });

  it.each([
    { stored: 2.5, unit: 'ml', shown: '2,5 ml', dose: '2,5', sent: 'ml' },
    { stored: 1500, unit: 'ml', shown: '1.500 ml', dose: '1500', sent: 'ml' },
    { stored: 1.25, unit: 'L', shown: '1,25 L', dose: '1,25', sent: 'L' },
    { stored: 12.34, unit: 'g', shown: '12,34 g', dose: '12,34', sent: 'g' },
  ])('changing only the lot of $stored $unit sends the quantity as stored, not as the module rounds it', async ({ stored, unit, shown, dose, sent }) => {
    const server = new FakeServer().install();
    const display = shownTreatmentQuantity(stored, unit);
    seed(server, [
      action({
        id: 'x2',
        type: 'TREATMENT',
        details: { type: 'TREATMENT', product: 'VarroMed', productId: VARROMED, ...display, enteredQuantity: stored, enteredUnit: unit, lotNumber: 'L1' },
      }),
    ]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, `Behandlung ${shown} VarroMed Ch.-B. L1 bearbeiten`));
    const d = dialog();
    expect(field(d, 'Menge (optional)').value).toBe(dose);
    await type(field(d, 'Charge des Mittels (optional)'), 'L2');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', '/api/actions/x2').details).toMatchObject({ quantity: stored, unit: sent, enteredQuantity: stored, enteredUnit: sent, lotNumber: 'L2' });
    // The list still shows it as entered.
    expect(controls(app.container)).toContain(`Behandlung ${shown} VarroMed Ch.-B. L2 bearbeiten`);
  });

  it('2.5 ml set to 3 ml (what the module would round it to) goes as entered, so the module takes 3 ml', async () => {
    const server = new FakeServer().install();
    seed(server, [
      action({
        id: 'x2',
        type: 'TREATMENT',
        details: { type: 'TREATMENT', product: 'VarroMed', productId: VARROMED, quantity: 3, unit: 'ml', enteredQuantity: 2.5, enteredUnit: 'ml' },
      }),
    ]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Behandlung 2,5 ml VarroMed bearbeiten'));
    const d = dialog();
    await type(field(d, 'Menge (optional)'), '3');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', '/api/actions/x2').details).toMatchObject({ quantity: 3, unit: 'ml', enteredQuantity: 3, enteredUnit: 'ml' });
  });

  it.each([
    { name: 'only the lot', dose: null, details: { quantity: 3, unit: 'ml', lotNumber: 'L2' }, entered: false },
    { name: 'the quantity', dose: '2', details: { quantity: 2, unit: 'ml', enteredQuantity: 2, enteredUnit: 'ml', lotNumber: 'L2' }, entered: true },
  ])('a treatment read without enteredQuantity (an old copy): changing $name sends enteredQuantity only for a quantity changed', async ({ dose, details, entered }) => {
    const server = new FakeServer().install();
    seed(server, [
      action({
        id: 'x2',
        type: 'TREATMENT',
        details: { type: 'TREATMENT', product: 'VarroMed', productId: VARROMED, quantity: 3, unit: 'ml', lotNumber: 'L1' },
      }),
    ]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Behandlung 3 ml VarroMed Ch.-B. L1 bearbeiten'));
    const d = dialog();
    expect(field(d, 'Menge (optional)').value).toBe('3');
    await type(field(d, 'Charge des Mittels (optional)'), 'L2');
    if (dose !== null) await type(field(d, 'Menge (optional)'), dose);
    await submit(d, 'Speichern');
    const sent = server.lastBody('PUT', '/api/actions/x2').details as Record<string, unknown>;
    expect(sent).toMatchObject(details);
    expect('enteredQuantity' in sent).toBe(entered);
    expect('enteredUnit' in sent).toBe(entered);
  });

  it('toActionInput sends the quantity of a treatment as stored', () => {
    const a = action({
      id: 'x4',
      type: 'TREATMENT',
      details: { type: 'TREATMENT', product: 'VarroMed', quantity: 3, unit: 'ml', enteredQuantity: 2.5, enteredUnit: 'ml', withdrawalPeriodDays: 0 },
    });
    expect(toActionInput(a).details).toEqual({ type: 'TREATMENT', product: 'VarroMed', quantity: 2.5, unit: 'ml', enteredQuantity: 2.5, enteredUnit: 'ml' });
  });

  it('a product that is gone shows as "Anderes Mittel" with its stored name', async () => {
    const server = new FakeServer().install();
    const gone = '66666666-2222-4333-8444-555555555555';
    const stored = action({
      id: 'x1',
      type: 'TREATMENT',
      details: { type: 'TREATMENT', product: 'Altes Mittel', productId: gone, quantity: 2000, unit: 'L' },
    });
    seed(server, [stored]);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Behandlung 2.000 L Altes Mittel bearbeiten'));
    const d = dialog();
    expect(field<HTMLSelectElement>(d, 'Mittel').value).toBe('__OTHER__');
    expect(field(d, 'Name des Mittels').value).toBe('Altes Mittel');
    // Unchanged it goes back as it was.
    await type(field<HTMLTextAreaElement>(d, 'Notizen (optional)'), 'Notiz');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', '/api/actions/x1').details).toEqual(toActionInput(stored).details);
  });

  it('at an apiary of someone else the products of its keeper show, never the own ones', async () => {
    const server = new FakeServer().install();
    seed(server, [], 'EDITOR');
    const { d } = await newTreatment(server);
    const product = field<HTMLSelectElement>(d, 'Mittel');
    expect(groups(product)).toEqual({
      Eingebaut: ['VarroMed', 'Oxalic Acid', 'Apivar', 'CheckMite+'],
      'Mittel der Halterin oder des Halters': ['Thymovar vom Halter'],
    });
    expect(d.textContent).not.toContain('sub-keeper');
    expect(d.textContent).not.toContain(ME_SUB);
    await type(product, KEEPERS.id);
    expect(reason(product)).toContain('Wartezeit: 14 Tage, bis');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toMatchObject({ productId: KEEPERS.id, product: 'Thymovar vom Halter', unit: 'ml' });
  });

  it('a VIEWER has no button to record one and loads no products', async () => {
    const server = new FakeServer().install();
    seed(server, [action({ id: 'x1', type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Apivar', quantity: 2, unit: 'pcs' } })], 'VIEWER');
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('2 Stk. Apivar');
    expect(queryButton(app.container, 'Aktion erfassen')).toBeUndefined();
    expect(controls(app.container).filter((n) => n.startsWith('Behandlung'))).toEqual([]);
    expect(server.calls().filter((c) => c.includes('treatment-products'))).toEqual([]);
  });

  it('without the products the choice says so and "Anderes Mittel" stays', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['GET /api/treatment-products'] = 500;
    const { d } = await newTreatment(server);
    const product = field<HTMLSelectElement>(d, 'Mittel');
    expect(reason(product)).toBe('Die Mittel konnten nicht geladen werden. „Anderes Mittel“ steht zur Wahl.');
    expect([...product.options].map((o) => o.value)).toEqual(['', '__OTHER__']);
  });

  it('without network a treatment of its own waits in the queue, its lot typed freely', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await click(button(app.container, 'Aktion erfassen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
    await flush();
    expect(d.textContent).not.toContain('Behandlungen nur mit Netz.');
    await type(field<HTMLSelectElement>(d, 'Mittel'), '__OTHER__');
    await type(field(d, 'Name des Mittels'), 'Oxalsäure');
    await type(field(d, 'Charge des Mittels (optional)'), 'L-7');
    await submit(d, 'Speichern – wird übertragen, sobald Netz da ist');
    await until(async () => (await listCommands()).length === 1);
    const [e] = await listCommands();
    expect(e?.kind).toBe('action.create');
    expect(e?.body).toMatchObject({ type: 'TREATMENT', hiveId: 'h1', clientId: e?.id, details: { product: 'Oxalsäure', lotNumber: 'L-7' } });
    expect(server.sent).toEqual([]);
  });
});

describe('a treatment at an inspection', () => {
  it('is added as an action and goes with the POST of the inspection', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    await click(button(app.container, 'Aktion hinzufügen'));
    const d = dialog();
    await type(field<HTMLSelectElement>(d, 'Art'), 'TREATMENT');
    await flush();
    const product = field<HTMLSelectElement>(d, 'Mittel');
    await type(product, CHECKMITE);
    // No date at the inspection: the period alone.
    expect(reason(product)).toBe('Wartezeit: 42 Tage');
    await type(field(d, 'Menge (optional)'), '2');
    await submit(d, 'Übernehmen');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('2 Stk. CheckMite+');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('POST', '/api/inspections').actions).toEqual([
      {
        type: 'TREATMENT',
        details: { type: 'TREATMENT', product: 'CheckMite+', productId: CHECKMITE, quantity: 2, unit: 'pcs', enteredQuantity: 2, enteredUnit: 'pcs' },
      },
    ]);
  });

  it('a changed treatment goes with the PATCH; an unchanged one does not block the queue without network', async () => {
    const server = new FakeServer().install();
    seed(server);
    const treatment = action({
      id: 'x3',
      inspectionId: 'i1',
      type: 'TREATMENT',
      details: { type: 'TREATMENT', product: 'VarroMed', productId: VARROMED, quantity: 50, unit: 'ml', withdrawalPeriodDays: 0 },
    });
    server.inspections = [inspection({ actions: [treatment] })];
    let app = await renderApp({ path: '/inspections/i1/edit' });
    await click(button(app.container, 'Behandlung 50 ml VarroMed bearbeiten'));
    await type(field(dialog(), 'Charge des Mittels (optional)'), 'C7');
    await submit(dialog(), 'Übernehmen');
    await submit(app.container, 'Speichern');
    // Read without enteredQuantity and not changed: the quantity goes without it.
    expect(server.lastBody('PATCH', '/api/inspections/i1').actions).toEqual([
      {
        type: 'TREATMENT',
        details: {
          type: 'TREATMENT',
          product: 'VarroMed',
          productId: VARROMED,
          quantity: 50,
          unit: 'ml',
          lotNumber: 'C7',
        },
      },
    ]);

    // Without network: opening and applying it unchanged keeps saving on.
    app = await renderApp({ path: '/inspections/i1/edit' });
    setOnline(false);
    await flush();
    const save = saveButton(app.container, 'Speichern');
    expect(save.disabled).toBe(false);
    expect(app.text()).not.toContain('Behandlungen nur mit Netz.');
  });
});

describe('a treatment in a batch inspection', () => {
  function entry(hiveId: string, order: number, over: Partial<BatchHive> = {}): BatchHive {
    return { id: `e-${hiveId}`, hiveId, order, status: 'PENDING', inspectionId: null, completedAt: null, skippedCount: 0, hive: null, ...over };
  }

  it('without network blocks saving while a new treatment is there; without it the step goes into the queue', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.hives = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' })];
    const batch: Batch = {
      id: 'b1',
      name: 'Herbstdurchsicht',
      apiaryId: 'a1',
      status: 'IN_PROGRESS',
      startedAt: new Date(NOW.getTime() - 10 * 60_000).toISOString(),
      completedAt: null,
      createdAt: '2026-11-02T08:45:00.000Z',
      updatedAt: '2026-11-02T08:50:00.000Z',
      hives: [entry('h1', 0), entry('h2', 1)],
      progress: { total: 0, completed: 0, pending: 0, cancelled: 0, elapsedMinutes: null, averageMinutesPerHive: null, estimatedRemainingMinutes: null },
    };
    server.batches.push(batch);
    const app = await renderApp({ path: '/batch-inspections/b1/inspect' });
    await until(() => !!queryButton(app.container, 'Aktion hinzufügen'));
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'TREATMENT');
    await flush();
    await type(field<HTMLSelectElement>(dialog(), 'Mittel'), VARROMED);
    await submit(dialog(), 'Übernehmen');
    expect(app.text()).toContain('VarroMed');

    server.fail['*'] = 0;
    setOnline(false);
    await flush();
    let save = saveButton(app.container, 'Speichern und weiter');
    expect(save.disabled).toBe(true);
    expect(reason(save)).toBe('Behandlungen nur mit Netz.');

    await click(button(app.container, 'Behandlung VarroMed löschen'));
    save = saveButton(app.container, 'Speichern und weiter');
    expect(save.disabled).toBe(false);
    await submit(app.container, 'Speichern und weiter');
    await until(() => queueState().entries.length === 1);
    const [cmd] = await listCommands();
    expect(cmd?.kind).toBe('batch.inspect');
    expect(cmd?.body.actions).toBeUndefined();
  });
});

describe('the page of treatment products', () => {
  function seedPage(server: FakeServer) {
    server.apiaries = [apiary()];
    server.treatmentProducts = [{ ...MINE }];
  }

  it('lists own and built-in products; built-in ones have no buttons', async () => {
    const server = new FakeServer().install();
    seedPage(server);
    const app = await renderApp({ path: '/treatment-products' });
    expect(server.calls()).toContain('GET /api/treatment-products');
    expect(app.text()).toContain('Oxalsäure 3,5 %flüssig · ml · Wartezeit 0 Tage');
    expect(app.text()).toContain('CheckMite+Streifen · Stk. · Wartezeit 42 Tage');
    expect(app.text()).toContain('ApivarStreifen · Stk. · ohne Wartezeit');
    expect(controls(app.container).filter((n) => /bearbeiten|löschen/.test(n))).toEqual([
      'Oxalsäure 3,5 % bearbeiten',
      'Oxalsäure 3,5 % löschen',
    ]);
  });

  it('creates, edits and deletes an own product; a taken name says so', async () => {
    const server = new FakeServer().install();
    seedPage(server);
    const app = await renderApp({ path: '/treatment-products' });
    await click(button(app.container, 'Mittel anlegen'));
    let d = dialog();
    expect(document.activeElement).toBe(field(d, 'Name'));
    await type(field(d, 'Name'), 'x');
    await type(field(d, 'Dichte in g/ml (optional)'), '11');
    await type(field(d, 'Wartezeit in Tagen (optional)'), '366');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte 2 bis 120 Zeichen angeben.');
    expect(d.textContent).toContain('Bitte eine Zahl über 0 bis höchstens 10 angeben');
    expect(d.textContent).toContain('Bitte eine ganze Zahl von 0 bis 365 angeben');
    expect(server.sent).toEqual([]);

    await type(field(d, 'Name'), ' Oxalsäure 3,5 % ');
    await type(field(d, 'Dichte in g/ml (optional)'), '1,05');
    await type(field(d, 'Wartezeit in Tagen (optional)'), '');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Name schon vergeben.');

    await type(field(d, 'Name'), 'Ameisensäure 60 %');
    await type(field<HTMLSelectElement>(d, 'Anwendung (optional)'), 'EVAPORATE');
    await type(field(d, 'Wartezeit in Tagen (optional)'), '0');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/treatment-products')).toEqual({
      name: 'Ameisensäure 60 %',
      physicalForm: 'LIQUID',
      applicationMethod: 'EVAPORATE',
      defaultUnit: 'ml',
      density: 1.05,
      withdrawalPeriodDays: 0,
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.text()).toContain('Ameisensäure 60 %');

    await click(button(app.container, 'Oxalsäure 3,5 % bearbeiten'));
    d = dialog();
    expect(field(d, 'Name').value).toBe('Oxalsäure 3,5 %');
    await type(field<HTMLSelectElement>(d, 'Form'), 'POWDER');
    await type(field<HTMLSelectElement>(d, 'Standardeinheit'), 'g');
    await type(field<HTMLSelectElement>(d, 'Anwendung (optional)'), '');
    await type(field(d, 'Wartezeit in Tagen (optional)'), '');
    await submit(d, 'Speichern');
    expect(server.lastBody('PUT', `/api/treatment-products/${MINE.id}`)).toEqual({
      name: 'Oxalsäure 3,5 %',
      physicalForm: 'POWDER',
      applicationMethod: null,
      defaultUnit: 'g',
      density: null,
      withdrawalPeriodDays: null,
    });
    expect(app.text()).toContain('Oxalsäure 3,5 %Pulver · g · ohne Wartezeit');

    await click(button(app.container, 'Oxalsäure 3,5 % löschen'));
    d = dialog();
    expect(d.textContent).toContain('Bisherige Behandlungen behalten Name und Wartezeit.');
    await click(button(d, 'Löschen'));
    expect(server.calls()).toContain(`DELETE /api/treatment-products/${MINE.id}`);
    expect(app.text()).not.toContain('Oxalsäure 3,5 %');
  });

  it('without the write right nothing changes; without network the buttons say why', async () => {
    const server = new FakeServer().install();
    seedPage(server);
    server.me = { ...server.me, rights: [RIGHT_READ] };
    let app = await renderApp({ path: '/treatment-products' });
    expect(app.text()).toContain('Oxalsäure 3,5 %');
    expect(queryButton(app.container, 'Mittel anlegen')).toBeUndefined();
    expect(controls(app.container).filter((n) => /bearbeiten|löschen/.test(n))).toEqual([]);

    server.me = { ...server.me, rights: [RIGHT_READ, 'imkerei.staende.schreiben'] };
    server.treatmentProducts = [];
    app = await renderApp({ path: '/treatment-products' });
    expect(app.text()).toContain('Noch keine eigenen Mittel – die eingebauten stehen immer zur Wahl.');
    server.treatmentProducts = [{ ...MINE }];
    app = await renderApp({ path: '/treatment-products' });
    setOnline(false);
    await flush();
    const del = button(app.container, 'Oxalsäure 3,5 % löschen');
    expect(del).toHaveProperty('disabled', true);
    expect(reason(del)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
  });

  it('every change reaches the list of the treatment dialog', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { app, d } = await newTreatment(server);
    expect(groups(field<HTMLSelectElement>(d, 'Mittel')).Eigene).toEqual(['Oxalsäure 3,5 %']);
    await click(button(d, 'Abbrechen'));
    await app.go('/treatment-products');
    await click(button(app.container, 'Mittel anlegen'));
    await type(field(dialog(), 'Name'), 'Neues Mittel');
    await submit(dialog(), 'Speichern');
    await app.go('/hives/h1');
    await click(button(app.container, 'Aktion erfassen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'TREATMENT');
    await flush();
    expect(groups(field<HTMLSelectElement>(dialog(), 'Mittel')).Eigene).toEqual(['Neues Mittel', 'Oxalsäure 3,5 %']);
  });
});
