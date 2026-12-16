import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { apiary, FakeServer, hive, inspection, UUID_V4 } from './test/fake-server';
import { listCommands } from './lib/queue';
import { button, click, controls, field, flush, queryButton, renderApp, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, QuickCheck, RoundHive } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 2 November 2026, 10:00 local. */
const NOW = new Date('2026-11-02T09:00:00.000Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

function roundHive(over: Partial<RoundHive> & Pick<RoundHive, 'id' | 'name'>): RoundHive {
  return {
    status: 'ok',
    alerts: [],
    last: null,
    lastFeeding: null,
    lastTreatment: null,
    openInspectionId: null,
    doneInspectionId: null,
    ...over,
  };
}

function seed(server: FakeServer, hives: RoundHive[], role: ApiaryRole = 'OWNER') {
  server.apiaries = [apiary({ role })];
  server.hives = hives.map((h) => hive({ id: h.id, name: h.name }));
  server.rounds = { a1: { apiary: { id: 'a1', name: 'Garten am Bach' }, hives } };
}

/** Without IndexedDB the app works as before the offline queue (2g-i). */
function withoutIndexedDB() {
  vi.stubGlobal('indexedDB', undefined);
}

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** A tile of the round by its label; its text is label and state. */
function tile(root: ParentNode, label: string): HTMLButtonElement {
  const b = [...root.querySelectorAll<HTMLButtonElement>('button[aria-pressed]')].find(
    (e) => e.querySelector('span')?.textContent === label,
  );
  if (!b) throw new Error(`no tile "${label}"`);
  return b;
}

/** The value a frame stepper shows. */
function stepper(root: ParentNode, label: string): string {
  const g = root.querySelector(`[role="group"][aria-label="${label}"]`);
  if (!g) throw new Error(`no stepper "${label}"`);
  return g.querySelector('output')?.textContent ?? '';
}

const LAST = {
  date: '2026-10-20T10:00:00.000Z',
  queenSeen: true,
  eggs: true,
  queenCells: false,
  temperament: 'defensive' as const,
  broodFrames: 6,
  storesFrames: 3,
};

/** Flushes until check holds; IndexedDB takes a few rounds. */
async function until(check: () => boolean | Promise<boolean>, rounds = 60) {
  for (let i = 0; i < rounds; i++) {
    if (await check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

describe('round', () => {
  it('prefills frames and temperament from the last inspection, never the sightings', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', last: LAST }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.text()).toContain('Runde: Garten am Bach');
    expect(app.text()).toContain('Volk 1 von 2 · 0 erledigt');
    expect(app.text()).toContain('Vorbelegt aus der Durchsicht vom 20.10.2026');
    expect(stepper(app.container, 'Bruträhmchen')).toBe('6');
    expect(stepper(app.container, 'Futterrähmchen')).toBe('3');
    expect(tile(app.container, 'Sanft').textContent).toBe('SanftNein');
    expect(tile(app.container, 'Königin gesehen').textContent).toBe('Königin gesehenNein');
    expect(tile(app.container, 'Stifte').textContent).toBe('StifteOffen');
    expect(tile(app.container, 'Schwarmzellen').textContent).toBe('SchwarmzellenOffen');
    // The next hive without a last inspection starts empty and gentle, with the focus on its name.
    await click(button(app.container, 'Nächstes Volk'));
    expect(app.text()).not.toContain('Vorbelegt');
    expect(stepper(app.container, 'Bruträhmchen')).toBe('0');
    expect(tile(app.container, 'Sanft').textContent).toBe('SanftJa');
    expect(document.activeElement?.textContent).toBe('Volk 2');
  });

  it('completes an open inspection with a PATCH and never POSTs', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', last: LAST, openInspectionId: 'i1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    server.inspections = [inspection({ id: 'i1', date: '2026-11-02T16:00:00.000Z', status: 'SCHEDULED', isAllDay: false })];
    const app = await renderApp({ path: '/apiaries/a1/round' });
    // Status ok: planned later today, not due yet.
    expect(app.text()).not.toContain('Fällig');
    await click(tile(app.container, 'Königin gesehen'));
    await click(tile(app.container, 'Stifte'));
    await click(tile(app.container, 'Schwarmzellen'));
    await click(tile(app.container, 'Schwarmzellen'));
    await click(tile(app.container, 'Sanft'));
    await click(button(app.container, 'Bruträhmchen: eins mehr'));
    await click(button(app.container, 'Futterrähmchen: eins weniger'));
    await click(button(app.container, 'Speichern und weiter'));
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['PATCH /api/inspections/i1']);
    expect(server.lastBody('PATCH', '/api/inspections/i1')).toEqual({
      date: NOW.toISOString(),
      isAllDay: false,
      status: 'COMPLETED',
      ifOpen: true,
      observations: {
        queenSeen: true,
        eggsFrames: 1,
        swarmCells: false,
        queenCells: 0,
        cappedBroodFrames: 7,
        honeyFrames: 2,
        additionalObservations: ['calm'],
      },
    });
    expect(app.text()).toContain('Volk 1 gespeichert.');
    expect(app.text()).toContain('Volk 2 von 2 · 1 erledigt');
    expect(document.activeElement?.textContent).toBe('Volk 2');

    // Saving the same hive again changes the round's own inspection: no precondition.
    await click(button(app.container, 'Voriges Volk'));
    await click(tile(app.container, 'Königin gesehen'));
    await click(button(app.container, 'Speichern und weiter'));
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['PATCH /api/inspections/i1', 'PATCH /api/inspections/i1']);
    expect(server.sent[1]!.body).not.toHaveProperty('ifOpen');
  });

  it('a plan completed elsewhere meanwhile stays as it is: the queued completion is a conflict on /queue', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', openInspectionId: 'i1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    server.inspections = [inspection({ id: 'i1', date: '2026-11-02T16:00:00.000Z', status: 'SCHEDULED', isAllDay: false })];
    const app = await renderApp({ path: '/apiaries/a1/round' });
    setOnline(false);
    await click(button(app.container, 'Speichern und weiter'));
    await until(() => app.text().includes('Ohne Netz gespeichert: Volk 1.'));
    // Someone else completed it with other findings.
    Object.assign(server.inspections[0]!, { status: 'COMPLETED', notes: 'erledigt von Anna' });
    setOnline(true);
    await until(async () => (await listCommands())[0]?.state === 'conflict');
    expect(server.inspections[0]!.notes).toBe('erledigt von Anna');
    app.container.remove();
    const q = await renderApp({ path: '/queue' });
    await until(() => q.text().includes('Die Durchsicht wurde inzwischen erledigt oder abgesagt.'));
    expect(q.text()).toContain('Volk 1');
  });

  it('creates with an id of the client; saving the hive again PATCHes that id', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Speichern und weiter'));
    const body = server.lastBody('POST', '/api/inspections');
    expect(body).toEqual({
      id: expect.stringMatching(UUID_V4),
      hiveId: 'h1',
      date: NOW.toISOString(),
      isAllDay: false,
      status: 'COMPLETED',
      observations: { queenSeen: false, cappedBroodFrames: 0, honeyFrames: 0, additionalObservations: ['calm'] },
    });
    await click(button(app.container, 'Voriges Volk'));
    expect(app.text()).toContain('Erledigt');
    await click(tile(app.container, 'Königin gesehen'));
    await click(button(app.container, 'Speichern und weiter'));
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['POST /api/inspections', `PATCH /api/inspections/${String(body.id)}`]);
    expect(server.inspections).toHaveLength(1);
  });

  it('without IndexedDB tries again with the same id after a lost answer, a new one after 409', async () => {
    withoutIndexedDB();
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    server.fail['POST /api/inspections'] = 0;
    await click(button(app.container, 'Speichern und weiter'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Keine Verbindung – erneut versuchen.');
    vi.setSystemTime(new Date(NOW.getTime() + 60_000));
    await click(button(app.container, 'Speichern und weiter'));
    const ids = server.sent.map((s) => s.body?.id);
    expect(ids[1]).toBe(ids[0]);
    // The command stays as it was, with its time.
    expect(server.sent[1]!.body?.date).toBe(NOW.toISOString());
    server.fail['POST /api/inspections'] = 409;
    await click(button(app.container, 'Speichern und weiter'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Diese Kennung ist schon vergeben – bitte neu erfassen.');
    delete server.fail['POST /api/inspections'];
    await click(button(app.container, 'Speichern und weiter'));
    expect(server.sent[3]!.body?.id).not.toBe(ids[0]);
    expect(app.text()).toContain('Volk 1 gespeichert.');
  });

  it('shows "Fällig" for warn, and a hive done today without saving', async () => {
    const server = new FakeServer().install();
    seed(server, [
      roundHive({ id: 'h1', name: 'Volk 1', status: 'warn', openInspectionId: 'i1' }),
      roundHive({ id: 'h2', name: 'Volk 2', doneInspectionId: 'i9' }),
    ]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.text()).toContain('Fällig');
    await click(button(app.container, 'Nächstes Volk'));
    expect(app.text()).toContain('Heute schon durchgesehen.');
    expect(app.text()).not.toContain('Fällig');
    expect(button(app.container, 'Durchsicht ansehen').getAttribute('href')).toBe('/inspections/i9');
    expect(queryButton(app.container, 'Speichern und weiter')).toBeUndefined();
    expect(app.container.querySelector('button[aria-pressed]')).toBeNull();
    await click(button(app.container, 'Weiter'));
    expect(server.sent).toEqual([]);
    expect(app.text()).toContain('Volk 1 von 2 · 1 erledigt');
  });

  it('starts at the first hive not done today', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', doneInspectionId: 'i9' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.text()).toContain('Volk 2 von 2 · 1 erledigt');
  });

  it('"Jetzt nicht" saves nothing; the end counts what is done', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Speichern und weiter'));
    await click(tile(app.container, 'Königin gesehen'));
    await click(button(app.container, 'Jetzt nicht'));
    expect(server.sent).toHaveLength(1);
    expect(app.text()).toContain('Runde fertig');
    expect(app.text()).toContain('1 von 2 Völkern in 1 Minute.');
    expect(document.activeElement?.textContent).toBe('Runde fertig');
    await click(button(app.container, 'Zurück zum Stand'));
    expect(app.path()).toBe('/apiaries/a1');
  });

  it('"Später" leaves at once without changes and asks with changes', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    let app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Später'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.path()).toBe('/apiaries/a1');

    app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Bruträhmchen: eins mehr'));
    await click(button(app.container, 'Später'));
    expect(dialog().textContent).toContain('Die Änderungen an Volk 1 sind noch nicht gespeichert');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Abbrechen'));
    expect(app.path()).toBe('/apiaries/a1/round');
    expect(stepper(app.container, 'Bruträhmchen')).toBe('1');
    await click(button(app.container, 'Später'));
    await click(button(dialog(), 'Verlassen'));
    expect(app.path()).toBe('/apiaries/a1');
    expect(server.sent).toEqual([]);
  });

  it('asks no more once the hive is saved', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Bruträhmchen: eins mehr'));
    await click(button(app.container, 'Speichern und weiter'));
    await click(button(app.container, 'Voriges Volk'));
    await click(button(app.container, 'Später'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.path()).toBe('/apiaries/a1');
  });

  it('keeps steppers from 0 to 30', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1', last: { ...LAST, broodFrames: 30 } })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(button(app.container, 'Bruträhmchen: eins mehr')).toHaveProperty('disabled', true);
    expect(button(app.container, 'Futterrähmchen: eins weniger')).toHaveProperty('disabled', false);
    for (let i = 0; i < 3; i++) await click(button(app.container, 'Futterrähmchen: eins weniger'));
    expect(stepper(app.container, 'Futterrähmchen')).toBe('0');
    expect(button(app.container, 'Futterrähmchen: eins weniger')).toHaveProperty('disabled', true);
  });

  it('says so without active hives', async () => {
    const server = new FakeServer().install();
    seed(server, []);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.text()).toContain('Keine aktiven Völker an diesem Stand.');
  });

  it('is not for viewers', async () => {
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' })], 'VIEWER');
    const app = await renderApp({ path: '/apiaries/a1/round' });
    expect(app.text()).toContain('Keine Berechtigung');
  });

  it('without IndexedDB cannot save without network and says why', async () => {
    withoutIndexedDB();
    const server = new FakeServer().install();
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    setOnline(false);
    await click(app.container);
    const save = button(app.container, 'Speichern und weiter') as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    expect(document.getElementById(save.getAttribute('aria-describedby')!)?.textContent).toBe('Ohne Netz geht Speichern und Löschen nicht.');
  });
});

describe('"Runde starten" at the apiary', () => {
  it('needs the write right, EDITOR and an active hive; offline only with the queue', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive(), hive({ id: 'h2', name: 'Alt', status: 'ARCHIVED' })];
    let app = await renderApp({ path: '/apiaries/a1' });
    await click(button(app.container, 'Runde starten'));
    expect(app.path()).toBe('/apiaries/a1/round');

    // Offline round and batch inspection go on (offline queue), with the hint instead of a reason.
    app = await renderApp({ path: '/apiaries/a1' });
    setOnline(false);
    await click(app.container);
    expect((button(app.container, 'Runde starten') as HTMLButtonElement).disabled).toBe(false);
    const batch = button(app.container, 'Sammel-Durchsicht') as HTMLButtonElement;
    expect(batch.disabled).toBe(false);
    expect(batch.getAttribute('aria-describedby')).toBeNull();
    expect(app.text()).toContain('Ohne Netz – wird später übertragen.');
    setOnline(true);

    server.hives = [hive({ status: 'DEAD' })];
    app = await renderApp({ path: '/apiaries/a1' });
    expect(controls(app.container)).not.toContain('Runde starten');

    server.hives = [hive()];
    server.apiaries = [apiary({ role: 'VIEWER' })];
    app = await renderApp({ path: '/apiaries/a1' });
    expect(controls(app.container)).not.toContain('Runde starten');
  });
});

describe('quick check', () => {
  async function openInRound(server: FakeServer) {
    seed(server, [roundHive({ id: 'h1', name: 'Volk 1' }), roundHive({ id: 'h2', name: 'Volk 2' })]);
    const app = await renderApp({ path: '/apiaries/a1/round' });
    await click(button(app.container, 'Schnellkontrolle'));
    return app;
  }
  const save = () => [...dialog().querySelectorAll<HTMLButtonElement>('button[type="submit"]')][0]!;

  it('saves only with a tag or a note, with an id, and trims the note', async () => {
    const server = new FakeServer().install();
    const app = await openInRound(server);
    expect(dialog().textContent).toContain('Schnellkontrolle: Volk 1');
    expect(save().disabled).toBe(true);
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz (optional)'), '   ');
    expect(save().disabled).toBe(true);
    await click(button(dialog(), 'Ruhig'));
    expect(button(dialog(), 'Ruhig').getAttribute('aria-pressed')).toBe('true');
    expect(save().disabled).toBe(false);
    await click(button(dialog(), 'Braucht Honigraum'));
    await click(save());
    expect(server.lastBody('POST', '/api/quick-checks')).toEqual({
      id: expect.stringMatching(UUID_V4),
      hiveId: 'h1',
      apiaryId: 'a1',
      date: NOW.toISOString(),
      tags: ['calm', 'needs_super'],
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    // Nothing of the round was saved or changed by it.
    expect(server.sent).toHaveLength(1);
    expect(app.text()).toContain('Volk 1 von 2');

    await click(button(app.container, 'Schnellkontrolle'));
    expect(button(dialog(), 'Ruhig').getAttribute('aria-pressed')).toBe('false');
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz (optional)'), '  Flugloch verengt  ');
    await click(save());
    const body = server.lastBody('POST', '/api/quick-checks');
    expect(body).toMatchObject({ hiveId: 'h1', apiaryId: 'a1', tags: [], note: 'Flugloch verengt' });
    expect(body.id).not.toBe(server.sent[0]!.body?.id);
  });

  it('without IndexedDB cancels with "Abbrechen" and sends the same id again after a lost answer', async () => {
    withoutIndexedDB();
    const server = new FakeServer().install();
    const app = await openInRound(server);
    await click(button(dialog(), 'Gesund'));
    await click(button(dialog(), 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(server.sent).toEqual([]);
    await click(button(app.container, 'Schnellkontrolle'));
    await click(button(dialog(), 'Gesund'));
    server.fail['POST /api/quick-checks'] = 0;
    await click(save());
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Keine Verbindung – erneut versuchen.');
    delete server.fail['POST /api/quick-checks'];
    await click(save());
    expect(server.sent[1]!.body?.id).toBe(server.sent[0]!.body?.id);
    expect(server.quickChecks).toHaveLength(1);
  });

  it('names 403 and 404 in short', async () => {
    const server = new FakeServer().install();
    await openInRound(server);
    await click(button(dialog(), 'Gesund'));
    server.fail['POST /api/quick-checks'] = 403;
    await click(save());
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Keine Berechtigung.');
    server.fail['POST /api/quick-checks'] = 404;
    await click(save());
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Nicht gefunden.');
  });

  const QC: QuickCheck = {
    id: 'q1',
    hiveId: 'h1',
    apiaryId: 'a1',
    date: '2026-11-01T15:30:00.000Z',
    note: 'Wespen am Flugloch',
    tags: ['calm', 'low_stores'],
    createdByUserName: 'Bernd Helfer',
  };

  it('stands at the hive, newest first, and goes after asking', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    server.quickChecks = [
      QC,
      ...Array.from({ length: 11 }, (_, i) => ({ ...QC, id: `old${i}`, date: `2026-10-${String(10 + i)}T10:00:00.000Z`, note: `alt ${i}` })),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    const list = [...app.container.querySelectorAll('h2')].find((h) => h.textContent === 'Schnellkontrollen')!.closest('section')!;
    const items = list.querySelectorAll(':scope > ul > li');
    expect(items).toHaveLength(10);
    expect(items[0]!.textContent).toContain('01.11.2026');
    expect(items[0]!.textContent).toContain('von Bernd Helfer');
    expect(items[0]!.textContent).toContain('Ruhig');
    expect(items[0]!.textContent).toContain('Wenig Vorräte');
    expect(items[0]!.textContent).toContain('Wespen am Flugloch');
    expect(list.textContent).not.toContain('alt 0');

    await click(button(list, 'Schnellkontrolle vom 01.11.2026, 16:30 löschen'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Löschen'));
    expect(server.calls()).toContain('DELETE /api/quick-checks/q1');
    expect(list.textContent).not.toContain('Wespen am Flugloch');
  });

  it('opens from the head of the hive and shows up in the list', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary()];
    server.hives = [hive()];
    const app = await renderApp({ path: '/hives/h1' });
    expect(app.text()).toContain('Noch keine Schnellkontrolle.');
    await click(button(app.container, 'Schnellkontrolle'));
    await click(button(dialog(), 'Varroamilben vorhanden'));
    await click(save());
    expect(server.lastBody('POST', '/api/quick-checks')).toMatchObject({ hiveId: 'h1', apiaryId: 'a1', tags: ['varroa_present'] });
    expect(app.text()).toContain('Varroamilben vorhanden');
    expect(app.text()).not.toContain('Noch keine Schnellkontrolle.');
  });

  it('is not offered to viewers nor at an archived hive', async () => {
    const server = new FakeServer().install();
    server.apiaries = [apiary({ role: 'VIEWER' })];
    server.hives = [hive()];
    server.quickChecks = [QC];
    let app = await renderApp({ path: '/hives/h1' });
    expect(controls(app.container)).not.toContain('Schnellkontrolle');
    expect(controls(app.container).some((c) => c.startsWith('Schnellkontrolle vom'))).toBe(false);

    server.apiaries = [apiary()];
    server.hives = [hive({ status: 'ARCHIVED' })];
    app = await renderApp({ path: '/hives/h1' });
    expect(controls(app.container)).not.toContain('Schnellkontrolle');
  });
});

describe('texts of the round', () => {
  for (const language of ['de', 'en'] as const) {
    it(`have no missing keys in ${language}`, async () => {
      const missing: string[] = [];
      const i18nOptions = {
        fallbackLng: false as const,
        parseMissingKeyHandler: (key: string) => {
          missing.push(key);
          return key;
        },
      };
      const server = new FakeServer().install();
      seed(server, [
        roundHive({ id: 'h1', name: 'Volk 1', status: 'warn', last: LAST }),
        roundHive({ id: 'h2', name: 'Volk 2', doneInspectionId: 'i9' }),
      ]);
      server.quickChecks = [{ id: 'q1', hiveId: 'h1', apiaryId: 'a1', date: NOW.toISOString(), note: 'n', tags: ['calm', 'needs_super'], createdByUserName: 'B' }];
      let app = await renderApp({ path: '/apiaries/a1/round', language, i18nOptions });
      for (const b of app.container.querySelectorAll<HTMLButtonElement>('button[aria-pressed]')) await click(b);
      await click(app.container.querySelectorAll<HTMLButtonElement>('[role="group"] button')[1]!);
      const later = [...app.container.querySelectorAll('button')].find((b) => /Später|Later/.test(b.textContent ?? ''))!;
      await click(later);
      await click(dialog().querySelector('button'));
      const quick = [...app.container.querySelectorAll('button')].find((b) => /Schnellkontrolle|Quick check/.test(b.textContent ?? ''))!;
      await click(quick);
      server.fail['POST /api/quick-checks'] = 409;
      await click(dialog().querySelector('button[aria-pressed]'));
      await click(dialog().querySelector('button[type="submit"]'));
      app = await renderApp({ path: '/hives/h1', language, i18nOptions });
      app = await renderApp({ path: '/apiaries/a1', language, i18nOptions });
      seed(server, []);
      app = await renderApp({ path: '/apiaries/a1/round', language, i18nOptions });
      seed(server, [roundHive({ id: 'h1', name: 'Volk 1' })]);
      app = await renderApp({ path: '/apiaries/a1/round', language, i18nOptions });
      await click(app.container.querySelectorAll<HTMLButtonElement>('button')[[...app.container.querySelectorAll('button')].findIndex((b) => /Jetzt nicht|Not now/.test(b.textContent ?? ''))]!);
      expect(app.text()).toMatch(/Runde fertig|Round finished/);
      expect(missing).toEqual([]);
    });
  }
});
