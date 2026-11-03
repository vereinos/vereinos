import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { apiary, EMPTY_OBSERVATIONS, FakeServer, hive, inspection } from './test/fake-server';
import { button, click, field, flush, renderApp, submit, type } from './test/helpers';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };
process.env.TZ = 'Europe/Berlin';

/** Tuesday 3 November 2026, 10:00 local. */
const NOW = new Date('2026-11-03T09:00:00.000Z');
const BASE = '2026-11-01T08:00:00.000Z';
const WEEKLY = { inspection: { frequencyDays: 7, calendarEnabled: true } };

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

/** Rounds rather than time: Date is fake here. */
async function until(check: () => boolean, rounds = 80) {
  for (let i = 0; i < rounds; i++) {
    if (check()) return;
    await flush();
  }
  throw new Error('condition not met');
}

/** Planned for today. */
const PLAN = inspection({
  id: 'p1',
  date: '2026-11-03T11:00:00.000Z',
  isAllDay: true,
  status: 'SCHEDULED',
  updatedAt: BASE,
  observations: { ...EMPTY_OBSERVATIONS, additionalObservations: [], reminderObservations: [] },
});

function seed(server: FakeServer) {
  server.apiaries = [apiary()];
  server.hives = [hive({ settings: WEEKLY })];
  server.inspections = [structuredClone(PLAN)];
  return server;
}

function section(root: ParentNode, heading: string): HTMLElement | undefined {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  return h?.closest('section') ?? undefined;
}

/** The names of the buttons of a form, in the order of the page. */
const buttons = (root: ParentNode) => [...root.querySelectorAll('button')].map((b) => b.textContent?.trim());

describe('the day form', () => {
  it('in the card "Nächste Durchsicht planen": "Planen" before "Jetzt nicht", a past day is refused', async () => {
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/hives/h1', state: { planNext: { day: '2026-11-03', recorded: 'p1' } } });
    await until(() => !!section(app.container, 'Nächste Durchsicht planen'));
    const card = section(app.container, 'Nächste Durchsicht planen')!;
    expect(document.activeElement).toBe(card.querySelector('h2'));
    expect(buttons(card)).toEqual(['Planen', 'Jetzt nicht']);
    expect(card.querySelector('button[type="submit"] svg')).not.toBeNull();
    expect(card.querySelector('textarea')).toBeNull();
    await type(field(card, 'Datum'), '2026-11-02');
    await submit(card, 'Planen');
    expect(card.textContent).toContain('Bitte heute oder einen späteren Tag wählen.');
    expect(server.sent.filter((s) => s.method === 'POST')).toEqual([]);
  });

  it('in the dialog "Durchsicht planen": "Abbrechen" before the submit button, with the note', async () => {
    seed(new FakeServer().install());
    const app = await renderApp({ path: '/hives/h1' });
    await until(() => !!section(app.container, 'Geplante Durchsichten'));
    await click(button(section(app.container, 'Geplante Durchsichten')!, 'Durchsicht planen'));
    const d = document.querySelector<HTMLDialogElement>('dialog[open]')!;
    expect(buttons(d)).toEqual(['Abbrechen', 'Durchsicht planen']);
    expect(d.querySelector('textarea')).not.toBeNull();
  });
});

describe('saving a planned inspection with network', () => {
  it('"Durchsicht erfassen" sends ifOpen and ifUpdatedAt', async () => {
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/p1/record' });
    await until(() => !!app.container.querySelector('textarea'));
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/hives/h1');
    expect(server.lastBody('PATCH', '/api/inspections/p1')).toMatchObject({ status: 'COMPLETED', ifOpen: true, ifUpdatedAt: BASE });
  });

  it('editing sends ifUpdatedAt without ifOpen', async () => {
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/p1/edit' });
    await until(() => !!app.container.querySelector('textarea'));
    await submit(app.container, 'Speichern');
    await until(() => app.path() === '/inspections/p1');
    const body = server.lastBody('PATCH', '/api/inspections/p1');
    expect(body).toMatchObject({ ifUpdatedAt: BASE });
    expect(body).not.toHaveProperty('ifOpen');
  });

  it('completed elsewhere meanwhile: 409, the form stays with the message, no navigation', async () => {
    const server = seed(new FakeServer().install());
    const app = await renderApp({ path: '/inspections/p1/record' });
    await until(() => !!app.container.querySelector('textarea'));
    // Completed elsewhere in a way that leaves updatedAt as it was: only ifOpen notices.
    Object.assign(server.inspections[0]!, { status: 'COMPLETED', notes: 'Von jemand anderem' });
    await submit(app.container, 'Speichern');
    await until(() => !!app.container.querySelector('[role="alert"]'));
    expect(app.container.querySelector('[role="alert"]')?.textContent).toBe('Das ging nicht, weil sich gerade etwas geändert hat. Bitte lade die Seite neu.');
    expect(app.path()).toBe('/inspections/p1/record');
    expect(app.container.querySelector('textarea')).not.toBeNull();
    expect(server.inspections[0]!.notes).toBe('Von jemand anderem');
  });
});
