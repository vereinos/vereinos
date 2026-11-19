import { describe, expect, it } from 'vitest';
import { apiary, box, EMPTY_OBSERVATIONS, FakeServer, FRAME_SIZES, action, feedType, hive, inspection } from './test/fake-server';
import { button, click, controls, field, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { RIGHT_READ } from './types';

const DN = FRAME_SIZES[0]!.id;
const DN_FLAT = FRAME_SIZES[1]!.id;

/** The open <dialog>; a closed one is not there for a person. */
function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function fieldsets(root: ParentNode) {
  return [...root.querySelectorAll('fieldset')];
}

function options(select: HTMLSelectElement) {
  return [...select.options].map((o) => o.value);
}

/** The text a control points at with aria-describedby. */
function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? document.getElementById(id)?.textContent : undefined;
}

describe('box configurator', () => {
  function seed(server: FakeServer) {
    server.apiaries = [apiary()];
    server.hives = [
      hive({
        boxes: [
          box({ id: 'b1', position: 0, color: '#c80', variant: 'DEUTSCH_NORMAL', frameSizeId: DN, frameSize: FRAME_SIZES[0] }),
          box({
            id: 'b2',
            position: 1,
            type: 'HONEY',
            color: '#0a0',
            variant: 'DEUTSCH_NORMAL_FLAT',
            frameSizeId: DN_FLAT,
            hasExcluder: true,
            frameCount: 9,
          }),
        ],
      }),
    ];
  }

  it('adds, moves and saves the whole list with positions 0…n−1 and the old colours', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('2 Zargen, 19 Rähmchen');
    // The stack reads from the top.
    const stack = app.container.querySelector('ol[aria-label="Zargen von oben nach unten"]')!;
    expect([...stack.querySelectorAll('li')].map((l) => l.textContent)).toEqual([
      'HonigraumDeutsch Normalmaß flach9 von 10 RähmchenAbsperrgitter darüber',
      'BrutzargeDeutsch Normalmaß10 von 10 Rähmchen',
    ]);
    await click(button(app.container, 'Zargen bearbeiten'));
    expect(app.path()).toBe('/hives/h1/boxes');
    expect(fieldsets(app.container).map((f) => f.querySelector('legend')?.textContent)).toEqual([
      'Zarge 2 (oben)',
      'Zarge 1 (unten)',
    ]);

    await click(button(app.container, 'Zarge hinzufügen'));
    let sets = fieldsets(app.container);
    expect(sets).toHaveLength(3);
    // The new box on top takes variant and frame size of the top one.
    expect(field<HTMLSelectElement>(sets[0]!, 'Variante').value).toBe('DEUTSCH_NORMAL_FLAT');
    expect(field<HTMLSelectElement>(sets[0]!, 'Rähmchenmaß').value).toBe(DN_FLAT);
    expect(field<HTMLSelectElement>(sets[0]!, 'Art').value).toBe('HONEY');
    expect(button(sets[0]!, 'Nach oben')).toHaveProperty('disabled', true);
    await type(field<HTMLSelectElement>(sets[0]!, 'Art'), 'FEEDER');
    await type(field(sets[0]!, 'Rähmchen'), '6');
    await click(button(sets[0]!, 'Nach unten'));
    sets = fieldsets(app.container);
    expect(field<HTMLSelectElement>(sets[1]!, 'Art').value).toBe('FEEDER');
    // The focus stays on the box that moved, and its new place is announced.
    expect(document.activeElement).toBe(button(sets[1]!, 'Nach unten'));
    expect(app.container.querySelector('[role="status"]')?.textContent).toBe('Zarge verschoben, jetzt Zarge 2.');
    await click(button(sets[1]!, 'Nach unten'));
    sets = fieldsets(app.container);
    // At the edge the pressed button is off: the focus goes to the other one.
    expect(field<HTMLSelectElement>(sets[2]!, 'Art').value).toBe('FEEDER');
    expect(document.activeElement).toBe(button(sets[2]!, 'Nach oben'));
    expect(app.container.querySelector('[role="status"]')?.textContent).toBe('Zarge verschoben, jetzt Zarge 1 (unten).');
    await click(button(sets[2]!, 'Nach oben'));
    sets = fieldsets(app.container);
    expect(field<HTMLSelectElement>(sets[1]!, 'Art').value).toBe('FEEDER');
    await submit(app.container, 'Speichern');

    expect(server.lastBody('PUT', '/api/hives/h1/boxes')).toEqual({
      boxes: [
        {
          id: 'b1',
          position: 0,
          frameCount: 10,
          maxFrameCount: 10,
          hasExcluder: false,
          type: 'BROOD',
          variant: 'DEUTSCH_NORMAL',
          frameSizeId: DN,
          color: '#c80',
          winterized: false,
        },
        {
          position: 1,
          frameCount: 6,
          maxFrameCount: 10,
          hasExcluder: false,
          type: 'FEEDER',
          variant: 'DEUTSCH_NORMAL_FLAT',
          frameSizeId: DN_FLAT,
          winterized: false,
        },
        {
          id: 'b2',
          position: 2,
          frameCount: 9,
          maxFrameCount: 10,
          hasExcluder: true,
          type: 'HONEY',
          variant: 'DEUTSCH_NORMAL_FLAT',
          frameSizeId: DN_FLAT,
          color: '#0a0',
          winterized: false,
        },
      ],
    });
    expect(app.path()).toBe('/hives/h1');
    expect(app.text()).toContain('3 Zargen, 25 Rähmchen');
    expect(app.text()).toContain('Futterzarge');
    // The log of the boxes: the list of actions loaded again after the PUT.
    const calls = server.calls();
    expect(calls.lastIndexOf('GET /api/actions?hiveId=h1')).toBeGreaterThan(calls.indexOf('PUT /api/hives/h1/boxes'));
    expect(app.text()).toContain('Zargen geändert');
    expect(app.text()).toContain('Jetzt 3 Zargen, 25 Rähmchen');
    expect(app.text()).not.toContain('Box configuration updated');
  });

  it('offers above the bottom box only variants of its system', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/boxes' });
    const [top, bottom] = fieldsets(app.container);
    expect(options(field<HTMLSelectElement>(bottom!, 'Variante'))).toHaveLength(20);
    expect(options(field<HTMLSelectElement>(top!, 'Variante'))).toEqual([
      '',
      'DEUTSCH_NORMAL',
      'DEUTSCH_NORMAL_1_5',
      'DEUTSCH_NORMAL_FLAT',
      'DEUTSCH_NORMAL_HALF',
      'CUSTOM',
    ]);
    // Another system at the bottom: the options above follow, the old value shows its error.
    await type(field<HTMLSelectElement>(bottom!, 'Variante'), 'ZANDER');
    expect(field<HTMLSelectElement>(bottom!, 'Rähmchenmaß').value).toBe(FRAME_SIZES[2]!.id);
    expect(options(field<HTMLSelectElement>(top!, 'Variante'))).not.toContain('DEUTSCH_NORMAL');
    expect(options(field<HTMLSelectElement>(top!, 'Variante'))).toContain('ZANDER_FLAT');
    await submit(app.container, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(top!.textContent).toContain('Diese Variante passt nicht zur untersten Zarge.');
    await type(field<HTMLSelectElement>(top!, 'Variante'), 'ZANDER_FLAT');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('PUT', '/api/hives/h1/boxes').boxes).toMatchObject([{ variant: 'ZANDER' }, { variant: 'ZANDER_FLAT' }]);
  });

  it('a hive without boxes starts with Deutsch Normalmaß', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('Noch keine Zargen');
    await click(button(app.container, 'Zargen einrichten'));
    expect(app.text()).toContain('Noch keine Zargen');
    await click(button(app.container, 'Zarge hinzufügen'));
    const [only] = fieldsets(app.container);
    expect(only!.querySelector('legend')?.textContent).toBe('Zarge 1');
    expect(field<HTMLSelectElement>(only!, 'Variante').value).toBe('DEUTSCH_NORMAL');
    expect(field<HTMLSelectElement>(only!, 'Rähmchenmaß').value).toBe(DN);
    expect(field<HTMLSelectElement>(only!, 'Art').value).toBe('BROOD');
    expect(field(only!, 'Rähmchen').value).toBe('10');
  });

  it('at 20 boxes adding is off and says why', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive({ boxes: Array.from({ length: 19 }, (_, i) => box({ id: `b${i}`, position: i })) })];
    const app = await renderApp({ path: '/hives/h1/boxes' });
    expect(button(app.container, 'Zarge hinzufügen')).toHaveProperty('disabled', false);
    await click(button(app.container, 'Zarge hinzufügen'));
    expect(fieldsets(app.container)).toHaveLength(20);
    const add = button(app.container, 'Zarge hinzufügen');
    expect(add).toHaveProperty('disabled', true);
    expect(reason(add)).toBe('Ein Volk hat höchstens 20 Zargen.');
    await click(button(fieldsets(app.container)[0]!, 'Entfernen'));
    expect(button(app.container, 'Zarge hinzufügen')).toHaveProperty('disabled', false);
  });

  it('cancel discards and goes back', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/boxes' });
    await click(button(fieldsets(app.container)[0]!, 'Entfernen'));
    await click(button(app.container, 'Abbrechen'));
    expect(app.path()).toBe('/hives/h1');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('2 Zargen, 19 Rähmchen');
  });
});

describe('actions of a hive', () => {
  function seed(server: FakeServer, actions = server.actions) {
    server.apiaries = [apiary()];
    server.hives = [hive({ boxes: [box()] })];
    server.feedTypes = [feedType(), feedType({ id: '99999999-2222-4333-8444-555555555555', label: 'Altes Futter', archived: true })];
    server.actions = actions;
  }

  async function create(kind: string) {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('Für dieses Volk gibt es noch keine Aktionen.');
    await click(button(app.container, 'Aktion erfassen'));
    const d = dialog();
    expect(d.textContent).toContain('Aktion erfassen');
    expect(document.activeElement).toBe(field(d, 'Art'));
    await type(field<HTMLSelectElement>(d, 'Art'), kind);
    await type(field(d, 'Datum'), '2026-10-28');
    await type(field(d, 'Uhrzeit'), '');
    return { server, app, d };
  }

  const CASES: {
    kind: string;
    fill: (d: HTMLElement) => Promise<void>;
    details: Record<string, unknown>;
    notes?: string;
    shows: string;
    edit: (d: HTMLElement) => Promise<void>;
    edited: Record<string, unknown>;
  }[] = [
    {
      kind: 'FEEDING',
      fill: async (d) => {
        await type(field<HTMLSelectElement>(d, 'Futterart'), 'SYRUP_3_2');
        await type(field(d, 'Menge'), '2,5');
        await type(field<HTMLSelectElement>(d, 'Einheit'), 'l');
        await type(field<HTMLTextAreaElement>(d, 'Notizen (optional)'), 'für den Winter');
      },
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
      notes: 'für den Winter',
      shows: '2,5 L Sirup 3:2',
      edit: async (d) => {
        expect(field(d, 'Menge').value).toBe('2,5');
        expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('l');
        await type(field(d, 'Menge'), '3');
      },
      edited: { amount: 3, unit: 'l', enteredAmount: 3, enteredUnit: 'l', feedTypeId: 'SYRUP_3_2' },
    },
    {
      kind: 'FRAME',
      fill: async (d) => {
        expect(d.textContent).toContain('Wird die Aktion einzeln erfasst, bleiben die Zargen unverändert.');
        expect(field<HTMLSelectElement>(d, 'Rähmchen').value).toBe('ADDED');
        await type(field(d, 'Anzahl'), '2');
      },
      details: { type: 'FRAME', quantity: 2 },
      shows: '+2 Rähmchen',
      edit: async (d) => {
        expect(field(d, 'Anzahl').value).toBe('2');
        // No minus needed: the number pad of an iPhone has none.
        expect(field(d, 'Anzahl').getAttribute('inputmode')).toBe('numeric');
        await type(field<HTMLSelectElement>(d, 'Rähmchen'), 'REMOVED');
        await type(field(d, 'Anzahl'), '1');
      },
      edited: { type: 'FRAME', quantity: -1 },
    },
    {
      kind: 'MAINTENANCE',
      fill: async (d) => {
        await type(field<HTMLSelectElement>(d, 'Bauteil'), 'BOTTOM_BOARD');
        await type(field<HTMLSelectElement>(d, 'Was wurde gemacht'), 'CLEANED');
      },
      details: { type: 'MAINTENANCE', component: 'BOTTOM_BOARD', status: 'CLEANED' },
      shows: 'Beutenboden: Gereinigt',
      edit: async (d) => {
        await type(field<HTMLSelectElement>(d, 'Was wurde gemacht'), 'REPLACED');
      },
      edited: { type: 'MAINTENANCE', component: 'BOTTOM_BOARD', status: 'REPLACED' },
    },
    {
      kind: 'NOTE',
      fill: async (d) => {
        await type(field<HTMLTextAreaElement>(d, 'Notiz'), 'Varroa-Windel eingeschoben');
      },
      details: { type: 'NOTE', content: 'Varroa-Windel eingeschoben' },
      shows: 'Varroa-Windel eingeschoben',
      edit: async (d) => {
        expect(field<HTMLTextAreaElement>(d, 'Notiz').value).toBe('Varroa-Windel eingeschoben');
        await type(field<HTMLTextAreaElement>(d, 'Notiz'), 'Windel gezogen');
      },
      edited: { type: 'NOTE', content: 'Windel gezogen' },
    },
    {
      kind: 'STATUS_CHANGE',
      fill: async (d) => {
        expect(options(field<HTMLSelectElement>(d, 'Neuer Status'))).not.toContain('ARCHIVED');
        await type(field<HTMLSelectElement>(d, 'Neuer Status'), 'DEAD');
      },
      details: { type: 'STATUS_CHANGE', toStatus: 'DEAD' },
      shows: 'Aktiv → Tot',
      edit: async (d) => {
        await type(field<HTMLSelectElement>(d, 'Neuer Status'), 'SOLD');
      },
      edited: { type: 'STATUS_CHANGE', toStatus: 'SOLD' },
    },
  ];

  for (const c of CASES) {
    it(`${c.kind}: creates, edits and deletes with the expected bodies`, async () => {
      const { server, app, d } = await create(c.kind);
      await c.fill(d);
      await submit(d, 'Speichern');
      const body = server.lastBody('POST', '/api/actions');
      expect(body).toEqual({
        type: c.kind,
        ...(c.notes ? { notes: c.notes } : {}),
        details: c.details,
        hiveId: 'h1',
        date: new Date('2026-10-28T12:00:00').toISOString(),
        clientId: expect.stringMatching(/^[0-9a-f-]{36}$/),
      });
      expect(document.querySelector('dialog[open]')).toBeNull();
      expect(app.text()).toContain(c.shows);
      expect(app.text()).toContain('von Anna Imkerin');

      const edit = controls(app.container).find((n) => n.endsWith('bearbeiten') && n !== 'Zargen bearbeiten')!;
      await click(button(app.container, edit));
      expect(dialog().textContent).toContain('Aktion bearbeiten');
      // The kind does not change when editing.
      expect([...dialog().querySelectorAll('label')].map((l) => l.textContent)).not.toContain('Art');
      await c.edit(dialog());
      await submit(dialog(), 'Speichern');
      const put = server.sent.find((s) => s.method === 'PUT')!;
      expect(put.path).toMatch(/^\/api\/actions\/x\d+$/);
      expect(put.body).toMatchObject({ type: c.kind, details: c.edited });
      expect(put.body).toHaveProperty('date');
      expect(put.body?.details).not.toHaveProperty('density');
      expect(put.body?.details).not.toHaveProperty('sugarContent');
      expect(put.body?.details).not.toHaveProperty('fromStatus');

      const del = controls(app.container).find((n) => n.endsWith('löschen'))!;
      await click(button(app.container, del));
      expect(document.activeElement?.textContent).toBe('Abbrechen');
      await click(button(dialog(), 'Löschen'));
      expect(server.calls()).toContain(`DELETE ${put.path}`);
      expect(app.text()).toContain('Für dieses Volk gibt es noch keine Aktionen.');
    });
  }

  it('a feeding of an own feed type sends feedTypeId, never density or sugar content', async () => {
    const { server, d } = await create('FEEDING');
    const feed = field<HTMLSelectElement>(d, 'Futterart');
    expect(options(feed)).toContain(feedType().id);
    // Archived feed types are not offered.
    expect(options(feed)).not.toContain('99999999-2222-4333-8444-555555555555');
    await type(feed, feedType().id);
    expect(field<HTMLSelectElement>(d, 'Einheit').value).toBe('kg');
    await type(field<HTMLSelectElement>(d, 'Einheit'), 'ml');
    await type(field(d, 'Menge'), '750');
    await type(field(d, 'Konzentration (optional)'), '3:2');
    await submit(d, 'Speichern');
    const body = server.lastBody('POST', '/api/actions');
    expect(body.details).toEqual({
      type: 'FEEDING',
      feedType: 'Mein Sirup',
      feedTypeId: feedType().id,
      amount: 750,
      unit: 'ml',
      enteredAmount: 750,
      enteredUnit: 'ml',
      concentration: '3:2',
    });
    expect(server.calls()).toContain('GET /api/users/feed-types?apiaryId=a1');
  });

  it('without the feed types of the apiary the choice says so, the standard ones stay', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['GET /api/users/feed-types'] = 500;
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Aktion erfassen'));
    const feed = field<HTMLSelectElement>(dialog(), 'Futterart');
    expect(reason(feed)).toBe(
      'Die Futterarten des Stands konnten nicht geladen werden. Die Standard-Futterarten stehen zur Wahl.',
    );
    expect(options(feed)).toContain('SYRUP_1_1');
    expect(options(feed)).not.toContain(feedType().id);
  });

  it('a frame action removes frames by choice, not by a minus sign', async () => {
    const { server, d } = await create('FRAME');
    await type(field<HTMLSelectElement>(d, 'Rähmchen'), 'REMOVED');
    await type(field(d, 'Anzahl'), '-1');
    await submit(d, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(d.textContent).toContain('Bitte eine ganze Zahl von 1 bis 1000 angeben, z. B. 2.');
    await type(field(d, 'Anzahl'), '3');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toEqual({ type: 'FRAME', quantity: -3 });
  });

  it('"Andere" sends the free name without feedTypeId, weighed only', async () => {
    const { server, d } = await create('FEEDING');
    await type(field<HTMLSelectElement>(d, 'Futterart'), '__OTHER__');
    expect(options(field<HTMLSelectElement>(d, 'Einheit'))).toEqual(['g', 'kg']);
    await submit(d, 'Speichern');
    expect(server.sent).toEqual([]);
    expect(d.textContent).toContain('Bitte ausfüllen.');
    expect(d.textContent).toContain('Bitte eine Menge größer als 0 angeben');
    await type(field(d, 'Futtername'), 'Zuckerwasser vom Nachbarn');
    await type(field(d, 'Menge'), '1');
    await submit(d, 'Speichern');
    expect(server.lastBody('POST', '/api/actions').details).toEqual({
      type: 'FEEDING',
      feedType: 'Zuckerwasser vom Nachbarn',
      amount: 1,
      unit: 'kg',
      enteredAmount: 1,
      enteredUnit: 'kg',
    });
  });

  it('a status change loads the hive again, the server sets the status', async () => {
    const { server, app, d } = await create('STATUS_CHANGE');
    await type(field<HTMLSelectElement>(d, 'Neuer Status'), 'DEAD');
    await submit(d, 'Speichern');
    const calls = server.calls();
    expect(calls.lastIndexOf('GET /api/hives/h1')).toBeGreaterThan(calls.indexOf('POST /api/actions'));
    expect(app.container.querySelector('header')?.textContent).toContain('Tot');
  });

  it('the box log only shows, a split only changes; treatments change; inspections link', async () => {
    const server = new FakeServer().install();
    seed(server, [
      action({ id: 'x1', type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml' } }),
      action({ id: 'x2', type: 'SPLIT', details: { type: 'SPLIT', splitId: 's', role: 'SOURCE', framesMoved: 2, queenDisposition: 'STAYED_WITH_SOURCE' } }),
      action({ id: 'x3', type: 'BOX_CONFIGURATION', notes: 'Box configuration updated', details: { type: 'BOX_CONFIGURATION', totalBoxes: 1, totalFrames: 10 }, createdByUserName: null }),
      action({ id: 'x4', type: 'NOTE', notes: 'Weisel gesehen', inspectionId: 'i1', details: { type: 'NOTE', content: 'Weisel gesehen' } }),
    ]);
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('50 ml Oxalsäure');
    expect(app.text()).toContain('2 Rähmchen umgesetzt');
    expect(app.text()).toContain('Jetzt 1 Zarge, 10 Rähmchen');
    expect(app.text()).not.toContain('Box configuration updated');
    expect(app.text()).toContain('von Bernd Helfer');
    const named = controls(app.container).filter((n) => /bearbeiten|löschen/.test(n) && n !== 'Zargen bearbeiten');
    // The split has a pen but no delete; without the other hive no "Rückgängig".
    expect(named).toEqual([
      'Notiz Weisel gesehen bearbeiten',
      'Notiz Weisel gesehen löschen',
      'Ableger 2 Rähmchen umgesetzt bearbeiten',
      'Behandlung 50 ml Oxalsäure bearbeiten',
      'Behandlung 50 ml Oxalsäure löschen',
    ]);
    expect(controls(app.container).filter((n) => n.startsWith('Rückgängig'))).toEqual([]);
    await click(button(app.container, 'Zur Durchsicht'));
    expect(app.path()).toBe('/inspections/i1');
  });

  it('an action at an inspection: frames change the boxes, the dialog says so', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.inspections = [inspection({ actions: [action({ id: 'x5', type: 'FRAME', inspectionId: 'i1', details: { type: 'FRAME', quantity: 2 } })] })];
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(app.container, 'Rähmchen +2 Rähmchen bearbeiten'));
    expect(dialog().textContent).toContain('An der Durchsicht ändert das die Brutzargen');
    // Its date is that of the inspection.
    expect(dialog().querySelector('input[type="date"]')).toBeNull();
    await click(button(dialog(), 'Abbrechen'));
    await click(button(app.container, 'Rähmchen +2 Rähmchen löschen'));
    expect(dialog().textContent).toContain('Die Rähmchen gehen dabei von den Brutzargen zurück');
  });

  it('a 403 shows the message of the UI, never the server text', async () => {
    const { server, d } = await create('NOTE');
    server.fail['POST /api/actions'] = 403;
    await type(field<HTMLTextAreaElement>(d, 'Notiz'), 'x');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Dafür fehlt dir die Berechtigung.');
    expect(document.body.textContent).not.toContain('server text');
  });

  it('Escape closes the dialog', async () => {
    const { d } = await create('NOTE');
    d.dispatchEvent(new Event('cancel', { cancelable: true }));
    await click(document.body);
    expect(document.querySelector('dialog[open]')).toBeNull();
  });
});

describe('actions of an inspection', () => {
  function seed(server: FakeServer) {
    server.apiaries = [apiary()];
    server.hives = [hive({ boxes: [box({ frameCount: 6 })] })];
  }

  it('creating with two actions sends them with the POST', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create' });
    expect(app.text()).toContain('Noch keine Aktionen an dieser Durchsicht.');
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Futterart'), 'SYRUP_1_1');
    await type(field(dialog(), 'Menge'), '2');
    await type(field<HTMLSelectElement>(dialog(), 'Einheit'), 'l');
    await submit(dialog(), 'Übernehmen');
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'FRAME');
    expect(dialog().textContent).toContain('An der Durchsicht ändert das die Brutzargen');
    await type(field(dialog(), 'Anzahl'), '2');
    await submit(dialog(), 'Übernehmen');
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('2 L Sirup 1:1');
    expect(app.text()).toContain('+2 Rähmchen');
    await submit(app.container, 'Speichern');
    const created = String(server.lastBody('POST', '/api/inspections').id);
    expect(server.lastBody('POST', '/api/inspections').actions).toEqual([
      {
        type: 'FEEDING',
        details: {
          type: 'FEEDING',
          feedType: 'Syrup 1:1',
          feedTypeId: 'SYRUP_1_1',
          concentration: '1:1',
          amount: 2,
          unit: 'l',
          enteredAmount: 2,
          enteredUnit: 'l',
        },
      },
      { type: 'FRAME', details: { type: 'FRAME', quantity: 2 } },
    ]);
    // The brood box shows +2, deleting with the box ticked takes them back.
    await click(button(app.container, 'Volk 1'));
    expect(app.text()).toContain('8 von 10 Rähmchen');
    await click(button(app.container, 'Durchsicht erfassen'));
    await click(button(app.container, 'Abbrechen'));
    await click(app.container.querySelector(`a[href="/inspections/${created}"]`));
    await click(button(app.container, 'Löschen'));
    const revert = field(dialog(), 'Rähmchen von den Zargen zurücknehmen');
    expect(revert.checked).toBe(false);
    await click(revert);
    await click(button(dialog(), 'Löschen'));
    expect(server.calls().some((c) => c.startsWith(`DELETE /api/inspections/${created}?revertFrames=true&`))).toBe(true);
    expect(app.path()).toBe('/hives/h1');
    expect(app.text()).toContain('6 von 10 Rähmchen');
  });

  function withActions(server: FakeServer) {
    seed(server);
    server.inspections = [
      inspection({
        notes: 'alt',
        observations: { ...EMPTY_OBSERVATIONS, strength: 10 },
        actions: [
          action({
            id: 'x1',
            inspectionId: 'i1',
            type: 'FEEDING',
            notes: 'Winterfutter',
            details: {
              type: 'FEEDING',
              feedType: 'Syrup 3:2',
              feedTypeId: 'SYRUP_3_2',
              amount: 750,
              unit: 'ml',
              concentration: '3:2',
              enteredAmount: 0.75,
              enteredUnit: 'l',
              amountG: 982.5,
              density: 1.31,
              sugarContent: 61.5,
              sugarG: 604.24,
            },
          }),
          action({ id: 'x2', inspectionId: 'i1', type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', fromStatus: 'ACTIVE', toStatus: 'INACTIVE' } }),
          action({
            id: 'x3',
            inspectionId: 'i1',
            type: 'TREATMENT',
            details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml', withdrawalPeriodDays: 0 },
          }),
        ],
      }),
    ];
  }

  it('editing without touching the actions sends no key actions', async () => {
    const server = new FakeServer().install();
    withActions(server);
    const app = await renderApp({ path: '/inspections/i1/edit' });
    expect(app.text()).toContain('0,75 L Sirup 3:2');
    // A treatment changes here too.
    expect(controls(app.container).filter((n) => n.startsWith('Behandlung'))).toEqual([
      'Behandlung 50 ml Oxalsäure bearbeiten',
      'Behandlung 50 ml Oxalsäure löschen',
    ]);
    await type(field<HTMLTextAreaElement>(app.container, 'Notizen'), 'neu');
    await submit(app.container, 'Speichern');
    const body = server.lastBody('PATCH', '/api/inspections/i1');
    expect(body).not.toHaveProperty('actions');
    expect(body).toMatchObject({ notes: 'neu' });
  });

  it('a new note sends the old actions as toActionInput has them, plus the new one', async () => {
    const server = new FakeServer().install();
    withActions(server);
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await click(button(app.container, 'Aktion hinzufügen'));
    await type(field<HTMLSelectElement>(dialog(), 'Art'), 'NOTE');
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz'), 'Nachgetragen');
    await submit(dialog(), 'Übernehmen');
    await submit(app.container, 'Speichern');
    expect(server.lastBody('PATCH', '/api/inspections/i1').actions).toEqual([
      {
        type: 'FEEDING',
        notes: 'Winterfutter',
        details: {
          type: 'FEEDING',
          feedType: 'Syrup 3:2',
          feedTypeId: 'SYRUP_3_2',
          amount: 0.75,
          unit: 'l',
          concentration: '3:2',
          enteredAmount: 0.75,
          enteredUnit: 'l',
        },
      },
      { type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', toStatus: 'INACTIVE' } },
      { type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml' } },
      { type: 'NOTE', details: { type: 'NOTE', content: 'Nachgetragen' } },
    ]);
  });

  it('removing an action sends the rest; editing one keeps its place', async () => {
    const server = new FakeServer().install();
    withActions(server);
    const app = await renderApp({ path: '/inspections/i1/edit' });
    await click(button(app.container, 'Statuswechsel Inaktiv bearbeiten'));
    await type(field<HTMLSelectElement>(dialog(), 'Neuer Status'), 'DEAD');
    await submit(dialog(), 'Übernehmen');
    await click(button(app.container, 'Fütterung 0,75 L Sirup 3:2 löschen'));
    await submit(app.container, 'Speichern');
    expect(server.lastBody('PATCH', '/api/inspections/i1').actions).toEqual([
      { type: 'STATUS_CHANGE', details: { type: 'STATUS_CHANGE', toStatus: 'DEAD' } },
      { type: 'TREATMENT', details: { type: 'TREATMENT', product: 'Oxalsäure', quantity: 50, unit: 'ml' } },
    ]);
  });

  it('without FRAME actions the delete dialog has no box to tick', async () => {
    const server = new FakeServer().install();
    withActions(server);
    const app = await renderApp({ path: '/inspections/i1' });
    await click(button(app.container, 'Löschen'));
    expect(dialog().querySelector('input[type="checkbox"]')).toBeNull();
  });
});

describe('rights', () => {
  function seed(server: FakeServer, role: 'OWNER' | 'EDITOR' | 'VIEWER') {
    server.apiaries = [apiary({ role, isShared: role !== 'OWNER' })];
    server.hives = [hive({ boxes: [box()] })];
    server.actions = [action({ type: 'NOTE', notes: 'n', details: { type: 'NOTE', content: 'n' } })];
  }
  const BOX_OR_ACTION = /Zargen|Aktion|bearbeiten|löschen/;

  for (const [name, setup] of [
    ['as VIEWER', (s: FakeServer) => seed(s, 'VIEWER')],
    [
      'without the write right',
      (s: FakeServer) => {
        seed(s, 'OWNER');
        s.me = { ...s.me, rights: [RIGHT_READ] };
      },
    ],
  ] as const) {
    it(`${name}: no buttons for boxes and actions, the configurator refuses`, async () => {
      const server = new FakeServer().install();
      setup(server);
      let app = await renderApp({ path: '/hives/h1' });
      expect(app.text()).toContain('10 von 10 Rähmchen');
      expect(app.text()).toContain('n');
      expect(controls(app.container).filter((n) => BOX_OR_ACTION.test(n))).toEqual([]);
      app = await renderApp({ path: '/hives/h1/boxes' });
      expect(app.text()).toContain('Keine Berechtigung');
      expect(app.container.querySelector('form')).toBeNull();
    });
  }

  it('the feed types of the keeper are not asked for without editing', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    await renderApp({ path: '/hives/h1' });
    expect(server.calls().filter((c) => c.includes('feed-types'))).toEqual([]);
  });

  it('archived hives have no box configurator', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    server.hives[0]!.status = 'ARCHIVED';
    const app = await renderApp({ path: '/hives/h1/boxes' });
    expect(app.text()).toContain('Keine Berechtigung');
  });

  it('without network deleting is off and says why, a new action saves into the queue', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await click(document.body);
    const del = button(app.container, 'Notiz n löschen');
    expect(del).toHaveProperty('disabled', true);
    expect(reason(del)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    // A new action waits in the offline queue instead (imkerei-offline-aktionen).
    await click(button(app.container, 'Aktion erfassen'));
    const save = [...dialog().querySelectorAll('button')].find((b) => b.textContent === 'Speichern – wird übertragen, sobald Netz da ist')!;
    expect(save.disabled).toBe(false);
    await click(button(dialog(), 'Abbrechen'));

    await click(button(app.container, 'Zargen bearbeiten'));
    const store = [...app.container.querySelectorAll('button[type="submit"]')].find((b) => b.textContent === 'Speichern')!;
    expect(store).toHaveProperty('disabled', true);
    expect(reason(store)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    expect(queryButton(app.container, 'Zarge hinzufügen')).toHaveProperty('disabled', false);
  });

  it('without network archiving a hive says why at the button; deleting an inspection goes into the queue (2g-ii-c-ii-b-iii)', async () => {
    const server = new FakeServer().install();
    seed(server, 'OWNER');
    server.inspections = [inspection()];
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await click(document.body);
    const archive = button(app.container, 'Archivieren');
    expect(archive).toHaveProperty('disabled', true);
    expect(reason(archive)).toBe('Ohne Netz geht Speichern und Löschen nicht.');
    const ins = await renderApp({ path: '/inspections/i1' });
    const del = [...ins.container.querySelectorAll('header button')].find((b) => b.textContent === 'Löschen')!;
    expect(del).toHaveProperty('disabled', false);
  });
});
