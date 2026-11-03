import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { apiary, FakeServer, hive, inspection, UUID_V4 } from './test/fake-server';
import { button, click, field, flush, queryButton, renderApp, submit, type } from './test/helpers';
import { setOnline } from './test/setup';
import type { ApiaryRole, Hive, Inspection } from './types';

// Node without @types/node in this package.
declare const process: { env: Record<string, string | undefined> };

// The local day decides, in the time zone of the device.
process.env.TZ = 'Europe/Berlin';

/** Saturday 31 October 2026, 10:00 local. */
const NOW = new Date('2026-10-31T09:00:00Z');

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  vi.useRealTimers();
});

function dialog(): HTMLDialogElement {
  const d = document.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

function reason(el: Element) {
  const id = el.getAttribute('aria-describedby');
  return id ? id.split(' ').map((x) => document.getElementById(x)?.textContent ?? '').join(' ') : undefined;
}

function section(root: ParentNode, heading: string): HTMLElement {
  const h = [...root.querySelectorAll('h2')].find((e) => e.textContent?.trim() === heading);
  if (!h) throw new Error(`no section "${heading}"`);
  return h.closest('section')!;
}

/** The list under a group heading (h3), or undefined without that group. */
function group(root: ParentNode, heading: string): HTMLUListElement | undefined {
  const h = [...root.querySelectorAll('h3')].find((e) => e.textContent?.trim() === heading);
  return h ? (document.querySelector<HTMLUListElement>(`ul[aria-labelledby="${h.id}"]`) ?? undefined) : undefined;
}

/** A button or link whose accessible name starts with prefix. */
function named(root: ParentNode, prefix: string): HTMLElement {
  const b = [...root.querySelectorAll<HTMLElement>('button, a')].find((e) => e.getAttribute('aria-label')?.startsWith(prefix));
  if (!b) throw new Error(`no control "${prefix}…"`);
  return b;
}

const planned = (app: { container: HTMLElement }) => section(app.container, 'Geplante Durchsichten');

function seed(server: FakeServer, over: { hive?: Partial<Hive>; role?: ApiaryRole; inspections?: Inspection[] } = {}) {
  server.apiaries = [apiary({ role: over.role ?? 'OWNER' })];
  server.hives = [hive(over.hive)];
  server.inspections = over.inspections ?? [];
}

describe('planning at the hive', () => {
  it('suggests the last inspection plus the frequency and plans it as SCHEDULED, all day', async () => {
    const server = new FakeServer().install();
    seed(server, {
      hive: { lastInspectionDate: '2026-10-28T11:00:00Z', settings: { inspection: { frequencyDays: 7, calendarEnabled: true } } },
      inspections: [inspection({ id: 'i0', date: '2026-10-28T11:00:00Z' })],
    });
    const app = await renderApp({ path: '/hives/h1' });
    expect(planned(app).textContent).toContain('Keine Durchsicht geplant.');
    expect(planned(app).textContent).toContain('Durchsicht alle 7 Tage');

    await click(button(planned(app), 'Durchsicht planen'));
    const d = dialog();
    expect(d.querySelector('h2')?.textContent).toBe('Durchsicht planen: Volk 1');
    const day = field(d, 'Datum');
    expect(document.activeElement).toBe(day);
    expect(day.value).toBe('2026-11-04');
    expect(day.type).toBe('date');
    expect(d.textContent).toContain('Vorschlag: 7 Tage nach der letzten Durchsicht');
    await submit(d, 'Durchsicht planen');
    expect(server.lastBody('POST', '/api/inspections')).toEqual({
      id: expect.stringMatching(UUID_V4),
      hiveId: 'h1',
      date: '2026-11-04T11:00:00.000Z',
      isAllDay: true,
      status: 'SCHEDULED',
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(group(planned(app), 'Demnächst')?.textContent).toContain('04.11.2026');
    expect(group(planned(app), 'Heute')).toBeUndefined();

    // Today, with a note.
    await click(button(planned(app), 'Durchsicht planen'));
    await type(field(dialog(), 'Datum'), '2026-10-31');
    await type(field<HTMLTextAreaElement>(dialog(), 'Notiz (optional)'), '  Weiselzellen prüfen ');
    await submit(dialog(), 'Durchsicht planen');
    expect(server.lastBody('POST', '/api/inspections')).toEqual({
      id: expect.stringMatching(UUID_V4),
      hiveId: 'h1',
      date: '2026-10-31T11:00:00.000Z',
      isAllDay: true,
      status: 'SCHEDULED',
      notes: 'Weiselzellen prüfen',
    });
    const today = group(planned(app), 'Heute');
    expect(today?.textContent).toContain('31.10.2026');
    expect(today?.textContent).toContain('Weiselzellen prüfen');
  });

  it('suggests today without a last inspection, and when the next one is overdue', async () => {
    let server = new FakeServer().install();
    seed(server);
    let app = await renderApp({ path: '/hives/h1' });
    await click(button(planned(app), 'Durchsicht planen'));
    expect(field(dialog(), 'Datum').value).toBe('2026-10-31');
    expect(dialog().textContent).toContain('Vorschlag: heute, es gibt noch keine Durchsicht.');
    await click(button(dialog(), 'Abbrechen'));
    expect(document.querySelector('dialog[open]')).toBeNull();

    server = new FakeServer().install();
    seed(server, { hive: { lastInspectionDate: '2026-10-10T11:00:00Z' } });
    app = await renderApp({ path: '/hives/h1' });
    await click(button(planned(app), 'Durchsicht planen'));
    expect(field(dialog(), 'Datum').value).toBe('2026-10-31');
    expect(dialog().textContent).toContain('Vorschlag: heute, die nächste Durchsicht war am 17.10.2026 fällig.');
  });

  it('refuses a day before today and shows a 400 in the dialog, which stays open', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(planned(app), 'Durchsicht planen'));
    await type(field(dialog(), 'Datum'), '2026-10-30');
    await submit(dialog(), 'Durchsicht planen');
    expect(dialog().textContent).toContain('Bitte heute oder einen späteren Tag wählen.');
    expect(field(dialog(), 'Datum').getAttribute('aria-invalid')).toBe('true');
    expect(dialog().querySelector('fieldset[aria-invalid]')).toBeNull();
    expect(server.sent).toEqual([]);

    server.fail['POST /api/inspections'] = 400;
    await type(field(dialog(), 'Datum'), '2026-11-02');
    await submit(dialog(), 'Durchsicht planen');
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Die Angaben passen so nicht. Bitte prüfe die Felder.');
    expect(app.text()).not.toContain('server text');
    // The page shows no error of its own.
    expect(planned(app).querySelector(':scope > [role="alert"]')).toBeNull();
  });

  it('reschedules an overdue inspection with its time as SCHEDULED; it changes group', async () => {
    const server = new FakeServer().install();
    seed(server, {
      inspections: [
        // 09:30 local.
        inspection({ id: 'i1', date: '2026-10-27T08:30:00.000Z', isAllDay: false, status: 'OVERDUE' }),
        inspection({ id: 'i2', date: '2026-11-03T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
      ],
    });
    const app = await renderApp({ path: '/hives/h1' });
    expect(group(planned(app), 'Überfällig')?.textContent).toContain('27.10.2026, 09:30');
    expect(group(planned(app), 'Demnächst')?.textContent).toContain('03.11.2026');

    await click(named(group(planned(app), 'Überfällig')!, 'Verschieben: Volk 1, 27.10.2026, 09:30'));
    // The old day is past, so the field starts at today.
    expect(field(dialog(), 'Datum').value).toBe('2026-10-31');
    await type(field(dialog(), 'Datum'), '2026-11-02');
    await submit(dialog(), 'Verschieben');
    expect(server.lastBody('PATCH', '/api/inspections/i1')).toEqual({ date: '2026-11-02T08:30:00.000Z', status: 'SCHEDULED', ifOpen: true });
    expect(group(planned(app), 'Überfällig')).toBeUndefined();
    expect(group(planned(app), 'Demnächst')?.textContent).toContain('02.11.2026, 09:30');

    // All day: noon local; to today it goes under "Heute".
    await click(named(planned(app), 'Verschieben: Volk 1, 03.11.2026'));
    expect(field(dialog(), 'Datum').value).toBe('2026-11-03');
    await type(field(dialog(), 'Datum'), '2026-10-31');
    await submit(dialog(), 'Verschieben');
    expect(server.lastBody('PATCH', '/api/inspections/i2')).toEqual({ date: '2026-10-31T11:00:00.000Z', status: 'SCHEDULED', ifOpen: true });
    expect(group(planned(app), 'Heute')?.textContent).toContain('31.10.2026');
  });

  it('calls off after a confirmation with exactly {status: CANCELLED, ifOpen: true}; the inspection stays with its badge', async () => {
    const server = new FakeServer().install();
    seed(server, { inspections: [inspection({ id: 'i1', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' })] });
    const app = await renderApp({ path: '/hives/h1' });
    await click(named(planned(app), 'Absagen: Volk 1, 31.10.2026'));
    const d = dialog();
    expect(d.textContent).toContain('Die Durchsicht bleibt als abgesagt in der Liste.');
    expect(document.activeElement?.textContent).toBe('Abbrechen');
    await click(button(d, 'Absagen'));
    expect(server.lastBody('PATCH', '/api/inspections/i1')).toEqual({ status: 'CANCELLED', ifOpen: true });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(planned(app).textContent).toContain('Keine Durchsicht geplant.');
    expect(section(app.container, 'Durchsichten').textContent).toContain('Abgesagt');
  });

  it('shows a failed call-off in its dialog', async () => {
    const server = new FakeServer().install();
    seed(server, { inspections: [inspection({ id: 'i1', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' })] });
    server.fail['PATCH /api/inspections/i1'] = 404;
    const app = await renderApp({ path: '/hives/h1' });
    await click(named(planned(app), 'Absagen: Volk 1'));
    await click(button(dialog(), 'Absagen'));
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Das gibt es nicht mehr. Vielleicht wurde es gerade gelöscht.');
  });

  it('links "Durchsicht erfassen" to the form of the inspection', async () => {
    const server = new FakeServer().install();
    seed(server, { inspections: [inspection({ id: 'i1', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' })] });
    const app = await renderApp({ path: '/hives/h1' });
    await click(named(planned(app), 'Durchsicht erfassen: Volk 1, 31.10.2026'));
    expect(app.path()).toBe('/inspections/i1/edit');
  });

  it('changes the frequency with all settings: autumnFeeding and calendarEnabled as the GET gave them', async () => {
    const server = new FakeServer().install();
    const autumnFeeding = { startMonth: 8, endMonth: 9, amountKg: 15 };
    seed(server, { hive: { settings: { autumnFeeding, inspection: { frequencyDays: 7, calendarEnabled: false } } } });
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(planned(app), 'Ändern: Durchsicht alle 7 Tage'));
    const d = dialog();
    const days = field(d, 'Durchsicht alle … Tage');
    expect(document.activeElement).toBe(days);
    expect(days.inputMode).toBe('numeric');
    expect(days.value).toBe('7');
    for (const bad of ['0', '366', '7,5']) {
      await type(days, bad);
      await submit(d, 'Speichern');
      expect(d.textContent).toContain('Bitte eine ganze Zahl von 1 bis 365 angeben');
    }
    expect(server.sent).toEqual([]);
    await type(days, '14');
    await submit(d, 'Speichern');
    expect(server.lastBody('PATCH', '/api/hives/h1')).toEqual({
      settings: { autumnFeeding, inspection: { frequencyDays: 14, calendarEnabled: false } },
    });
    expect(document.querySelector('dialog[open]')).toBeNull();
    expect(planned(app).textContent).toContain('Durchsicht alle 14 Tage');
  });

  it('sends no autumnFeeding when the GET had none, and calendarEnabled true', async () => {
    const server = new FakeServer().install();
    seed(server);
    const app = await renderApp({ path: '/hives/h1' });
    await click(button(planned(app), 'Ändern: Durchsicht alle 7 Tage'));
    await type(field(dialog(), 'Durchsicht alle … Tage'), '1');
    await submit(dialog(), 'Speichern');
    expect(server.lastBody('PATCH', '/api/hives/h1')).toEqual({ settings: { inspection: { frequencyDays: 1, calendarEnabled: true } } });
    expect(planned(app).textContent).toContain('Durchsicht jeden Tag');
  });
});

describe('due at the apiary', () => {
  function seedApiary(server: FakeServer, role: ApiaryRole = 'OWNER') {
    server.apiaries = [apiary({ role })];
    server.hives = [
      hive({ id: 'h1', name: 'Volk 1' }),
      hive({ id: 'h2', name: 'Volk 2' }),
      hive({ id: 'h3', name: 'Volk 3' }),
      hive({ id: 'h4', name: 'Altes Volk', status: 'ARCHIVED' }),
    ];
    server.inspections = [
      inspection({ id: 'i1', hiveId: 'h1', date: '2026-10-28T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
      inspection({ id: 'i2', hiveId: 'h2', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
      inspection({ id: 'i3', hiveId: 'h3', date: '2026-11-01T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
      inspection({ id: 'i4', hiveId: 'h4', date: '2026-10-29T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
      inspection({ id: 'i5', hiveId: 'h3', date: '2026-10-20T11:00:00.000Z', status: 'COMPLETED' }),
    ];
  }

  it('lists overdue and today with the hive, up to the end of the local day', async () => {
    const server = new FakeServer().install();
    seedApiary(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(server.calls()).toContain('GET /api/inspections/status/overdue?apiaryId=a1');
    expect(server.calls()).toContain('GET /api/inspections?apiaryId=a1&status=SCHEDULED&endDate=2026-10-31T22%3A59%3A59.999Z');
    const due = section(app.container, 'Fällige Durchsichten');
    const overdue = group(due, 'Überfällig')!;
    expect(overdue.querySelector('a[href="/hives/h1"]')?.textContent).toBe('Volk 1');
    expect(overdue.textContent).toContain('28.10.2026');
    const today = group(due, 'Heute')!;
    expect(today.querySelector('a[href="/hives/h2"]')?.textContent).toBe('Volk 2');
    // Tomorrow is past endDate; archived hives stay out.
    expect(due.textContent).not.toContain('Volk 3');
    expect(due.textContent).not.toContain('Altes Volk');
    expect(group(due, 'Demnächst')).toBeUndefined();
    // Comes before the hives.
    const hives = section(app.container, 'Völker');
    expect(due.compareDocumentPosition(hives) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    // Calling off reaches the list (['inspections','due',…]).
    await click(named(today, 'Absagen: Volk 2, 31.10.2026'));
    await click(button(dialog(), 'Absagen'));
    expect(server.lastBody('PATCH', '/api/inspections/i2')).toEqual({ status: 'CANCELLED', ifOpen: true });
    expect(group(section(app.container, 'Fällige Durchsichten'), 'Heute')).toBeUndefined();
  });

  it('puts what the server still has as SCHEDULED under "Überfällig" after local midnight', async () => {
    // Local 1 November 00:30, in UTC still 31 October.
    vi.setSystemTime(new Date('2026-10-31T23:30:00Z'));
    const server = new FakeServer().install();
    seedApiary(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(server.calls()).toContain('GET /api/inspections?apiaryId=a1&status=SCHEDULED&endDate=2026-11-01T22%3A59%3A59.999Z');
    const due = section(app.container, 'Fällige Durchsichten');
    expect(group(due, 'Überfällig')?.textContent).toContain('Volk 2');
    expect(group(due, 'Heute')?.textContent).toContain('Volk 3');
  });

  it('says "Heute ist nichts fällig" without entries', async () => {
    const server = new FakeServer().install();
    seedApiary(server);
    server.inspections = server.inspections.filter((i) => i.id === 'i3' || i.id === 'i4');
    const app = await renderApp({ path: '/apiaries/a1' });
    expect(section(app.container, 'Fällige Durchsichten').textContent).toContain('Heute ist nichts fällig.');
  });
});

describe('rights, network and names', () => {
  const open = [
    inspection({ id: 'i1', date: '2026-10-28T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
    inspection({ id: 'i2', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
  ];
  const ROW_BUTTONS = ['Durchsicht planen', 'Ändern', 'Verschieben', 'Absagen', 'Durchsicht erfassen'];
  const noButtons = (root: HTMLElement) =>
    expect([...root.querySelectorAll('button, a')].map((e) => e.textContent?.trim()).filter((n) => ROW_BUTTONS.includes(n ?? ''))).toEqual([]);

  it('a VIEWER and an archived hive show the lists without buttons', async () => {
    let server = new FakeServer().install();
    seed(server, { role: 'VIEWER', inspections: open.map((i) => ({ ...i })) });
    let app = await renderApp({ path: '/hives/h1' });
    expect(group(planned(app), 'Überfällig')).toBeDefined();
    expect(group(planned(app), 'Heute')).toBeDefined();
    expect(planned(app).textContent).toContain('Durchsicht alle 7 Tage');
    noButtons(planned(app));

    server = new FakeServer().install();
    seed(server, { hive: { status: 'ARCHIVED' }, inspections: open.map((i) => ({ ...i })) });
    app = await renderApp({ path: '/hives/h1' });
    expect(group(planned(app), 'Heute')).toBeDefined();
    noButtons(planned(app));

    server = new FakeServer().install();
    seed(server, { role: 'VIEWER', inspections: open.map((i) => ({ ...i })) });
    app = await renderApp({ path: '/apiaries/a1' });
    const due = section(app.container, 'Fällige Durchsichten');
    expect(group(due, 'Heute')).toBeDefined();
    noButtons(due);
  });

  it('offline, planning, rescheduling and calling off wait in the queue; the frequency is off, recording gone', async () => {
    const server = new FakeServer().install();
    seed(server, { inspections: open.map((i) => ({ ...i })) });
    const app = await renderApp({ path: '/hives/h1' });
    setOnline(false);
    await flush();
    const s = planned(app);
    const frequency = named(s, 'Ändern: ');
    expect(frequency.hasAttribute('disabled')).toBe(true);
    expect(reason(frequency)).toContain('Ohne Netz geht Speichern und Löschen nicht.');
    for (const b of [button(s, 'Durchsicht planen'), named(s, 'Verschieben: Volk 1, 28.10.2026'), named(s, 'Absagen: Volk 1, 31.10.2026')]) {
      expect(b.hasAttribute('disabled')).toBe(false);
    }
    // No form to record and no inspection page without network.
    expect(queryButton(s, 'Durchsicht erfassen')).toBeUndefined();
    expect(s.querySelector('a[href^="/inspections/"]')).toBeNull();

    // Planning starts at today and says why; the save button stays on and says the plan goes later.
    await click(button(s, 'Durchsicht planen'));
    const d = dialog();
    expect(field(d, 'Datum').value).toBe('2026-10-31');
    expect(d.textContent).toContain('Ohne Netz kein Vorschlag');
    // The notes wait in the queue with the plan.
    expect(d.textContent).toContain('Notiz');
    const save = [...d.querySelectorAll('button[type="submit"]')][0]!;
    expect(save.hasAttribute('disabled')).toBe(false);
    expect(d.textContent).toContain('Ohne Netz – wird später übertragen.');
  });

  it('names row buttons starting with their visible text, in de and en; groups are h3 with a list', async () => {
    for (const [language, prefix] of [
      ['de', 'Verschieben: Volk 1, '],
      ['en', 'Reschedule: Volk 1, '],
    ] as const) {
      const server = new FakeServer().install();
      seed(server, { inspections: open.map((i) => ({ ...i })) });
      const app = await renderApp({ path: '/hives/h1', language });
      const s = section(app.container, language === 'de' ? 'Geplante Durchsichten' : 'Planned inspections');
      expect(named(s, prefix)).toBeDefined();
      for (const el of s.querySelectorAll('button, a')) {
        const label = el.getAttribute('aria-label');
        if (label) expect(label.startsWith(el.textContent!.trim()), label).toBe(true);
      }
      for (const h of s.querySelectorAll('h3')) {
        expect(document.querySelector(`ul[aria-labelledby="${h.id}"]`)).not.toBeNull();
      }
      expect(queryButton(s, language === 'de' ? 'Durchsicht planen' : 'Plan inspection')).toBeDefined();
    }
  });
});

describe('"Sammel-Durchsicht starten" at the due groups', () => {
  /** Volk 1 and Volk 3 overdue, Volk 2 today (twice), Volk 4 without a plan. */
  function seedDue(server: FakeServer, role: ApiaryRole = 'OWNER') {
    server.apiaries = [apiary({ role })];
    server.hives = ['Volk 1', 'Volk 2', 'Volk 3', 'Volk 4'].map((name, i) => hive({ id: `h${i + 1}`, name }));
    server.inspections = [
      inspection({ id: 'i3', hiveId: 'h3', date: '2026-10-29T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
      inspection({ id: 'i1', hiveId: 'h1', date: '2026-10-28T11:00:00.000Z', isAllDay: true, status: 'OVERDUE' }),
      inspection({ id: 'i2', hiveId: 'h2', date: '2026-10-31T11:00:00.000Z', isAllDay: true, status: 'SCHEDULED' }),
      inspection({ id: 'i4', hiveId: 'h2', date: '2026-10-31T15:00:00.000Z', status: 'SCHEDULED' }),
    ];
  }
  const START = 'Sammel-Durchsicht starten';

  it('links each group to the new batch inspection with its hives, once each, in the order of the list', async () => {
    const server = new FakeServer().install();
    seedDue(server);
    const app = await renderApp({ path: '/apiaries/a1' });
    const due = section(app.container, 'Fällige Durchsichten');
    const overdue = button(due, 'Sammel-Durchsicht starten mit den Völkern unter „Überfällig“');
    expect(overdue.getAttribute('href')).toBe('/apiaries/a1/batch/new?hives=h1,h3');
    expect(overdue.textContent?.trim()).toBe(START);
    const today = button(due, 'Sammel-Durchsicht starten mit den Völkern unter „Heute“');
    expect(today.getAttribute('href')).toBe('/apiaries/a1/batch/new?hives=h2');
    // Next to the heading of its group, not inside it; the name starts with the visible text.
    for (const link of [overdue, today]) {
      expect(link.closest('h3')).toBeNull();
      expect(link.parentElement?.querySelector('h3')).not.toBeNull();
      expect(link.getAttribute('aria-label')!.startsWith(START)).toBe(true);
    }
  });

  it('names the group in English too', async () => {
    const server = new FakeServer().install();
    seedDue(server);
    const app = await renderApp({ path: '/apiaries/a1', language: 'en' });
    const due = section(app.container, 'Due inspections');
    expect(button(due, 'Start batch inspection with the hives under “Today”').textContent?.trim()).toBe('Start batch inspection');
  });

  it('is not there for a VIEWER, nor on the page of a hive', async () => {
    let server = new FakeServer().install();
    seedDue(server, 'VIEWER');
    let app = await renderApp({ path: '/apiaries/a1' });
    expect(group(section(app.container, 'Fällige Durchsichten'), 'Heute')).toBeDefined();
    expect(queryButton(app.container, START)).toBeUndefined();

    server = new FakeServer().install();
    seedDue(server);
    app = await renderApp({ path: '/hives/h2' });
    expect(group(planned(app), 'Heute')).toBeDefined();
    expect(queryButton(app.container, START)).toBeUndefined();
  });
});
