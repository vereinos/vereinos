import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { saveApiaries, saveHives } from './lib/offline';
import { listCommands, queueState } from './lib/queue';
import { apiary, defaultVarroaThresholds, FakeServer, hive, ME } from './test/fake-server';
import { bindTab, button, click, field, flush, queryButton, renderApp, submit, type, unmountAll, until } from './test/helpers';
import { setOnline } from './test/setup';
import { type Me, RIGHT_HELP } from './types';
import type { VarroaCount, VarroaStatus } from './types/varroa';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Monday 20 July 2026, 10:00 local. */
const NOW = new Date('2026-07-20T08:00:00.000Z');
const BEFORE = new Date(NOW.getTime() - 60 * 60_000);

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
  try {
    window.localStorage.clear();
  } catch {
    // no storage
  }
});
afterEach(() => {
  vi.useRealTimers();
});

const HIVES = [hive({ id: 'h1', name: 'Volk 1' }), hive({ id: 'h2', name: 'Volk 2' })];

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = HIVES.map((h) => ({ ...h }));
}

function dialog(): HTMLDialogElement {
  const all = [...document.querySelectorAll<HTMLDialogElement>('dialog[open]')];
  const d = all[all.length - 1];
  if (!d) throw new Error('no open dialog');
  return d;
}

const status = (root: ParentNode) => [...root.querySelectorAll('[role="status"]')].map((e) => e.textContent ?? '').join(' ');

/** How often the list of the hive shows a count with this text. */
const shownTimes = (root: ParentNode, text: string) => [...root.querySelectorAll('li')].filter((li) => li.textContent?.includes(text)).length;

const FALL_7 = 'Natürlicher Milbenfall (Windel): 7 Milben je Tag';

function count(over: Partial<VarroaCount>): VarroaCount {
  return {
    id: 'c1',
    hiveId: 'h1',
    apiaryId: 'a1',
    method: 'NATURAL_FALL',
    date: '2026-07-10',
    boardInsertedAt: '2026-07-07',
    days: 3,
    mites: 12,
    beeGrams: null,
    value: 4,
    note: null,
    createdAt: '2026-07-10T10:00:00.000Z',
    updatedAt: '2026-07-10T10:00:00.000Z',
    createdByUserName: 'Anna Imkerin',
    canDelete: true,
    ...over,
  };
}

const NEEDED: VarroaStatus = {
  hiveId: 'h1',
  apiaryId: 'a1',
  countId: 'c2',
  date: '2026-07-18',
  method: 'NATURAL_FALL',
  value: 12,
  threshold: 10,
  treatmentNeeded: true,
};

describe('the varroa count', () => {
  it('shows the result with the threshold of the month and saves the count', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Zählung erfassen'));
    expect(app.text()).toContain('Noch keine Zählung an diesem Volk.');
    await click(button(app.container, 'Zählung erfassen'));
    const d = dialog();
    expect(field(d, 'Tage auf der Windel').value).toBe('3');
    expect(field(d, 'Gezählte Milben').getAttribute('inputmode')).toBe('numeric');
    expect(button(d, 'Milbenfall').getAttribute('aria-pressed')).toBe('true');
    await type(field(d, 'Gezählte Milben'), '36');
    await until(() => d.textContent?.includes('12 Milben je Tag') === true);
    expect(d.textContent).toContain('Schwelle im Juli: 10 Milben je Tag');
    expect(d.textContent).toContain('Über der Schwelle: Behandlung nötig');
    await submit(d, 'Speichern');
    await until(() => status(app.container).includes('Die Zählung an Volk 1 ist gespeichert.'));
    expect(server.varroaCounts.map((c) => [c.hiveId, c.method, c.date, c.boardInsertedAt, c.mites])).toEqual([
      ['h1', 'NATURAL_FALL', '2026-07-20', '2026-07-17', 36],
    ]);
    await until(() => shownTimes(app.container, 'Natürlicher Milbenfall (Windel): 12 Milben je Tag') === 1);
  });

  it('asks for whole numbers in their bounds and takes grams for a sample', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Zählung erfassen'));
    await click(button(app.container, 'Zählung erfassen'));
    const d = dialog();
    await type(field(d, 'Tage auf der Windel'), '31');
    await submit(d, 'Speichern');
    expect(d.textContent).toContain('Bitte eine ganze Zahl von 1 bis 30 eingeben.');
    expect(d.textContent).toContain('Bitte eine ganze Zahl von 0 bis 100.000 eingeben.');
    await click(button(d, 'Puderzucker'));
    await type(field(d, 'Bienen in der Probe in g'), '50');
    await type(field(d, 'Gezählte Milben'), '6');
    await until(() => d.textContent?.includes('1,2 Milben je 10 g, etwa 1,2 % Befall') === true);
    expect(d.textContent).toContain('Nicht über der Schwelle');
    await submit(d, 'Speichern');
    await until(() => server.varroaCounts.length === 1);
    expect(server.varroaCounts[0]).toMatchObject({ method: 'SUGAR_ROLL', beeGrams: 50, boardInsertedAt: null, mites: 6 });
    expect(server.sent.filter((s) => s.path === '/api/varroa-counts').length).toBe(1);
  });

  it('opens from the quick check next to "Varroa vorhanden"', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Schnellkontrolle'));
    await click(button(app.container, 'Schnellkontrolle'));
    await click(button(dialog(), 'Milben zählen'));
    await until(() => dialog().textContent?.includes('Varroa-Zählung: Volk 1') === true);
  });
});

describe('the hive page', () => {
  it('"Behandlung eintragen" opens a new inspection with the dialog of a treatment; without the state none opens', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaCounts = [count({ id: 'c2', date: '2026-07-18', boardInsertedAt: '2026-07-15', mites: 36, value: 12 })];
    server.varroaStatus = [NEEDED];
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => [...app.container.querySelectorAll('a')].some((a) => a.textContent === 'Behandlung eintragen'));
    await click([...app.container.querySelectorAll('a')].find((a) => a.textContent === 'Behandlung eintragen'));
    await until(() => app.path() === '/hives/h1/inspections/create' && document.querySelector('dialog[open]') !== null);
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('Aktion erfassen');
    expect(field<HTMLSelectElement>(d, 'Art').value).toBe('TREATMENT');
    // Cancelling leaves the empty inspection.
    await click(button(d, 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(app.path()).toBe('/hives/h1/inspections/create');
    expect(app.text()).toContain('Noch keine Aktionen');
    unmountAll();

    const plain = await renderApp({ path: '/hives/h1/inspections/create' });
    await until(() => !!queryButton(plain.container, 'Speichern'));
    expect(document.querySelectorAll('dialog[open]')).toHaveLength(0);
  });

  it('ignores an unknown action in the router state', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1/inspections/create', state: { action: 'FEEDING' } });
    await until(() => !!queryButton(app.container, 'Speichern'));
    expect(document.querySelector('dialog[open]')).toBeNull();
  });

  it('shows the course and the list, the hint while the status says so, and deletes', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaCounts = [
      count({ id: 'c1' }),
      count({ id: 'c2', date: '2026-07-18', boardInsertedAt: '2026-07-15', mites: 36, value: 12, createdAt: '2026-07-18T10:00:00.000Z' }),
      count({ id: 'c3', method: 'SUGAR_ROLL', date: '2026-07-19', boardInsertedAt: null, days: null, beeGrams: 50, mites: 6, value: 1.2, createdAt: '2026-07-19T10:00:00.000Z', canDelete: false }),
    ];
    server.varroaStatus = [NEEDED];
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => app.text().includes('Zählungen'));
    const chart = app.container.querySelector('svg[role="img"]');
    expect(chart?.querySelector('title')?.textContent).toBe('Verlauf');
    expect(chart?.querySelector('desc')?.textContent).toContain('3 Zählungen.');
    expect(app.text()).toContain('Milben je Tag');
    expect(app.text()).toContain('Milben je 10 g');
    expect(shownTimes(app.container, 'Natürlicher Milbenfall (Windel): 12 Milben je Tag')).toBe(1);
    expect(shownTimes(app.container, 'Puderzuckerprobe: 1,2 Milben je 10 g')).toBe(1);
    await until(() => app.text().includes('Die letzte Zählung vom 18.07.2026 liegt mit 12 Milben je Tag über der Schwelle von 10.'));
    const record = [...app.container.querySelectorAll('a')].find((a) => a.textContent === 'Behandlung eintragen');
    expect(record?.getAttribute('href')).toBe('/hives/h1/inspections/create');
    // A helper's own counts only; this one is the keeper's.
    expect(queryButton(app.container, 'Zählung vom 19.07.2026 löschen')).toBeUndefined();
    await click(button(app.container, 'Zählung vom 10.07.2026 löschen'));
    await click(button(dialog(), 'Löschen'));
    await until(() => server.varroaCounts.length === 2);
    expect(server.varroaCounts.map((c) => c.id)).toEqual(['c2', 'c3']);
  });

  it('shows "Behandlung nötig" at the hive in the list, at the apiary, on the overview', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaStatus = [NEEDED, { ...NEEDED, hiveId: 'h2', treatmentNeeded: false, value: 3 }];
    const badges = (root: ParentNode) =>
      [...root.querySelectorAll('[data-slot="badge"]')].filter((b) => b.textContent === 'Behandlung nötig').length;
    let app = await renderApp({ path: '/hives' });
    await until(() => badges(app.container) === 1);
    const row = [...app.container.querySelectorAll('li')].find((li) => li.textContent?.includes('Behandlung nötig'));
    expect(row?.textContent).toContain('Volk 1');
    app = await renderApp({ path: '/apiaries/a1' });
    await until(() => badges(app.container) === 1);
    app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Behandlung nötig: Volk 1 (Garten am Bach), Zählung vom 18.07.2026'));
    const link = [...app.container.querySelectorAll('a')].find((a) => a.textContent?.startsWith('Behandlung nötig: Volk 1'));
    expect(link?.getAttribute('href')).toBe('/hives/h1');
  });

  it('shows "Behandlung nötig" on "Heute" of a helper', async () => {
    const server = new FakeServer().install();
    const tom: Me = { ...ME, name: 'Tom Gartenfreund', rights: [RIGHT_HELP], account: 'sub-tom' };
    server.me = tom;
    server.apiaries = [apiary({ role: 'EDITOR', isShared: true, ownerName: 'Anna Imkerin' })];
    server.hives = HIVES.map((h) => ({ ...h }));
    server.varroaStatus = [NEEDED];
    const app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Heute') && !!app.container.querySelector('[data-slot="badge"]'));
    await until(() => [...app.container.querySelectorAll('a')].some((a) => a.getAttribute('href') === '/hives/h1' && a.textContent === 'Volk 1'));
    expect([...app.container.querySelectorAll('[data-slot="badge"]')].map((b) => b.textContent)).toContain('Behandlung nötig');
  });
});

describe('without network', () => {
  it('a count waits in the queue as varroaCount.create, shows as unsent, goes when the network is back and shows once', async () => {
    await bindTab(ME, BEFORE);
    await saveApiaries({ apiaries: [apiary()], pendingMemberships: 0 }, BEFORE);
    await saveHives('a1', HIVES, BEFORE);
    const server = new FakeServer().install();
    seed(server);
    server.fail['*'] = 0;
    setOnline(false);
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!queryButton(app.container, 'Zählung erfassen'));
    // The banner names the counts among what saves on the device.
    expect(app.text()).toContain('Schnellkontrollen, Varroa-Zählungen, Aktionen am Volk, Ernte-Entwürfe, geplante Durchsichten');
    await click(button(app.container, 'Zählung erfassen'));
    await type(field(dialog(), 'Gezählte Milben'), '21');
    expect(dialog().textContent).toContain('Die Schwelle ist ohne Netz nicht bekannt.');
    await submit(dialog(), 'Speichern');
    await until(() => status(app.container).includes('Die Zählung an Volk 1 ist auf dem Gerät gespeichert'));
    const entries = await listCommands();
    expect(entries.map((e) => [e.kind, e.hiveId, e.label])).toEqual([['varroaCount.create', 'h1', { hiveName: 'Volk 1', apiaryName: 'Garten am Bach' }]]);
    expect(server.sent).toEqual([]);
    await until(() => shownTimes(app.container, FALL_7) === 1);
    expect([...app.container.querySelectorAll('li')].find((li) => li.textContent?.includes(FALL_7))?.textContent).toContain('nicht gesendet');

    delete server.fail['*'];
    setOnline(true);
    await until(() => queueState().entries.length === 0);
    expect(server.sent.map((s) => `${s.method} ${s.path}`)).toEqual(['POST /api/varroa-counts']);
    expect(server.varroaCounts.map((c) => [c.id, c.mites])).toEqual([[entries[0]!.body.id, 21]]);
    await until(() => shownTimes(app.container, FALL_7) === 1 && !app.text().includes('nicht gesendet'));
    for (let i = 0; i < 5; i++) await flush();
    expect(shownTimes(app.container, FALL_7)).toBe(1);
  });
});

describe('the thresholds page', () => {
  const input = (root: ParentNode, label: string) => {
    const el = root.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
    if (!el) throw new Error(`no input ${label}`);
    return el;
  };

  it('shows the defaults to check, saving hides the hint, the reset brings them back', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaThresholds = defaultVarroaThresholds();
    const app = await renderApp({ path: '/varroa-thresholds' });
    await until(() => app.text().includes('Vorgaben bitte prüfen'));
    const marks = () => app.text().split('Vorgabe – bitte prüfen').length - 1;
    // Once in the card, not at every month.
    expect(marks()).toBe(1);
    expect(input(app.container, 'Milbenfall je Tag im Juli').value).toBe('10');
    expect(input(app.container, 'Milbenfall je Tag im April').value).toBe('');
    expect(input(app.container, 'Milben je 10 g im Juni').value).toBe('3');
    await type(input(app.container, 'Milbenfall je Tag im Juli'), 'acht');
    await submit(app.container, 'Speichern');
    expect(app.text()).toContain('Bitte eine Zahl von 0 bis 1000 eingeben oder das Feld leer lassen.');
    expect(server.sent).toEqual([]);
    await type(input(app.container, 'Milbenfall je Tag im Juli'), '8');
    await submit(app.container, 'Speichern');
    await until(() => status(app.container).includes('Gespeichert. Die Schwellen gelten jetzt als geprüft.'));
    expect(marks()).toBe(0);
    const put = server.sent.find((s) => s.method === 'PUT')!;
    const months = (put.body as unknown as { months: { month: number; fallPerDay: number | null; per10g: number | null }[] }).months;
    expect(months).toHaveLength(12);
    expect(months[6]).toEqual({ month: 7, fallPerDay: 8, per10g: 3 });
    expect(months[3]).toEqual({ month: 4, fallPerDay: null, per10g: null });

    await click(button(app.container, 'Auf Vorgaben zurücksetzen'));
    await click(button(dialog(), 'Auf Vorgaben zurücksetzen'));
    await until(() => marks() === 1);
    expect(input(app.container, 'Milbenfall je Tag im Juli').value).toBe('10');
  });

  it('"Später" keeps the hint on the overview, "Jetzt nicht" puts it away', async () => {
    const server = new FakeServer().install();
    seed(server);
    server.varroaThresholds = defaultVarroaThresholds();
    let app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Varroa-Schwellen: Vorgaben bitte prüfen'));
    app = await renderApp({ path: '/varroa-thresholds' });
    await until(() => !!queryButton(app.container, 'Später'));
    await click(button(app.container, 'Später'));
    expect(queryButton(app.container, 'Später')).toBeUndefined();
    // Without the card the page still says once that the values are defaults.
    expect(app.text().split('Vorgabe – bitte prüfen').length - 1).toBe(1);
    app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Varroa-Schwellen: Vorgaben bitte prüfen'));
    app = await renderApp({ path: '/varroa-thresholds' });
    await until(() => !!queryButton(app.container, 'Jetzt nicht'));
    await click(button(app.container, 'Jetzt nicht'));
    app = await renderApp({ path: '/' });
    await until(() => app.text().includes('Hinweise') && !app.text().includes('Lädt'));
    for (let i = 0; i < 5; i++) await flush();
    expect(app.text()).not.toContain('Varroa-Schwellen: Vorgaben bitte prüfen');
    // The page stays in reach from the stock.
    app = await renderApp({ path: '/inventory' });
    await until(() => !!queryButton(app.container, 'Varroa-Schwellen'));
    expect(button(app.container, 'Varroa-Schwellen').getAttribute('href')).toBe('/varroa-thresholds');
  });
});
