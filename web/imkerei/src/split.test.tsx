import { describe, expect, it } from 'vitest';
import { clearExpired, clearLocalDrafts, loadSplitDraft, saveSplitDraft, splitDraftKey } from './lib/drafts';
import { formatDateTime, localDay, localTime, toInstant } from './lib/format';
import { signIn } from './lib/session';
import { action, apiary, box, FakeServer, hive, inspection } from './test/fake-server';
import { button, click, controls, field, queryButton, renderApp, type Rendered, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import { type ApiaryRole, splitConflictOf } from './types';

const DAY = 24 * 60 * 60 * 1000;
const KEY = splitDraftKey('m1');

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

function stored(): Record<string, unknown> {
  const raw = window.localStorage.getItem(KEY);
  if (!raw) throw new Error('no draft');
  return JSON.parse(raw) as Record<string, unknown>;
}

/**
 * A mother with two brood boxes (6 frames on top, 4 below) and a honey
 * box above; one own apiary more and one shared to edit.
 */
function seed(server: FakeServer, role: ApiaryRole = 'OWNER') {
  server.apiaries = [
    apiary({ id: 'a1', name: 'Garten am Bach', role }),
    apiary({ id: 'a2', name: 'Waldrand', role: 'OWNER' }),
    apiary({ id: 'a3', name: 'Geteilt', role: 'EDITOR', isShared: true }),
  ];
  server.hives = [
    hive({
      id: 'm1',
      name: 'Volk 1',
      apiaryId: 'a1',
      boxes: [
        box({ id: 'b-low', position: 0, frameCount: 4, maxFrameCount: 10, variant: 'ZANDER' }),
        box({ id: 'b-top', position: 1, frameCount: 6, maxFrameCount: 10, variant: 'ZANDER' }),
        box({ id: 'b-honey', position: 2, type: 'HONEY', frameCount: 9, maxFrameCount: 10, variant: 'ZANDER_FLAT' }),
      ],
    }),
  ];
}

/** Makes a split at the fake server, as the module would, and forgets the calls. */
async function makeSplit(server: FakeServer, over: Record<string, unknown> = {}) {
  const resp = await server.fetch('/api/hives/m1/split', {
    method: 'POST',
    body: JSON.stringify({
      date: '2026-10-25T12:00:00.000Z',
      newHiveName: 'Tochter',
      framesMoved: [{ boxId: 'b-top', count: 2 }],
      queenDisposition: 'STAYED_WITH_SOURCE',
      ...over,
    }),
  });
  const res = (await resp.json()) as { splitId: string; newHiveId: string };
  server.fetch.mockClear();
  server.sent = [];
  return res;
}

async function next(app: Rendered) {
  await submit(app.container, 'Weiter');
}

/** Step 1 to the summary with frames top/bottom, a name, a queen and a note. */
async function walk(
  app: Rendered,
  { top = '2', low = '1', name, queen = 'Königin kommt in den Ableger', notes = '', apiaryId }: { top?: string; low?: string; name?: string; queen?: string; notes?: string; apiaryId?: string } = {},
) {
  await type(field(app.container, 'Brutzarge 1'), top);
  await type(field(app.container, 'Brutzarge 2'), low);
  await next(app);
  if (name !== undefined) await type(field(app.container, 'Name des Ablegers'), name);
  if (apiaryId) await type(field<HTMLSelectElement>(app.container, 'Stand des Ablegers'), apiaryId);
  await next(app);
  await click(field(app.container, queen));
  if (notes) await type(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)'), notes);
  await next(app);
}

describe('split wizard', () => {
  it('offers only the brood boxes, checks the counts and sends exactly the fields of a split', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Ableger bilden'));
    expect(app.path()).toBe('/hives/m1/split');
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(app.container.querySelector('[aria-current="step"]')?.textContent).toBe('Rähmchen');
    const labels = [...app.container.querySelectorAll('label')].map((l) => l.textContent?.trim());
    expect(labels).toEqual(['Brutzarge 1', 'Brutzarge 2']);
    expect(app.text()).toContain('von 6');
    expect(app.text()).toContain('von 4');
    expect(field(app.container, 'Brutzarge 1').getAttribute('inputmode')).toBe('numeric');

    // Nothing to move does not go on.
    await next(app);
    expect(app.text()).toContain('Bitte mindestens ein Rähmchen für den Ableger angeben.');
    expect(app.text()).toContain('Schritt 1 von 3');
    // More than the box has does not either.
    await type(field(app.container, 'Brutzarge 1'), '7');
    await next(app);
    expect(app.text()).toContain('Bitte eine ganze Zahl von 0 bis zur Zahl der Rähmchen dieser Zarge angeben.');
    expect(app.text()).toContain('Schritt 1 von 3');

    await type(field(app.container, 'Brutzarge 1'), '2');
    await type(field(app.container, 'Brutzarge 2'), '1');
    expect(app.text()).toContain('Zusammen 3 Rähmchen');
    await next(app);
    expect(app.text()).toContain('Schritt 2 von 3');
    // The focus goes to the heading of the step.
    expect(document.activeElement?.textContent).toBe('Neues Volk');
    expect(field(app.container, 'Name des Ablegers').value).toBe('Volk 1 Ableger');
    const today = localDay(new Date().toISOString());
    expect(field(app.container, 'Datum').value).toBe(today);
    await type(field(app.container, 'Name des Ablegers'), '  Waldvolk ');
    await next(app);

    expect(app.text()).toContain('Schritt 3 von 3');
    // The queen has no default.
    expect([...app.container.querySelectorAll<HTMLInputElement>('input[type="radio"]')].some((r) => r.checked)).toBe(false);
    await next(app);
    expect(app.text()).toContain('Bitte auswählen, wo die Königin ist.');
    await click(field(app.container, 'Königin kommt in den Ableger'));
    await type(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)'), 'Mit Weiselzelle');
    await next(app);

    expect(app.text()).toContain('Zusammenfassung');
    expect(app.text()).toContain('Brutzarge 1: 2, Brutzarge 2: 1');
    expect(app.text()).toContain('Waldvolk');
    expect(app.text()).toContain('Königin kommt in den Ableger');
    expect(app.text()).toContain('Mit Weiselzelle');
    await submit(app.container, 'Ableger bilden');

    expect(server.lastBody('POST', '/api/hives/m1/split')).toEqual({
      date: toInstant(today, ''),
      newHiveName: 'Waldvolk',
      framesMoved: [
        { boxId: 'b-top', count: 2 },
        { boxId: 'b-low', count: 1 },
      ],
      queenDisposition: 'MOVED_TO_NEW',
      notes: 'Mit Weiselzelle',
    });
    const daughter = server.hives.find((h) => h.name === 'Waldvolk')!;
    expect(app.path()).toBe(`/hives/${daughter.id}`);
    // The origin of 2b-ii-a stands there.
    expect(section(app.container, 'Herkunft').textContent).toContain('Ableger vonVolk 1');
  });

  it('as owner offers only own apiaries; another one sends apiaryId', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/m1/split' });
    await type(field(app.container, 'Brutzarge 1'), '1');
    await next(app);
    const select = field<HTMLSelectElement>(app.container, 'Stand des Ablegers');
    expect([...select.options].map((o) => o.textContent)).toEqual(['Garten am Bach', 'Waldrand']);
    expect(select.value).toBe('a1');
    await type(select, 'a2');
    await next(app);
    await click(field(app.container, 'Ableger ist weisellos'));
    await next(app);
    expect(app.text()).toContain('Waldrand');
    await submit(app.container, 'Ableger bilden');
    const body = server.lastBody('POST', '/api/hives/m1/split');
    expect(body.apiaryId).toBe('a2');
    expect(body).not.toHaveProperty('notes');
    expect(server.hives.find((h) => h.name === 'Volk 1 Ableger')?.apiaryId).toBe('a2');
  });

  it('as editor keeps the apiary of the mother and sends no apiaryId', async () => {
    const server = new FakeServer().install();
    seed(server, 'EDITOR');
    const app = await renderApp({ path: '/hives/m1/split' });
    await type(field(app.container, 'Brutzarge 2'), '4');
    await next(app);
    expect(() => field(app.container, 'Stand des Ablegers')).toThrow();
    expect(app.text()).toContain('Der Ableger kommt an den Stand des Muttervolks.');
    expect(app.text()).toContain('Garten am Bach');
    await next(app);
    await click(field(app.container, 'Königin bleibt im Muttervolk'));
    await next(app);
    await submit(app.container, 'Ableger bilden');
    const body = server.lastBody('POST', '/api/hives/m1/split');
    expect(body).not.toHaveProperty('apiaryId');
    expect(body).not.toHaveProperty('queenId');
    expect(body).not.toHaveProperty('followUpDays');
    expect(body.framesMoved).toEqual([{ boxId: 'b-low', count: 4 }]);
  });

  it('a 403 shows its own text, never the server text, and stays', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['POST /api/hives/m1/split'] = 403;
    const app = await renderApp({ path: '/hives/m1/split' });
    await walk(app);
    await submit(app.container, 'Ableger bilden');
    expect(app.text()).toContain('Keine Berechtigung – der Ziel-Stand muss derselben Halterin oder demselben Halter gehören.');
    expect(app.text()).not.toContain('server text');
    expect(app.path()).toBe('/hives/m1/split');
  });

  it('a 404 says "Nicht gefunden"', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.fail['POST /api/hives/m1/split'] = 404;
    const app = await renderApp({ path: '/hives/m1/split' });
    await walk(app);
    await submit(app.container, 'Ableger bilden');
    expect(app.text()).toContain('Nicht gefunden.');
  });

  it('a 400 loads the hive anew and goes back to the frames, fitted to the boxes', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/m1/split' });
    await walk(app, { top: '5', notes: 'bleibt' });
    // Meanwhile someone took frames from the top box.
    server.hives[0]!.boxes!.find((b) => b.id === 'b-top')!.frameCount = 3;
    server.fail['POST /api/hives/m1/split'] = 400;
    await submit(app.container, 'Ableger bilden');
    expect(app.text()).toContain('Die Zargen haben sich geändert – bitte Rähmchen prüfen.');
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(app.text()).toContain('von 3');
    expect(field(app.container, 'Brutzarge 1').value).toBe('3');
    expect(app.text()).toContain('Die Zargen haben sich seit dem Merken geändert.');
    expect(server.calls().filter((c) => c === 'GET /api/hives/m1').length).toBeGreaterThan(1);
    // The rest stays, the note too.
    delete server.fail['POST /api/hives/m1/split'];
    await next(app);
    await next(app);
    expect(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)').value).toBe('bleibt');
  });

  it('without brood frames "Ableger bilden" is off at the hive and says why', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.hives[0]!.boxes = [box({ id: 'b1', frameCount: 0 }), box({ id: 'b2', position: 1, type: 'HONEY' })];
    const app = await renderApp({ path: '/hives/m1' });
    const b = button(app.container, 'Ableger bilden');
    expect(b.tagName).toBe('BUTTON');
    expect((b as HTMLButtonElement).disabled).toBe(true);
    expect(reason(b)).toContain('Ein Ableger braucht Rähmchen in einer Brutzarge.');
  });

  it('viewers and archived hives have no "Ableger bilden"', async () => {
    const server = new FakeServer().install();
    seed(server, 'VIEWER');
    let app = await renderApp({ path: '/hives/m1' });
    expect(queryButton(app.container, 'Ableger bilden')).toBeUndefined();
    app = await renderApp({ path: '/hives/m1/split' });
    expect(app.text()).toContain('Keine Berechtigung');
    seed(server);
    server.hives[0]!.status = 'ARCHIVED';
    app = await renderApp({ path: '/hives/m1' });
    expect(queryButton(app.container, 'Ableger bilden')).toBeUndefined();
  });
});

describe('"Später"', () => {
  it('keeps the steps without the note; the hive reminds, "Fortsetzen" opens the kept step', async () => {
    const server = new FakeServer().install();
    seed(server);
    let app = await renderApp({ path: '/hives/m1/split' });
    await type(field(app.container, 'Brutzarge 1'), '2');
    await type(field(app.container, 'Brutzarge 2'), '1');
    await next(app);
    await type(field(app.container, 'Name des Ablegers'), 'Waldvolk');
    await type(field<HTMLSelectElement>(app.container, 'Stand des Ablegers'), 'a2');
    await next(app);
    await click(field(app.container, 'Königin kommt in den Ableger'));
    await type(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)'), 'Bei Frau Muster abgeholt');
    expect(reason(button(app.container, 'Später'))).toContain('Die Notiz wird nicht gemerkt.');
    await click(button(app.container, 'Später'));
    expect(app.path()).toBe('/hives/m1');

    const draft = stored();
    expect(Object.keys(draft).sort()).toEqual(['apiaryId', 'day', 'frames', 'newHiveName', 'queenDisposition', 'savedAt', 'step']);
    expect(draft).toMatchObject({
      step: 3,
      frames: { 'b-top': 2, 'b-low': 1 },
      newHiveName: 'Waldvolk',
      apiaryId: 'a2',
      queenDisposition: 'MOVED_TO_NEW',
      day: localDay(new Date().toISOString()),
    });
    expect(window.localStorage.getItem(KEY)).not.toContain('Muster');
    expect(server.sent).toEqual([]);

    // After a reload the hive reminds.
    app = await renderApp({ path: '/hives/m1' });
    expect(app.text()).toContain(`Angefangener Ableger vom`);
    expect(queryButton(app.container, 'Ableger bilden')).toBeDefined();
    await click(button(app.container, 'Fortsetzen'));
    expect(app.path()).toBe('/hives/m1/split?resume=1');
    expect(app.text()).toContain('Schritt 3 von 3');
    expect(field(app.container, 'Königin kommt in den Ableger').checked).toBe(true);
    expect(field<HTMLTextAreaElement>(app.container, 'Notiz (optional)').value).toBe('');
    expect(app.text()).not.toContain('seit dem Merken geändert');
    await click(button(app.container, 'Zurück'));
    expect(field(app.container, 'Name des Ablegers').value).toBe('Waldvolk');
    expect(field<HTMLSelectElement>(app.container, 'Stand des Ablegers').value).toBe('a2');
    await click(button(app.container, 'Zurück'));
    expect(field(app.container, 'Brutzarge 1').value).toBe('2');
    expect(field(app.container, 'Brutzarge 2').value).toBe('1');

    // Success drops it.
    await next(app);
    await next(app);
    await next(app);
    await submit(app.container, 'Ableger bilden');
    expect(window.localStorage.getItem(KEY)).toBeNull();
  });

  it('"Ableger bilden" with a draft starts anew; the draft stays', async () => {
    const server = new FakeServer().install();
    seed(server);
    saveSplitDraft('m1', { savedAt: new Date().toISOString(), step: 2, frames: { 'b-top': 3 }, newHiveName: 'Alt', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' });
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Ableger bilden'));
    expect(app.text()).toContain('Schritt 1 von 3');
    expect(field(app.container, 'Brutzarge 1').value).toBe('0');
    expect(window.localStorage.getItem(KEY)).not.toBeNull();
  });

  it('"Jetzt nicht" removes the key and the reminder', async () => {
    const server = new FakeServer().install();
    seed(server);
    saveSplitDraft('m1', { savedAt: new Date().toISOString(), step: 1, frames: { 'b-top': 3 }, newHiveName: 'Alt', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' });
    const app = await renderApp({ path: '/hives/m1' });
    expect(app.text()).toContain('Angefangener Ableger vom');
    await click(button(app.container, 'Jetzt nicht'));
    expect(window.localStorage.getItem(KEY)).toBeNull();
    expect(app.text()).not.toContain('Angefangener Ableger');
  });

  it('a draft older than 7 days goes at the start; other keys stay', async () => {
    const server = new FakeServer().install();
    seed(server);
    const old = { savedAt: new Date(Date.now() - 8 * DAY).toISOString(), step: 1, frames: {}, newHiveName: 'x', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' };
    window.localStorage.setItem(KEY, JSON.stringify(old));
    window.localStorage.setItem(splitDraftKey('m2'), JSON.stringify({ ...old, savedAt: new Date(Date.now() - DAY).toISOString() }));
    window.localStorage.setItem('imkerei.split-draft.v0.m3', '{}');
    window.localStorage.setItem('andere.app', '1');
    await renderApp({ path: '/apiaries' });
    expect(window.localStorage.getItem(KEY)).toBeNull();
    expect(window.localStorage.getItem('imkerei.split-draft.v0.m3')).toBeNull();
    expect(window.localStorage.getItem(splitDraftKey('m2'))).not.toBeNull();
    expect(window.localStorage.getItem('andere.app')).toBe('1');
  });

  it('a draft reads as gone when expired or broken', () => {
    window.localStorage.setItem(KEY, 'kein json');
    expect(loadSplitDraft('m1')).toBeNull();
    expect(window.localStorage.getItem(KEY)).toBeNull();
    const now = Date.parse('2026-10-31T12:00:00.000Z');
    const draft = { savedAt: '2026-10-24T11:00:00.000Z', step: 1 as const, frames: { b: 1 }, newHiveName: 'x', day: '2026-10-24', apiaryId: 'a1', queenDisposition: '' as const };
    saveSplitDraft('m1', draft);
    expect(loadSplitDraft('m1', now)).toBeNull();
    saveSplitDraft('m1', { ...draft, savedAt: '2026-10-25T12:00:00.000Z' });
    expect(loadSplitDraft('m1', now)).toEqual({ ...draft, savedAt: '2026-10-25T12:00:00.000Z' });
    clearExpired(now + 7 * DAY);
    expect(window.localStorage.getItem(KEY)).toBeNull();
  });

  it('a draft with a box gone, too many frames or an apiary out of reach is fitted and says so', async () => {
    const server = new FakeServer().install();
    seed(server);
    saveSplitDraft('m1', {
      savedAt: new Date().toISOString(),
      step: 1,
      frames: { 'b-top': 9, 'b-gone': 2, 'b-honey': 1 },
      newHiveName: 'Alt',
      day: '2026-10-01',
      apiaryId: 'a-weg',
      queenDisposition: '',
    });
    const app = await renderApp({ path: '/hives/m1/split?resume=1' });
    expect(app.text()).toContain('Die Zargen haben sich seit dem Merken geändert.');
    expect(field(app.container, 'Brutzarge 1').value).toBe('6');
    expect(field(app.container, 'Brutzarge 2').value).toBe('0');
    await next(app);
    expect(field<HTMLSelectElement>(app.container, 'Stand des Ablegers').value).toBe('a1');
    expect(field(app.container, 'Datum').value).toBe('2026-10-01');
  });

  it('works without network; "Ableger bilden" is off and says why', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/m1/split' });
    await walk(app);
    setOnline(false);
    await click(app.container);
    const send = [...app.container.querySelectorAll<HTMLButtonElement>('button[type="submit"]')].find((b) => b.textContent === 'Ableger bilden')!;
    expect(send.disabled).toBe(true);
    expect(reason(send)).toContain('Ohne Netz geht Speichern und Löschen nicht.');
    await click(button(app.container, 'Später'));
    expect(stored().step).toBe(4);
  });

  it('a draft goes when the hive is gone or archived', async () => {
    const server = new FakeServer().install();
    seed(server);
    const draft = { savedAt: new Date().toISOString(), step: 1 as const, frames: {}, newHiveName: 'x', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' as const };
    saveSplitDraft('m1', draft);
    server.hives[0]!.status = 'ARCHIVED';
    await renderApp({ path: '/hives/m1' });
    expect(window.localStorage.getItem(KEY)).toBeNull();
    saveSplitDraft('m1', draft);
    server.hives = [];
    await renderApp({ path: '/hives/m1' });
    expect(window.localStorage.getItem(KEY)).toBeNull();
  });

  it('without localStorage the app works and "Später" says it cannot keep anything', async () => {
    const server = new FakeServer().install();
    seed(server);
    // jsdom may have the getter on the prototype; then the own one goes again.
    const original = Object.getOwnPropertyDescriptor(window, 'localStorage');
    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      get() {
        throw new DOMException('blocked', 'SecurityError');
      },
    });
    try {
      let app = await renderApp({ path: '/hives/m1' });
      expect(app.text()).toContain('Volk 1');
      app = await renderApp({ path: '/hives/m1/split?resume=1' });
      await type(field(app.container, 'Brutzarge 1'), '1');
      await click(button(app.container, 'Später'));
      expect(app.path()).toBe('/hives/m1/split?resume=1');
      expect(app.text()).toContain('Dieser Browser kann nichts merken.');
      expect(signIn()).toBe('redirecting');
      clearLocalDrafts();
    } finally {
      if (original) Object.defineProperty(window, 'localStorage', original);
      else delete (window as { localStorage?: Storage }).localStorage;
    }
  });
});

describe('signing out', () => {
  const draft = { savedAt: new Date().toISOString(), step: 1 as const, frames: {}, newHiveName: 'x', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' as const };

  it('signIn() removes all split drafts, other keys stay', () => {
    saveSplitDraft('m1', draft);
    saveSplitDraft('m2', draft);
    window.localStorage.setItem('imkerei.split-draft.v0.alt', '{}');
    window.localStorage.setItem('andere.app', '1');
    signIn();
    expect(Object.keys(window.localStorage).sort()).toEqual(['andere.app']);
  });

  it('a 401 of the module removes them before leaving', async () => {
    const server = new FakeServer().install();
    seed(server);
    saveSplitDraft('m1', draft);
    window.localStorage.setItem('andere.app', '1');
    server.fail['*'] = 401;
    await renderApp({ path: '/hives/m1' });
    expect(window.localStorage.getItem(KEY)).toBeNull();
    expect(window.localStorage.getItem('andere.app')).toBe('1');
  });
});

describe('SPLIT action', () => {
  it('shows the role, links the daughter and names the queen; no delete', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { newHiveId } = await makeSplit(server);
    const app = await renderApp({ path: '/hives/m1' });
    const list = section(app.container, 'Aktionen');
    expect(list.textContent).toContain('2 Rähmchen umgesetzt');
    expect(list.textContent).toContain('Ableger gebildet →');
    expect(list.textContent).toContain('Königin bleibt im Muttervolk');
    const link = [...list.querySelectorAll('a')].find((a) => a.textContent === 'Tochter');
    expect(link?.getAttribute('href')).toBe(`/hives/${newHiveId}`);
    expect(controls(list).filter((n) => /löschen/.test(n))).toEqual([]);
    expect(controls(list)).toContain('Ableger 2 Rähmchen umgesetzt bearbeiten');
    // The visible "Rückgängig" leads the name for screen readers.
    expect(button(list, 'Rückgängig').getAttribute('aria-label')).toBe('Rückgängig: Ableger 2 Rähmchen umgesetzt');

    // At the daughter: "Ableger von" with the mother.
    await click(link);
    const there = section(app.container, 'Aktionen');
    expect(there.textContent).toContain('Ableger von');
    expect([...there.querySelectorAll('a')].find((a) => a.textContent === 'Volk 1')?.getAttribute('href')).toBe('/hives/m1');
  });

  it('without a known other hive: no link and no "Rückgängig"', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.actions = [
      action({ id: 'x9', hiveId: 'm1', type: 'SPLIT', details: { type: 'SPLIT', splitId: 's9', role: 'NEW', counterpartHiveId: 'unbekannt', framesMoved: 3, queenDisposition: 'NEW_IS_QUEENLESS' } }),
    ];
    const app = await renderApp({ path: '/hives/m1' });
    const list = section(app.container, 'Aktionen');
    expect(list.textContent).toContain('Als Ableger entstanden');
    expect(list.textContent).toContain('Ableger ist weisellos');
    expect(list.querySelectorAll('a')).toHaveLength(0);
    server.actions[0]!.details = { ...server.actions[0]!.details!, counterpartHiveId: undefined };
    const again = await renderApp({ path: '/hives/m1' });
    expect(controls(section(again.container, 'Aktionen')).filter((n) => n.startsWith('Rückgängig'))).toEqual([]);
  });

  it('editing sends PUT with exactly type, date and notes; actions and hives load anew', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { newHiveId } = await makeSplit(server, { notes: 'alt' });
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Ableger 2 Rähmchen umgesetzt bearbeiten'));
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('Ableger bearbeiten');
    expect(field(d, 'Datum').value).toBe(localDay('2026-10-25T12:00:00.000Z'));
    expect(d.querySelectorAll('select')).toHaveLength(0);
    await type(field(d, 'Datum'), '2026-10-20');
    await type(field<HTMLTextAreaElement>(d, 'Notizen (optional)'), 'neu');
    await submit(d, 'Speichern');
    const put = server.sent.filter((s) => s.method === 'PUT');
    expect(put).toHaveLength(1);
    expect(put[0]!.body).toEqual({ type: 'SPLIT', date: toInstant('2026-10-20', localTime('2026-10-25T12:00:00.000Z')), notes: 'neu' });
    expect(document.querySelector('dialog[open]')).toBeNull();
    const calls = server.calls();
    const at = calls.findIndex((c) => c.startsWith('PUT /api/actions/'));
    expect(calls.slice(at)).toContain('GET /api/actions?hiveId=m1');
    expect(calls.slice(at)).toContain('GET /api/hives/m1');
    expect(server.hives.find((h) => h.id === newHiveId)?.installationDate).toBe(put[0]!.body!.date);
  });

  it('viewers see neither pen nor "Rückgängig"', async () => {
    const server = new FakeServer().install();
    seed(server);
    await makeSplit(server);
    server.apiaries[0]!.role = 'VIEWER';
    const app = await renderApp({ path: '/hives/m1' });
    const list = section(app.container, 'Aktionen');
    expect(list.textContent).toContain('Ableger gebildet →');
    expect(controls(list).filter((n) => /bearbeiten|Rückgängig/.test(n))).toEqual([]);
  });

  it('without network saving and "Rückgängig" are off and say why', async () => {
    const server = new FakeServer().install();
    seed(server);
    await makeSplit(server);
    const app = await renderApp({ path: '/hives/m1' });
    setOnline(false);
    await click(app.container);
    const undo = button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt') as HTMLButtonElement;
    expect(undo.disabled).toBe(true);
    expect(reason(undo)).toContain('Ohne Netz geht Speichern und Löschen nicht.');
    await click(button(app.container, 'Ableger 2 Rähmchen umgesetzt bearbeiten'));
    const save = dialog().querySelector<HTMLButtonElement>('button[type="submit"]')!;
    expect(save.disabled).toBe(true);
    expect(reason(save)).toContain('Ohne Netz geht Speichern und Löschen nicht.');
  });
});

describe('undoing a split', () => {
  it('asks with the focus on "Abbrechen" and sends DELETE at the mother', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { splitId, newHiveId } = await makeSplit(server);
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    const d = dialog();
    expect(d.textContent).toContain('Die 2 Rähmchen gehen auf die unterste Brutzarge des Muttervolks zurück, der Ableger wird mit seinen Zargen gelöscht.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Rückgängig machen'));
    expect(server.calls()).toContain(`DELETE /api/hives/m1/splits/${splitId}`);
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(server.hives.some((h) => h.id === newHiveId)).toBe(false);
    expect(server.hives[0]!.boxes!.find((b) => b.id === 'b-low')?.frameCount).toBe(6);
    expect(app.path()).toBe('/hives/m1');
    expect(section(app.container, 'Aktionen').textContent).not.toContain('Ableger gebildet');
  });

  it('on 409 an owner may undo anyway with force=true', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { splitId, newHiveId } = await makeSplit(server);
    server.inspections = [inspection({ id: 'i9', hiveId: newHiveId })];
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('Der Ableger wurde schon bearbeitet');
    expect([...d.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['Er hat schon Durchsichten.']);
    expect(d.textContent).toContain('Rückgängig löscht ihn dann mit allem endgültig.');
    expect(d.textContent).not.toContain('server text');
    expect(reason(d)).toContain('Er hat schon Durchsichten.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Trotzdem rückgängig'));
    expect(server.calls()).toContain(`DELETE /api/hives/m1/splits/${splitId}?force=true`);
    expect(server.hives.some((h) => h.id === newHiveId)).toBe(false);
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('a corrected date of the split counts as a change of the daughter, with its time', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { splitId } = await makeSplit(server);
    const half = server.actions.find((a) => a.details?.splitId === splitId)!;
    await server.fetch(`/api/actions/${half.id}`, { method: 'PUT', body: JSON.stringify({ date: '2026-10-24T12:00:00.000Z' }) });
    const at = formatDateTime(server.splits[splitId]!.changedAt!, 'de');
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    expect([...dialog().querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      `Er wurde am ${at} geändert, etwa der Name oder das Datum des Ablegers.`,
    ]);
  });

  it('without reasons in the answer it says one general sentence', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { splitId } = await makeSplit(server);
    const app = await renderApp({ path: '/hives/m1', language: 'en' });
    server.fail[`DELETE /api/hives/m1/splits/${splitId}`] = 409;
    await click(button(app.container, 'Undo: Split 2 frames moved'));
    await click(button(dialog(), 'Undo'));
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('The split has been worked on');
    expect(d.querySelectorAll('li')).toHaveLength(0);
    expect(d.textContent).toContain('It already has records of its own.');
    expect(d.textContent).toContain('Undoing deletes it with everything for good.');
  });

  it('on 409 an editor only gets the note and "Schließen", without a second call', async () => {
    const server = new FakeServer().install();
    seed(server, 'EDITOR');
    server.keepers = { a1: 'jemand' };
    const { newHiveId } = await makeSplit(server);
    server.inspections = [inspection({ id: 'i9', hiveId: newHiveId })];
    server.quickChecks = [{ id: 'q9', hiveId: newHiveId, apiaryId: 'a1', date: '2026-10-26T08:00:00.000Z', note: null, tags: ['calm'], createdByUserName: 'Bernd' }];
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    const d = dialog();
    expect([...d.querySelectorAll('li')].map((li) => li.textContent)).toEqual(['Er hat schon Durchsichten.', 'Er hat schon Schnellkontrollen.']);
    expect(d.textContent).toContain('Trotzdem zurücknehmen kann nur die Halterin oder der Halter des Stands.');
    expect(reason(d)).toContain('Er hat schon Schnellkontrollen.');
    expect(queryButton(d, 'Trotzdem rückgängig')).toBeUndefined();
    expect(document.activeElement?.textContent).toBe('Schließen');
    await click(button(d, 'Schließen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(server.calls().filter((c) => c.startsWith('DELETE'))).toHaveLength(1);
    expect(server.hives.some((h) => h.id === newHiveId)).toBe(true);
  });

  it('on 409 names the varroa counts and the queen of the daughter, as the module does', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { newHiveId } = await makeSplit(server);
    server.varroaCounts = [
      {
        id: 'v9',
        hiveId: newHiveId,
        apiaryId: 'a1',
        method: 'NATURAL_FALL',
        date: '2026-10-26',
        boardInsertedAt: '2026-10-23',
        days: 3,
        mites: 6,
        beeGrams: null,
        value: 2,
        note: null,
        createdAt: '2026-10-26T08:00:00.000Z',
        updatedAt: '2026-10-26T08:00:00.000Z',
        createdByUserName: 'Bernd',
        canDelete: true,
      },
    ];
    server.addQueen(newHiveId);
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    expect([...dialog().querySelectorAll('li')].map((li) => li.textContent)).toEqual([
      'Er hat schon Varroa-Zählungen.',
      'In ihm ist schon eine andere Königin eingetragen.',
    ]);
    expect(server.hives.some((h) => h.id === newHiveId)).toBe(true);
  });

  it('a queen the split moved into the daughter is no reason', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.addQueen('m1');
    const { splitId, newHiveId } = await makeSplit(server, { queenDisposition: 'MOVED_TO_NEW' });
    expect(server.queens[0]!.hiveId).toBe(newHiveId);
    const app = await renderApp({ path: '/hives/m1' });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    expect(server.calls()).toContain(`DELETE /api/hives/m1/splits/${splitId}`);
    expect(server.hives.some((h) => h.id === newHiveId)).toBe(false);
  });

  it('at the daughter goes to the mother afterwards', async () => {
    const server = new FakeServer().install();
    seed(server);
    const { splitId, newHiveId } = await makeSplit(server);
    const app = await renderApp({ path: `/hives/${newHiveId}` });
    await click(button(app.container, 'Rückgängig: Ableger 2 Rähmchen umgesetzt'));
    await click(button(dialog(), 'Rückgängig machen'));
    expect(server.calls()).toContain(`DELETE /api/hives/m1/splits/${splitId}`);
    expect(app.path()).toBe('/hives/m1');
    expect(app.text()).toContain('Volk 1');
    expect(app.text()).not.toContain('Nicht gefunden');
  });
});

describe('splitConflictOf', () => {
  it.each([
    ['no body', undefined, { reasons: [] }],
    ['no reasons', { statusCode: 409 }, { reasons: [] }],
    ['reasons not a list', { reasons: 'inspections' }, { reasons: [] }],
    [
      'the order of the module, unknown ones left out',
      { reasons: ['daughterChanged', 'nonsense', 'batches'], daughterChangedAt: '2026-10-26T08:30:00.000Z' },
      { reasons: ['batches', 'daughterChanged'], daughterChangedAt: '2026-10-26T08:30:00.000Z' },
    ],
    ['a stamp only with daughterChanged', { reasons: ['actions'], daughterChangedAt: '2026-10-26T08:30:00.000Z' }, { reasons: ['actions'] }],
    ['no broken stamp', { reasons: ['daughterChanged'], daughterChangedAt: 'gestern' }, { reasons: ['daughterChanged'] }],
  ])('%s', (_, body, want) => {
    expect(splitConflictOf(body)).toEqual(want);
  });
});

describe('split texts', () => {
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
      seed(server);
      const { newHiveId } = await makeSplit(server);
      saveSplitDraft('m1', { savedAt: new Date().toISOString(), step: 1, frames: { 'b-gone': 1 }, newHiveName: 'x', day: '2026-10-01', apiaryId: 'a1', queenDisposition: '' });
      const app = await renderApp({ path: '/hives/m1/split?resume=1', language, i18nOptions });
      const go = async () => {
        const b = app.container.querySelector<HTMLButtonElement>('button[type="submit"]')!;
        await click(b);
      };
      // Every error of every step, then every step and the summary.
      await go();
      await type(app.container.querySelector('input')!, '1');
      await go();
      await type(app.container.querySelector('input')!, '');
      await go();
      await type(app.container.querySelector('input')!, 'x');
      await go();
      await go();
      await click(app.container.querySelector('input[type="radio"]'));
      await go();
      server.fail['POST /api/hives/m1/split'] = 403;
      await go();
      server.fail['POST /api/hives/m1/split'] = 404;
      await go();
      server.fail['POST /api/hives/m1/split'] = 500;
      await go();
      setOnline(false);
      await click(app.container);
      setOnline(true);
      await renderApp({ path: '/hives/m1', language, i18nOptions });
      server.inspections = [inspection({ id: 'i9', hiveId: newHiveId })];
      server.apiaries[0]!.role = 'EDITOR';
      server.keepers = { a1: 'jemand' };
      const d = await renderApp({ path: `/hives/${newHiveId}`, language, i18nOptions });
      for (const b of d.container.querySelectorAll<HTMLButtonElement>('section button')) {
        if (b.closest('dialog')) continue;
        await click(b);
        const open = document.querySelector('dialog[open]');
        const confirm = open?.querySelectorAll<HTMLButtonElement>('button')[1];
        if (confirm) await click(confirm);
        const close = document.querySelector('dialog[open]')?.querySelector<HTMLButtonElement>('button');
        if (close) await click(close);
      }
      server.hives[0]!.boxes = [];
      await renderApp({ path: '/hives/m1', language, i18nOptions });
      await renderApp({ path: '/hives/m1/split', language, i18nOptions });
      expect(missing).toEqual([]);
    }, 30_000);
  }
});
