import { describe, expect, it } from 'vitest';
import { localDay, toInstant } from './lib/format';
import { saveApiaries } from './lib/offline';
import { listCommands, snapshotKeys } from './lib/queue';
import { action, apiary, box, FakeServer, harvest, hive } from './test/fake-server';
import { bindTab, button, click, controls, field, queryButton, renderApp, type Rendered, submit, type, until } from './test/helpers';
import { setOnline } from './test/setup';
import { type ApiaryRole, type Harvest, RIGHT_READ, RIGHT_WRITE } from './types';

declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

const YEAR = new Date().getFullYear();
const inYear = (year: number, month = 7) => new Date(year, month - 1, 15, 12).toISOString();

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

function section(root: ParentNode, heading: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  if (!h) throw new Error(`no section "${heading}"`);
  return h.closest('section')!;
}

/**
 * Two hives at an own apiary: Volk 1 with a honey box of 8 frames, Volk 2
 * with brood only; a dead hive is never offered.
 */
function seed(role: ApiaryRole = 'OWNER', rights = [RIGHT_READ, RIGHT_WRITE]): FakeServer {
  const server = new FakeServer().install();
  server.me = { ...server.me, rights };
  server.apiaries = [apiary({ id: 'a1', name: 'Garten am Bach', role }), apiary({ id: 'a2', name: 'Waldrand', role: 'OWNER' })];
  server.hives = [
    hive({ id: 'h1', name: 'Volk 1', boxes: [box({ id: 'b1', type: 'BROOD' }), box({ id: 'b2', position: 1, type: 'HONEY', frameCount: 8 })] }),
    hive({ id: 'h2', name: 'Volk 2', boxes: [box({ id: 'b3', type: 'BROOD' })] }),
    hive({ id: 'h3', name: 'Volk 3', status: 'DEAD', boxes: [box({ id: 'b4', type: 'HONEY' })] }),
  ];
  return server;
}

/** A harvest of Volk 1 (8 frames) and Volk 2 (2 frames). */
function twoHives(over: Partial<Harvest> = {}): Harvest {
  return harvest({
    id: 'hv1',
    harvestHives: [
      { id: 'hh1', hiveId: 'h1', hiveName: 'Volk 1', framesTaken: 8, honeyAmountUnit: 'kg' },
      { id: 'hh2', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 2, honeyAmountUnit: 'kg' },
    ],
    ...over,
  });
}

const weighed = (over: Partial<Harvest> = {}) =>
  twoHives({
    status: 'IN_PROGRESS',
    totalWeight: 12.4,
    harvestHives: [
      { id: 'hh1', hiveId: 'h1', hiveName: 'Volk 1', framesTaken: 8, honeyAmount: 9.9, honeyAmountUnit: 'kg', honeyPercentage: 80 },
      { id: 'hh2', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 2, honeyAmount: 2.5, honeyAmountUnit: 'kg', honeyPercentage: 20 },
    ],
    ...over,
  });

const CONFLICT = {
  hiveId: 'h1',
  hiveName: 'Volk 1',
  product: 'CheckMite+',
  treatmentDate: '2026-07-01T10:00:00.000Z',
  // 13 August 00:00 in Berlin: the first free day.
  until: '2026-08-12T22:00:00.000Z',
};

/** The apiary only as the stored snapshot: its request fails as without network. */
async function snapshotOnly(server: FakeServer) {
  await bindTab(server.me);
  await saveApiaries({ apiaries: server.apiaries, pendingMemberships: 0 });
  server.fail['GET /api/apiaries/a1'] = 0;
}

const writes = (server: FakeServer) => server.sent.map((s) => `${s.method} ${s.path}`);

describe('harvest wizard', () => {
  async function open(): Promise<{ server: FakeServer; app: Rendered }> {
    const server = seed();
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    return { server, app };
  }

  it('preselects the hives with a honey box and sends exactly apiary, noon of the day and the hives with their frames', async () => {
    const { server, app } = await open();
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(app.container.querySelector('[aria-current="step"]')?.textContent).toBe('Völker');
    expect(field(app.container, 'Volk 1').checked).toBe(true);
    expect(field(app.container, 'Volk 2').checked).toBe(false);
    expect(app.text()).not.toContain('Volk 3');

    await click(field(app.container, 'Volk 2'));
    await submit(app.container, 'Weiter');
    expect(app.text()).toContain('Schritt 2 von 3');
    expect(document.activeElement?.textContent).toBe('Waben je Volk');
    expect(field(app.container, 'Waben von Volk 1').value).toBe('8');
    expect(field(app.container, 'Waben von Volk 2').value).toBe('1');
    await type(field(app.container, 'Waben von Volk 2'), '101');
    await submit(app.container, 'Weiter');
    expect(app.text()).toContain('Waben: ganze Zahl von 1 bis 100');
    await type(field(app.container, 'Waben von Volk 2'), '3');
    await submit(app.container, 'Weiter');

    expect(app.text()).toContain('Schritt 3 von 3');
    const day = localDay(new Date().toISOString());
    expect(field(app.container, 'Datum').value).toBe(day);
    expect(app.text()).toContain('Bitte keine Personen nennen.');
    await submit(app.container, 'Ernte anlegen');

    expect(writes(server)).toEqual(['POST /api/harvests']);
    expect(server.lastBody('POST', '/api/harvests')).toEqual({
      apiaryId: 'a1',
      date: toInstant(day, ''),
      harvestHives: [
        { hiveId: 'h1', framesTaken: 8 },
        { hiveId: 'h2', framesTaken: 3 },
      ],
      clientId: expect.stringMatching(/^[0-9a-f-]{36}$/),
    });
    const created = server.harvests[0]!;
    expect(app.path()).toBe(`/harvests/${created.id}`);
    await until(() => app.text().includes('Völker und Waben'));
  });

  it('sends honey type and note only when given', async () => {
    const { server, app } = await open();
    await submit(app.container, 'Weiter');
    await submit(app.container, 'Weiter');
    await type(field(app.container, 'Sorte oder Tracht (optional)'), '  Linde ');
    await type(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)'), 'Schleuder im Keller');
    await submit(app.container, 'Ernte anlegen');
    expect(server.lastBody('POST', '/api/harvests')).toMatchObject({ honeyType: 'Linde', notes: 'Schleuder im Keller' });
  });

  it('has "Weiter" off with a reason while no hive is picked', async () => {
    const { server, app } = await open();
    await click(field(app.container, 'Volk 1'));
    const next = button(app.container, 'Weiter');
    expect(next.hasAttribute('disabled')).toBe(true);
    expect(reason(next)).toBe('Wähle mindestens ein Volk, um weiterzugehen.');
    await submit(app.container, 'Weiter');
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(writes(server)).toEqual([]);
  });

  it('"Später" creates nothing and goes back to the apiary', async () => {
    const { server, app } = await open();
    await click(button(app.container, 'Später'));
    expect(app.path()).toBe('/apiaries/a1');
    expect(writes(server)).toEqual([]);
    expect(window.localStorage.length).toBe(0);
  });

  it('is not for helpers who may only read', async () => {
    seed('VIEWER');
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    expect(app.text()).toContain('Keine Berechtigung');
    expect(queryButton(app.container, 'Weiter')).toBeUndefined();
  });

  it('says the hives are not on the device, not a missing right, when the apiary is only the stored snapshot', async () => {
    const server = seed();
    await snapshotOnly(server);
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    await until(() => app.text().includes('Die Völker dieses Stands sind auf diesem Gerät nicht gespeichert.'));
    expect(app.text()).not.toContain('Keine Berechtigung');
    expect(queryButton(app.container, 'Weiter')).toBeUndefined();
    expect(button(app.container, 'Zum Stand').getAttribute('href')).toBe('/apiaries/a1');
    expect(writes(server)).toEqual([]);
  });

  it('is still not for helpers who may only read when the apiary is only the stored snapshot', async () => {
    const server = seed('VIEWER');
    await snapshotOnly(server);
    const app = await renderApp({ path: '/apiaries/a1/harvests/new' });
    await until(() => app.text().includes('Keine Berechtigung'));
    expect(app.text()).not.toContain('Ernten gehen nur mit Netz.');
  });

  it('without network saves the draft into the queue and goes to the harvests of the apiary', async () => {
    const { server, app } = await open();
    await submit(app.container, 'Weiter');
    await submit(app.container, 'Weiter');
    setOnline(false);
    await until(() => !!queryButton(app.container, 'Speichern – wird übertragen, sobald Netz da ist'));
    await submit(app.container, 'Speichern – wird übertragen, sobald Netz da ist');
    await until(() => app.text().includes('Ernte wartet auf Übertragung.'));
    expect(app.path()).toBe('/harvests?apiaryId=a1');
    const [e] = await listCommands();
    expect(e?.kind).toBe('harvest.create');
    expect(e?.body.clientId).toBe(e?.id);
    expect(e?.group).toBe('harvest:a1');
    expect(section(app.container, 'Wartet auf Übertragung').textContent).toContain('1 Volk, 8 Waben');
    expect(writes(server)).toEqual([]);
  });
});

describe('harvest page', () => {
  it('sends weight and unit and shows the share from the answer; refuses 0 and more than 100 000 naming the field', async () => {
    const server = seed();
    server.harvests = [twoHives()];
    const app = await renderApp({ path: '/harvests/hv1' });
    const weight = field(app.container, 'Gesamtgewicht');
    expect(app.container.querySelector('table')).toBeNull();

    for (const wrong of ['0', '100001']) {
      await type(weight, wrong);
      await submit(app.container, 'Gewicht speichern');
      expect(writes(server)).toEqual([]);
      expect(weight.getAttribute('aria-invalid')).toBe('true');
      expect(reason(weight)).toContain('Gesamtgewicht: mehr als 0 bis 100 000');
    }

    await type(weight, '12,4');
    await type(field<HTMLSelectElement>(app.container, 'Einheit'), 'kg');
    await submit(app.container, 'Gewicht speichern');
    expect(server.lastBody('PUT', '/api/harvests/hv1/weight')).toEqual({ totalWeight: 12.4, totalWeightUnit: 'kg' });
    await until(() => !!app.container.querySelector('table'));
    const rows = [...app.container.querySelector('table')!.querySelectorAll('tbody tr')].map((r) =>
      [...r.children].map((c) => c.textContent),
    );
    expect(rows).toEqual([
      ['Volk 1', '9,9 kg', '80 %', '8'],
      ['Volk 2', '2,5 kg', '20 %', '2'],
    ]);
    expect(app.container.querySelector('[role="region"][aria-label="Verteilung je Volk"]')).not.toBeNull();
  });

  it('names a deleted hive "(gelöscht)"', async () => {
    const server = seed();
    server.harvests = [
      weighed({
        harvestHives: [
          { id: 'hh1', hiveId: null, hiveName: 'Altes Volk', framesTaken: 8, honeyAmount: 9.9, honeyAmountUnit: 'kg', honeyPercentage: 80 },
          { id: 'hh2', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 2, honeyAmount: 2.5, honeyAmountUnit: 'kg', honeyPercentage: 20 },
        ],
      }),
    ];
    const app = await renderApp({ path: '/harvests/hv1' });
    expect(app.container.querySelector('tbody')?.textContent).toContain('Altes Volk (gelöscht)');
  });

  it('shows the withdrawal conflicts as text above the actions; finishing asks first, "Abbrechen" sends nothing', async () => {
    const server = seed();
    server.harvests = [weighed()];
    server.withdrawalConflicts = { h1: [CONFLICT] };
    const app = await renderApp({ path: '/harvests/hv1' });
    const conflicts = section(app.container, 'Wartezeit läuft noch');
    expect(conflicts.getAttribute('role')).toBe('alert');
    for (const text of ['Volk 1', 'Mittel: CheckMite+', 'Behandelt am 01.07.2026', 'Wartezeit bis 12.08.2026']) {
      expect(conflicts.textContent).toContain(text);
    }
    const finish = button(app.container, 'Abschließen');
    expect(conflicts.compareDocumentPosition(finish) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    await click(finish);
    expect(dialog().textContent).toContain('Trotzdem abschließen?');
    expect(dialog().textContent).toContain('Am Erntetag läuft noch 1 Wartezeit');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(writes(server)).toEqual([]);

    await click(button(app.container, 'Abschließen'));
    await click(button(dialog(), 'Trotzdem abschließen'));
    expect(writes(server)).toEqual(['POST /api/harvests/hv1/finalize']);
    await until(() => app.text().includes('Abgeschlossen'));
    // Said once: after the change the conflicts stay as a region.
    expect(section(app.container, 'Wartezeit läuft noch').getAttribute('role')).toBe('region');
  });

  it('finishes without asking when no withdrawal period runs; then only the follow-up wizard opens', async () => {
    const server = seed();
    server.harvests = [weighed()];
    const app = await renderApp({ path: '/harvests/hv1' });
    expect(app.text()).not.toContain('Wartezeit läuft noch');
    await click(button(app.container, 'Abschließen'));
    expect(document.querySelector('dialog[open] h2')?.textContent).toBe('Wie geht es weiter?');
    expect(writes(server)).toEqual(['POST /api/harvests/hv1/finalize']);
  });

  it('has "Abschließen" off with a reason without a weight', async () => {
    seed().harvests = [twoHives()];
    const app = await renderApp({ path: '/harvests/hv1' });
    const finish = button(app.container, 'Abschließen');
    expect(finish.hasAttribute('disabled')).toBe(true);
    expect(reason(finish)).toBe('Abschließen geht erst, wenn das Gesamtgewicht gespeichert ist.');
  });

  it.each([
    [17, null, 'In Ordnung'],
    [19, null, 'Über der Qualitätsgrenze (DIB)'],
    [21, null, 'Über dem Grenzwert der Honigverordnung'],
    [22, 'Heide', 'Über der Qualitätsgrenze (DIB)'],
    [null, null, 'Kein Wassergehalt eingetragen'],
  ])('rates water content %j (%j) as the server does', async (water, honeyType, text) => {
    seed().harvests = [weighed({ waterContent: water, honeyType })];
    const app = await renderApp({ path: '/harvests/hv1' });
    expect(app.text()).toContain(text);
  });

  it('takes the rating from the server, never computing its own', async () => {
    seed().harvests = [weighed({ waterContent: 25, waterContentRating: 'ok' })];
    const app = await renderApp({ path: '/harvests/hv1' });
    expect(app.text()).toContain('In Ordnung');
    expect(app.text()).not.toContain('Grenzwert');
  });

  it('saves honey type, water content (empty is null) and note', async () => {
    const server = seed();
    server.harvests = [weighed({ waterContent: 18 })];
    const app = await renderApp({ path: '/harvests/hv1' });
    const water = field(app.container, 'Wassergehalt in % (optional)');
    expect(water.value).toBe('18');
    await type(water, '30,5');
    await submit(app.container, 'Angaben speichern');
    expect(writes(server)).toEqual([]);
    expect(reason(water)).toContain('Wassergehalt: 10 bis 30');
    await type(water, '19,0');
    await type(field(app.container, 'Sorte oder Tracht (optional)'), 'Raps');
    await submit(app.container, 'Angaben speichern');
    expect(server.lastBody('PUT', '/api/harvests/hv1')).toEqual({ honeyType: 'Raps', waterContent: 19, notes: null });
    await until(() => app.text().includes('Über der Qualitätsgrenze (DIB)'));
    await type(field(app.container, 'Wassergehalt in % (optional)'), '');
    await submit(app.container, 'Angaben speichern');
    expect(server.lastBody('PUT', '/api/harvests/hv1')).toEqual({ honeyType: 'Raps', waterContent: null, notes: null });
  });

  it('changes hives and frames until completed, with a fixed text for a hive that moved', async () => {
    const server = seed();
    server.harvests = [harvest({ id: 'hv1' })];
    const app = await renderApp({ path: '/harvests/hv1' });
    await until(() => !!app.container.querySelector('option[value="h2"]'));
    expect(app.container.querySelector('option[value="h3"]')).toBeNull();
    await type(field<HTMLSelectElement>(app.container, 'Volk hinzufügen'), 'h2');
    await click(button(app.container, 'Hinzufügen'));
    await type(field(app.container, 'Waben von Volk 2'), '4');
    server.hives.find((h) => h.id === 'h2')!.apiaryId = 'a2';
    await click(button(app.container, 'Völker speichern'));
    expect(server.lastBody('PUT', '/api/harvests/hv1')).toEqual({
      harvestHives: [
        { hiveId: 'h1', framesTaken: 8 },
        { hiveId: 'h2', framesTaken: 4 },
      ],
    });
    expect(app.text()).toContain('Ein Volk steht nicht mehr an diesem Stand');

    await click(button(app.container, 'Volk 2 aus der Ernte nehmen'));
    await type(field(app.container, 'Waben von Volk 1'), '6');
    await click(button(app.container, 'Völker speichern'));
    expect(server.lastBody('PUT', '/api/harvests/hv1')).toEqual({ harvestHives: [{ hiveId: 'h1', framesTaken: 6 }] });
    await until(() => server.harvests[0]!.harvestHives[0]!.framesTaken === 6);
  });

  it('shows a completed harvest without fields; "Wiedereröffnen" sends reopen; no "Entwurf löschen"', async () => {
    const server = seed();
    server.harvests = [weighed({ status: 'COMPLETED' })];
    const app = await renderApp({ path: '/harvests/hv1' });
    expect(app.container.querySelectorAll('main input, main textarea, main select, input, textarea, select')).toHaveLength(0);
    expect(controls(app.container)).not.toContain('Entwurf löschen');
    expect(controls(app.container)).not.toContain('Abschließen');
    await click(button(app.container, 'Wiedereröffnen'));
    expect(writes(server)).toEqual(['POST /api/harvests/hv1/reopen']);
    await until(() => !!app.container.querySelector('input'));
    expect(controls(app.container)).toContain('Abschließen');
  });

  it('a draft can be deleted after asking; then the apiary shows', async () => {
    const server = seed();
    server.harvests = [twoHives()];
    const app = await renderApp({ path: '/harvests/hv1' });
    await click(button(app.container, 'Entwurf löschen'));
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(dialog(), 'Löschen'));
    expect(writes(server)).toEqual(['DELETE /api/harvests/hv1']);
    expect(app.path()).toBe('/apiaries/a1');
    expect(server.harvests).toEqual([]);
  });

  it.each([
    ['VIEWER', [RIGHT_READ, RIGHT_WRITE]],
    ['EDITOR', [RIGHT_READ]],
  ] as const)('is only to read for role %s with rights %j', async (role, rights) => {
    const server = seed(role, [...rights]);
    server.harvests = [weighed({ waterContent: 19 })];
    const app = await renderApp({ path: '/harvests/hv1' });
    await until(() => app.text().includes('Garten am Bach'));
    expect(app.container.querySelectorAll('input, textarea, select')).toHaveLength(0);
    for (const name of ['Abschließen', 'Wiedereröffnen', 'Entwurf löschen', 'Gewicht speichern', 'Völker speichern', 'Angaben speichern']) {
      expect(controls(app.container)).not.toContain(name);
    }
    expect(app.text()).toContain('Über der Qualitätsgrenze (DIB)');
    expect(app.container.querySelector('tbody')?.textContent).toContain('9,9 kg');
  });

  it.each([
    [403, 'Keine Berechtigung.'],
    [404, 'Nicht gefunden.'],
    [0, 'Keine Verbindung – erneut versuchen.'],
  ])('says %s of a write in its own words', async (status, text) => {
    const server = seed();
    server.harvests = [weighed()];
    server.fail['POST /api/harvests/hv1/finalize'] = status;
    const app = await renderApp({ path: '/harvests/hv1' });
    await click(button(app.container, 'Abschließen'));
    expect(app.text()).toContain(text);
    expect(app.text()).not.toContain('server text');
  });

  it('says 409 of a delete in its own words', async () => {
    const server = seed();
    server.harvests = [twoHives()];
    server.fail['DELETE /api/harvests/hv1'] = 409;
    const app = await renderApp({ path: '/harvests/hv1' });
    await click(button(app.container, 'Entwurf löschen'));
    await click(button(dialog(), 'Löschen'));
    expect(app.text()).toContain('Abgeschlossene Ernten lassen sich nicht löschen.');
  });

  it('says a completed harvest must be reopened first', async () => {
    const server = seed();
    server.harvests = [weighed()];
    const app = await renderApp({ path: '/harvests/hv1' });
    // Completed meanwhile, by someone else.
    server.harvests[0]!.status = 'COMPLETED';
    await type(field(app.container, 'Gesamtgewicht'), '13');
    await submit(app.container, 'Gewicht speichern');
    expect(app.text()).toContain('Abgeschlossene Ernte zuerst wiedereröffnen.');
  });

  it('without network every write is off with a reason; nothing goes into the queue or a snapshot', async () => {
    const server = seed();
    server.harvests = [weighed()];
    server.withdrawalConflicts = { h1: [CONFLICT] };
    const app = await renderApp({ path: '/harvests/hv1' });
    setOnline(false);
    await until(() => button(app.container, 'Abschließen').hasAttribute('disabled'));
    for (const name of ['Abschließen', 'Entwurf löschen', 'Gewicht speichern', 'Angaben speichern', 'Völker speichern']) {
      const b = button(app.container, name);
      expect(b.hasAttribute('disabled'), name).toBe(true);
      expect(reason(b), name).toBe('Ernten gehen nur mit Netz.');
    }
    await submit(app.container, 'Gewicht speichern');
    expect(writes(server)).toEqual([]);
    expect(await listCommands()).toEqual([]);
    expect((await snapshotKeys()).filter((k) => k.startsWith('harvest'))).toEqual([]);
  });

  it('says it needs network when the apiary is only the stored snapshot, without any write', async () => {
    const server = seed();
    server.harvests = [weighed()];
    await snapshotOnly(server);
    const app = await renderApp({ path: '/harvests/hv1' });
    await until(() => app.text().includes('Ernten gehen nur mit Netz.'));
    expect(controls(app.container)).not.toContain('Abschließen');
    expect(controls(app.container)).not.toContain('Gewicht speichern');
  });

  it('without network "Wiedereröffnen" is off too', async () => {
    seed().harvests = [weighed({ status: 'COMPLETED' })];
    const app = await renderApp({ path: '/harvests/hv1' });
    setOnline(false);
    await until(() => button(app.container, 'Wiedereröffnen').hasAttribute('disabled'));
    expect(reason(button(app.container, 'Wiedereröffnen'))).toBe('Ernten gehen nur mit Netz.');
  });
});

describe('harvests at the apiary', () => {
  it('lists the newest five with weight, hives and conflicts, links all and starts a harvest', async () => {
    const server = seed();
    server.harvests = Array.from({ length: 6 }, (_, i) =>
      weighed({ id: `hv${i + 1}`, status: 'COMPLETED', date: inYear(YEAR, i + 2), honeyType: i === 5 ? 'Linde' : null }),
    );
    server.withdrawalConflicts = { h1: [CONFLICT] };
    server.harvests[0]!.harvestHives = [{ id: 'hh9', hiveId: 'h2', hiveName: 'Volk 2', framesTaken: 2, honeyAmountUnit: 'kg' }];
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Alle Ernten'));
    const s = section(app.container, 'Ernten');
    expect(server.fetch.mock.calls.some(([url, init]) => String(url) === '/api/harvests' && new Headers(init?.headers).get('x-apiary-id') === 'a1')).toBe(true);
    const items = s.querySelectorAll('li');
    expect(items).toHaveLength(5);
    expect(items[0]!.textContent).toContain('12,4 kg');
    expect(items[0]!.textContent).toContain('2 Völker, 10 Waben');
    expect(items[0]!.textContent).toContain('Linde');
    expect(items[0]!.textContent).toContain('Wartezeit läuft');
    expect(button(s, 'Alle Ernten').getAttribute('href')).toBe('/harvests?apiaryId=a1');
    await click(button(s, 'Ernte starten'));
    expect(app.path()).toBe('/apiaries/a1/harvests/new');
  });

  it('reminds of a begun harvest; "Jetzt nicht" puts it away, the draft stays', async () => {
    const server = seed();
    server.harvests = [twoHives({ date: inYear(YEAR) })];
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Angefangene Ernte vom'));
    expect(button(app.container, 'Fortsetzen').getAttribute('href')).toBe('/harvests/hv1');
    await click(button(app.container, 'Jetzt nicht'));
    expect(app.text()).not.toContain('Angefangene Ernte vom');
    expect(writes(server)).toEqual([]);
    expect(server.harvests).toHaveLength(1);
  });

  it('with more begun harvests the reminder counts the others and links them; "Jetzt nicht" shows the next', async () => {
    const server = seed();
    server.harvests = [
      twoHives({ id: 'hv1', date: inYear(YEAR, 8) }),
      twoHives({ id: 'hv2', date: inYear(YEAR, 7) }),
      twoHives({ id: 'hv3', date: inYear(YEAR, 6) }),
    ];
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Angefangene Ernte vom'));
    expect(app.text()).toContain('Dazu 2 weitere angefangene Ernten an diesem Stand');
    expect(button(app.container, 'Alle angefangenen ansehen').getAttribute('href')).toBe('/harvests?apiaryId=a1');
    await click(button(app.container, 'Jetzt nicht'));
    expect(button(app.container, 'Fortsetzen').getAttribute('href')).toBe('/harvests/hv2');
    expect(app.text()).toContain('Dazu 1 weitere angefangene Ernte an diesem Stand');
    await click(button(app.container, 'Jetzt nicht'));
    expect(button(app.container, 'Fortsetzen').getAttribute('href')).toBe('/harvests/hv3');
    expect(app.text()).not.toContain('weitere angefangene');
    expect(queryButton(app.container, 'Alle angefangenen ansehen')).toBeUndefined();
  });

  it('has no "Ernte starten" for helpers who may only read', async () => {
    const server = seed('VIEWER');
    server.harvests = [twoHives()];
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Alle Ernten'));
    expect(controls(app.container)).not.toContain('Ernte starten');
    expect(app.text()).not.toContain('Angefangene Ernte vom');
  });

  it('without network "Ernte starten" stays on and says the draft goes later', async () => {
    seed();
    const app = await renderApp({ path: '/apiaries/a1' });
    await until(() => app.text().includes('Noch keine Ernten an diesem Stand.'));
    setOnline(false);
    await until(() => app.text().includes('Ohne Netz – wird später übertragen.'));
    expect(button(app.container, 'Ernte starten').hasAttribute('disabled')).toBe(false);
  });
});

describe('harvests at the hive', () => {
  it('lists the HARVEST actions with amount and link, sums the year, and offers no edit or delete', async () => {
    const server = seed();
    server.actions = [
      action({ id: 'x1', hiveId: 'h1', harvestId: 'hv1', type: 'HARVEST', date: inYear(YEAR, 7), details: { type: 'HARVEST', amount: 9.9, unit: 'kg' } }),
      action({ id: 'x2', hiveId: 'h1', harvestId: 'hv2', type: 'HARVEST', date: inYear(YEAR, 8), details: { type: 'HARVEST', amount: 500, unit: 'g' } }),
      action({ id: 'x3', hiveId: 'h1', harvestId: 'hv3', type: 'HARVEST', date: inYear(YEAR - 1), details: { type: 'HARVEST', amount: 4, unit: 'kg' } }),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes(`${YEAR}: 10,4 kg Honig`));
    const s = section(app.container, 'Ernten');
    expect(s.textContent).toContain('9,9 kg');
    expect(s.textContent).toContain('500 g');
    const links = [...s.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['/harvests/hv2', '/harvests/hv1', '/harvests/hv3']);

    const list = section(app.container, 'Aktionen');
    expect(list.textContent).toContain('9,9 kg Honig');
    expect(controls(list).filter((n) => /bearbeiten|löschen/.test(n))).toEqual([]);
    expect([...list.querySelectorAll('a')].filter((a) => a.textContent === 'Ändern über die Ernte').map((a) => a.getAttribute('href'))).toContain(
      '/harvests/hv1',
    );
  });

  it('offers only "löschen" for a HARVEST action whose harvest was deleted, and deletes it after asking', async () => {
    const server = seed();
    server.actions = [
      action({ id: 'x1', hiveId: 'h1', harvestId: 'hv1', type: 'HARVEST', date: inYear(YEAR, 7), details: { type: 'HARVEST', amount: 9.9, unit: 'kg' } }),
      action({ id: 'x2', hiveId: 'h1', harvestId: null, type: 'HARVEST', date: inYear(YEAR, 6), details: { type: 'HARVEST', amount: 3, unit: 'kg' } }),
    ];
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('3 kg Honig'));
    const list = section(app.container, 'Aktionen');
    expect(controls(list).filter((n) => /bearbeiten|löschen/.test(n))).toEqual(['Ernte 3 kg Honig löschen']);
    expect([...list.querySelectorAll('a')].filter((a) => a.textContent === 'Ändern über die Ernte').map((a) => a.getAttribute('href'))).toEqual([
      '/harvests/hv1',
    ]);
    await click(button(list, 'Ernte 3 kg Honig löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => !app.text().includes('3 kg Honig'));
    expect(writes(server)).toEqual(['DELETE /api/actions/x2']);
    expect(server.actions.map((a) => a.id)).toEqual(['x1']);
  });
});

describe('harvest overview', () => {
  it('sums the completed harvests of the chosen year per apiary in kg; begun ones stand under "Angefangen"', async () => {
    const server = seed();
    server.harvests = [
      weighed({ id: 'hv1', status: 'COMPLETED', totalWeight: 10, date: inYear(YEAR, 6) }),
      weighed({ id: 'hv2', status: 'COMPLETED', totalWeight: 500, totalWeightUnit: 'g', date: inYear(YEAR, 7) }),
      weighed({ id: 'hv3', status: 'IN_PROGRESS', totalWeight: 3, date: inYear(YEAR, 8) }),
      weighed({ id: 'hv4', apiaryId: 'a2', status: 'COMPLETED', totalWeight: 2, date: inYear(YEAR - 1) }),
    ];
    const app = await renderApp({ path: '/harvests' });
    await until(() => app.text().includes('Angefangen'));
    const start = new Date(YEAR, 0, 1).toISOString();
    const end = new Date(new Date(YEAR + 1, 0, 1).getTime() - 1).toISOString();
    expect(server.calls()).toContain(`GET /api/harvests?startDate=${encodeURIComponent(start)}&endDate=${encodeURIComponent(end)}`);
    expect(section(app.container, 'Garten am Bach').textContent).toContain('10,5 kg aus 2 Ernten');
    expect(app.text()).not.toContain('Waldrand');
    const open = section(app.container, 'Angefangen');
    expect(button(open, 'Fortsetzen').getAttribute('href')).toBe('/harvests/hv3');

    await type(field<HTMLSelectElement>(app.container, 'Jahr'), String(YEAR - 1));
    await until(() => app.text().includes('Waldrand'));
    expect(section(app.container, 'Waldrand').textContent).toContain('2 kg aus 1 Ernte');
    expect(app.path()).toBe(`/harvests?year=${YEAR - 1}`);
  });

  it('filters by the apiary of the URL', async () => {
    const server = seed();
    server.harvests = [
      weighed({ id: 'hv1', status: 'COMPLETED', date: inYear(YEAR) }),
      weighed({ id: 'hv2', apiaryId: 'a2', status: 'COMPLETED', date: inYear(YEAR) }),
    ];
    const app = await renderApp({ path: '/harvests?apiaryId=a1' });
    await until(() => app.text().includes('12,4 kg aus 1 Ernte'));
    expect(app.text()).toContain('Stand: Garten am Bach');
    expect(app.text()).not.toContain('Waldrand');
    expect(button(app.container, 'Alle Stände').getAttribute('href')).toBe(`/harvests?year=${YEAR}`);
  });

  it('says when a year has no completed harvests', async () => {
    seed();
    const app = await renderApp({ path: '/harvests' });
    await until(() => app.text().includes(`Keine abgeschlossenen Ernten in ${YEAR}.`));
  });
});
