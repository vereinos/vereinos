import { act } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CALENDAR_PATH, isoDay, monthDays, onDay, parseCalendar, weekStart } from '@/lib/calendar';
import { type } from '@/test/members';
import { calls, click, flush, jsonResponse, renderApp, rightsOnly, RIGHTS_NONE, stubApi } from '@/test/render';
import { stubWebAuthn } from '@/test/webauthn';

const LIST = '/api/v1/calendar';
const FEED = '/api/v1/calendar/feed';
const FEED_URL = 'https://verein.example/api/v1/calendar/ics/abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG';

const SOURCES = [
  { id: 'brett', name: { de: 'Aushang', en: 'Notice board' } },
  { id: 'imkerei', name: { de: 'Imkertermine', en: 'Beekeeping dates' } },
];

function timed(id: string, source: string, start: string, end: string, over: Record<string, unknown> = {}) {
  return { id, source, title: { de: `Titel ${id}`, en: `Title ${id}` }, allDay: false, start, end, ...over };
}

function allDay(id: string, source: string, startDate: string, endDate: string) {
  return { id, source, title: { de: `Titel ${id}`, en: `Title ${id}` }, allDay: true, startDate, endDate };
}

const WEEK = [
  timed('a', 'imkerei', '2026-10-27T15:00:00Z', '2026-10-27T17:00:00Z', {
    location: 'Lehrbienenstand',
    text: { de: '<b>nicht fett</b>' },
    url: 'https://imkerei.verein.example/termine/3',
  }),
  timed('b', 'brett', '2026-10-27T18:00:00Z', '2026-10-27T19:00:00Z'),
  allDay('c', 'brett', '2026-11-01', '2026-11-02'),
];

const days = (c: ParentNode) => [...c.querySelectorAll<HTMLElement>('main section[data-day]')].map((s) => s.dataset.day);
const titles = (c: ParentNode) => [...c.querySelectorAll('main section[data-day] li')].map((li) => li.querySelector('a, span.text-title-medium')?.textContent);

function button(container: ParentNode, text: string) {
  const b = [...container.querySelectorAll('button')].find((e) => e.textContent?.trim() === text);
  if (!b) throw new Error(`no button "${text}"`);
  return b;
}

function stubCalendar({
  events = WEEK as unknown[],
  feed = { active: false } as Record<string, unknown>,
  routes = {} as Record<string, (init?: RequestInit) => Response | Promise<Response>>,
  rights = undefined as unknown,
  sources = SOURCES as unknown[],
} = {}) {
  return stubApi({
    ...(rights ? { rights } : {}),
    routes: {
      [`GET ${LIST}`]: () => jsonResponse({ events, sources, more: false, tz: 'UTC' }),
      [`GET ${FEED}`]: () => jsonResponse(feed),
      ...routes,
    },
  });
}

beforeEach(() => {
  // Only the clock: timers stay real, so flush() works.
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date(2026, 9, 28, 10, 0));
});
afterEach(() => vi.useRealTimers());

describe('calendar page', () => {
  it('lists the events of the week by days, texts only as text', async () => {
    const fetchMock = stubCalendar();
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Kalender');
    expect(calls(fetchMock).find((c) => c.startsWith(`GET ${LIST}?`))).toMatch(/from=2026-10-26&to=2026-11-02/);
    expect(days(app.container)).toEqual(['2026-10-27', '2026-11-01']);
    expect(titles(app.container)).toEqual(['Titel a', 'Titel b', 'Titel c']);
    const first = app.container.querySelector('main section[data-day] li');
    expect(first?.textContent).toContain('Ort: Lehrbienenstand');
    expect(first?.textContent).toContain('Imkertermine');
    expect(first?.textContent).toContain('<b>nicht fett</b>');
    expect(first?.querySelector('b')).toBeNull();
    expect(first?.querySelector('a')?.getAttribute('href')).toBe('https://imkerei.verein.example/termine/3');
    expect(app.text()).toContain('Ganztägig');
    // The navigation of the members' area has "Kalender".
    expect([...app.container.querySelectorAll('nav a')].some((a) => a.textContent?.includes('Kalender'))).toBe(true);
  });

  it('a filter chip hides the other sources, "Alle" brings them back', async () => {
    stubCalendar();
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    const chip = button(app.container, 'Imkertermine');
    expect(chip.getAttribute('aria-pressed')).toBe('false');
    expect(button(app.container, 'Alle').getAttribute('aria-pressed')).toBe('true');
    await click(chip);
    await flush();
    expect(button(app.container, 'Imkertermine').getAttribute('aria-pressed')).toBe('true');
    expect(titles(app.container)).toEqual(['Titel a']);
    expect(days(app.container)).toEqual(['2026-10-27']);
    // Chosen is not only a colour: the chip shows a check mark.
    expect(button(app.container, 'Imkertermine').querySelector('svg')).not.toBeNull();
    expect(button(app.container, 'Alle').querySelector('svg')).toBeNull();
    await click(button(app.container, 'Alle'));
    await flush();
    expect(titles(app.container)).toEqual(['Titel a', 'Titel b', 'Titel c']);
  });

  it('event links are at least 48 px high; links to other sites carry noopener noreferrer', async () => {
    stubCalendar();
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    const link = app.container.querySelector<HTMLAnchorElement>('main section[data-day] li a')!;
    expect(link.className).toContain('min-h-12');
    expect(link.rel.split(' ')).toEqual(['noopener', 'noreferrer']);
  });

  it('an empty week with a filter says so for the module and offers "Alle anzeigen"', async () => {
    stubCalendar({ events: [WEEK[1]] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?quelle=imkerei` });
    await flush();
    expect(app.text()).toContain('In dieser Woche gibt es von „Imkertermine“ keine Termine.');
    expect(app.text()).not.toContain('In dieser Woche steht nichts an.');
    await click(button(app.container, 'Alle anzeigen'));
    await flush();
    expect(titles(app.container)).toEqual(['Titel b']);
    expect(button(app.container, 'Alle').getAttribute('aria-pressed')).toBe('true');
  });

  it('keeps the chips while the next week loads', async () => {
    let release: () => void = () => {};
    let first = true;
    stubCalendar({
      routes: {
        [`GET ${LIST}`]: async () => {
          if (!first) await new Promise<void>((r) => (release = r));
          first = false;
          return jsonResponse({ events: WEEK, sources: SOURCES, more: false });
        },
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    await click(button(app.container, 'Nächste Woche'));
    await flush();
    expect(app.text()).toContain('Termine werden geladen');
    expect(button(app.container, 'Imkertermine')).toBeTruthy();
    release();
    await flush();
  });

  it('?quelle= sets the filter (deep link of a module), an unknown one shows all', async () => {
    stubCalendar();
    let app = await renderApp({ path: `${CALENDAR_PATH}?quelle=brett` });
    await flush();
    expect(button(app.container, 'Aushang').getAttribute('aria-pressed')).toBe('true');
    expect(titles(app.container)).toEqual(['Titel b', 'Titel c']);
    app.root.unmount();
    app = await renderApp({ path: `${CALENDAR_PATH}?quelle=weg` });
    await flush();
    expect(button(app.container, 'Alle').getAttribute('aria-pressed')).toBe('true');
    expect(titles(app.container)).toHaveLength(3);
  });

  it('says when nothing is planned; the week moves back, forward and to today; ?datum= picks the week', async () => {
    const fetchMock = stubCalendar({ events: [] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?datum=2026-11-11` });
    await flush();
    expect(app.text()).toContain('In dieser Woche steht nichts an.');
    const lists = () => calls(fetchMock).filter((c) => c.startsWith(`GET ${LIST}?`));
    expect(lists().at(-1)).toMatch(/from=2026-11-09&to=2026-11-16/);
    await click(button(app.container, 'Nächste Woche'));
    await flush();
    expect(lists().at(-1)).toMatch(/from=2026-11-16&to=2026-11-23/);
    await click(button(app.container, 'Vorherige Woche'));
    await click(button(app.container, 'Vorherige Woche'));
    await flush();
    expect(lists().at(-1)).toMatch(/from=2026-11-02&to=2026-11-09/);
    await click(button(app.container, 'Heute'));
    await flush();
    expect(lists().at(-1)).toMatch(/from=2026-10-26&to=2026-11-02/);
  });

  it('shows an error with a retry', async () => {
    let fail = true;
    stubCalendar({
      routes: {
        [`GET ${LIST}`]: () => (fail ? jsonResponse({ error: 'internal' }, 500) : jsonResponse({ events: WEEK, sources: SOURCES, more: false })),
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(app.text()).toContain('Die Termine lassen sich gerade nicht laden.');
    fail = false;
    await click(button(app.container, 'Erneut versuchen'));
    await flush();
    expect(titles(app.container)).toHaveLength(3);
  });
});

describe('subscription card', () => {
  const card = (c: ParentNode) => c.querySelector<HTMLElement>('main [data-feed]')!;
  const status = (c: ParentNode) => card(c).querySelector('[role="status"]')?.textContent;
  const dialog = () => [...document.querySelectorAll('dialog')].find((d) => d.hasAttribute('open'));

  it('shows the link once with "Kopieren"; renewing and ending ask first', async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });
    const fetchMock = stubCalendar({
      routes: {
        [`POST ${FEED}`]: () => jsonResponse({ active: true, createdAt: '2026-10-28T09:00:00Z', url: FEED_URL }),
        [`DELETE ${FEED}`]: () => new Response(null, { status: 204 }),
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(card(app.container).textContent).toContain('Mit diesem Link zeigt deine Kalender-App deine Vereinstermine. Wer den Link hat, sieht sie auch. Gib ihn nicht weiter.');
    expect(card(app.container).querySelector('input')).toBeNull();

    await click(button(card(app.container), 'Abo-Link erzeugen'));
    await flush();
    const input = card(app.container).querySelector('input');
    expect(input?.value).toBe(FEED_URL);
    // The focus moves to the link, the status region says it is there.
    expect(document.activeElement).toBe(input);
    expect(status(app.container)).toBe('Dein Abo-Link ist erzeugt.');
    expect(card(app.container).textContent).toContain('Such in deiner Kalender-App nach „Kalender abonnieren“');
    await click(button(card(app.container), 'Kopieren'));
    await flush();
    expect(writeText).toHaveBeenCalledWith(FEED_URL);
    expect(card(app.container).textContent).toContain('Kopiert.');

    // Renew: asks, cancel does nothing, confirm makes a new link.
    const posts = () => calls(fetchMock).filter((c) => c === `POST ${FEED}`).length;
    await click(button(card(app.container), 'Neu erzeugen'));
    expect(dialog()?.textContent).toContain('Der bisherige Link funktioniert dann sofort nicht mehr.');
    await click(button(dialog()!, 'Abbrechen'));
    expect(dialog()).toBeUndefined();
    expect(posts()).toBe(1);
    await click(button(card(app.container), 'Neu erzeugen'));
    await click(button(dialog()!, 'Neu erzeugen'));
    await flush();
    expect(posts()).toBe(2);
    expect(document.activeElement).toBe(card(app.container).querySelector('input'));

    // End: asks, then DELETE; the card offers a new link again.
    await click(button(card(app.container), 'Abo beenden'));
    expect(dialog()?.textContent).toContain('Abo beenden?');
    expect(calls(fetchMock)).not.toContain(`DELETE ${FEED}`);
    await click(button(dialog()!, 'Abo beenden'));
    await flush();
    expect(calls(fetchMock)).toContain(`DELETE ${FEED}`);
    expect(card(app.container).querySelector('input')).toBeNull();
    expect(document.activeElement).toBe(button(card(app.container), 'Abo-Link erzeugen'));
    expect(status(app.container)).toBe('Das Abo ist beendet.');
  });

  it('asks for a fresh confirmation when the core wants one, then makes the link', async () => {
    stubWebAuthn();
    let fresh = false;
    const fetchMock = stubCalendar({
      routes: {
        [`POST ${FEED}`]: () =>
          fresh ? jsonResponse({ active: true, createdAt: '2026-10-28T09:00:00Z', url: FEED_URL }) : jsonResponse({ error: 'reauth_required' }, 403),
        'POST /api/v1/auth/reauth/begin': () => jsonResponse({ ceremony: 'r1', options: { challenge: 'r' } }),
        'POST /api/v1/auth/reauth/finish': () => {
          fresh = true;
          return jsonResponse({});
        },
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    await click(button(card(app.container), 'Abo-Link erzeugen'));
    await flush();
    expect(dialog()?.textContent).toContain('Bitte bestätigen');
    await click(button(dialog()!, 'Mit Passkey bestätigen'));
    await flush();
    expect(calls(fetchMock).filter((c) => c === `POST ${FEED}`)).toHaveLength(2);
    expect(card(app.container).querySelector('input')?.value).toBe(FEED_URL);
    expect(card(app.container).querySelector('[aria-live="assertive"]')?.textContent).toBe('');
  });

  it('cancelling the confirmation makes no link and shows no error', async () => {
    stubWebAuthn();
    const fetchMock = stubCalendar({ routes: { [`POST ${FEED}`]: () => jsonResponse({ error: 'reauth_required' }, 403) } });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    await click(button(card(app.container), 'Abo-Link erzeugen'));
    await flush();
    await click(button(dialog()!, 'Abbrechen'));
    await flush();
    expect(calls(fetchMock).filter((c) => c === `POST ${FEED}`)).toHaveLength(1);
    expect(card(app.container).querySelector('input')).toBeNull();
    expect(card(app.container).querySelector('[aria-live="assertive"]')?.textContent).toBe('');
  });

  it('an existing subscription shows no link, only since when', async () => {
    stubCalendar({ feed: { active: true, createdAt: '2026-10-01T08:00:00Z' } });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(card(app.container).querySelector('input')).toBeNull();
    expect(card(app.container).textContent).toContain('Dein Abo besteht seit 1. Oktober 2026.');
    expect(button(card(app.container), 'Neu erzeugen')).toBeTruthy();
    expect(button(card(app.container), 'Abo beenden')).toBeTruthy();
  });
});

describe('calendar in English', () => {
  it('has its texts in English', async () => {
    stubCalendar({ events: [] });
    const app = await renderApp({ path: CALENDAR_PATH, settings: { scheme: 'system', language: 'en' } });
    await flush();
    expect(app.container.querySelector('h1')?.textContent).toBe('Calendar');
    expect(app.text()).toContain('Nothing is planned for this week.');
    expect(app.text()).toContain('Calendar subscription');
    expect(app.text()).toContain('Create subscription link');
    expect(button(app.container, 'Beekeeping dates')).toBeTruthy();
  });
});

describe('calendar helpers', () => {
  it('parses only fitting events and links', () => {
    const page = parseCalendar({
      events: [
        WEEK[0],
        { id: 'x', source: 'a', title: {}, allDay: false },
        { id: 'y', source: 'a', title: { de: 'Y' }, allDay: true, startDate: '1.11.', endDate: '2026-11-02' },
        timed('z', 'a', '2026-10-27T15:00:00Z', '2026-10-27T16:00:00Z', { url: 'javascript:alert(1)' }),
      ],
      sources: SOURCES,
    });
    expect(page.events.map((e) => e.id)).toEqual(['a', 'z']);
    expect(page.events[1]?.url).toBeUndefined();
    expect(() => parseCalendar({})).toThrow();
  });

  it('weeks start on Monday; events cover their days', () => {
    expect(weekStart(new Date(2026, 10, 1)).getDate()).toBe(26);
    const e = parseCalendar({ events: [allDay('c', 'b', '2026-11-01', '2026-11-03')] }).events[0]!;
    expect(onDay(e, new Date(2026, 10, 2))).toBe(true);
    expect(onDay(e, new Date(2026, 10, 3))).toBe(false);
  });
});

const EVENTS = '/api/v1/calendar/events';
const CLUB_SOURCES = [{ id: 'core', name: { de: 'Verein', en: 'Club' } }, ...SOURCES];
const CLUB = timed('k1', 'core', '2026-10-28T17:00:00Z', '2026-10-28T19:00:00Z', { location: 'Vereinsheim', editable: true });
const dialog = () => [...document.querySelectorAll('dialog')].find((d) => d.hasAttribute('open'));
const field = (root: ParentNode, name: string) => root.querySelector<HTMLInputElement>(`[name="${name}"]`);
const lists = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c.startsWith(`GET ${LIST}?`));

describe('month view', () => {
  it('shows the month as a grid of whole weeks in one call, a multi-day event on every day', async () => {
    const fetchMock = stubCalendar({ events: [allDay('m', 'brett', '2026-11-10', '2026-11-13')] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat&datum=2026-11-11` });
    await flush();
    expect(lists(fetchMock)).toHaveLength(1);
    expect(lists(fetchMock)[0]).toMatch(/from=2026-10-26&to=2026-12-07/);
    const cells = [...app.container.querySelectorAll<HTMLButtonElement>('[data-month] button[data-date]')];
    expect(cells).toHaveLength(42);
    const withEvent = cells.filter((c) => c.textContent?.includes('1 Termin')).map((c) => c.dataset.date);
    expect(withEvent).toEqual(['2026-11-10', '2026-11-11', '2026-11-12']);
    // The chosen day shows its events below the grid.
    expect(app.container.querySelector('[data-date="2026-11-11"]')?.getAttribute('aria-pressed')).toBe('true');
    expect(days(app.container)).toEqual(['2026-11-11']);
    await click(app.container.querySelector('[data-date="2026-11-20"]'));
    await flush();
    expect(app.text()).toContain('Am Freitag, 20. November steht nichts an.');
    expect(lists(fetchMock)).toHaveLength(1);
    await click(app.container.querySelector('[data-date="2026-11-12"]'));
    await flush();
    expect(titles(app.container)).toEqual(['Titel m']);
  });

  it('still lists the events of today that are over', async () => {
    vi.setSystemTime(new Date(2026, 9, 28, 23, 30));
    stubCalendar({ events: [timed('k', 'brett', '2026-10-28T10:00:00Z', '2026-10-28T11:00:00Z')] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat` });
    await flush();
    expect(titles(app.container)).toEqual(['Titel k']);
  });

  it('moves back, forward and to today', async () => {
    const fetchMock = stubCalendar({ events: [] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat&datum=2026-11-11` });
    await flush();
    expect(app.text()).toContain('November 2026');
    expect(app.text()).toContain('In diesem Monat steht nichts an.');
    expect(button(app.container, 'Monat').getAttribute('aria-pressed')).toBe('true');
    await click(button(app.container, 'Nächster Monat'));
    await flush();
    expect(lists(fetchMock).at(-1)).toMatch(/from=2026-11-30&to=2027-01-04/);
    await click(button(app.container, 'Vorheriger Monat'));
    await click(button(app.container, 'Vorheriger Monat'));
    await flush();
    expect(lists(fetchMock).at(-1)).toMatch(/from=2026-09-28&to=2026-11-02/);
    await click(button(app.container, 'Heute'));
    await flush();
    expect(app.text()).toContain('Oktober 2026');
  });

  it('the toggle switches between week and month', async () => {
    const fetchMock = stubCalendar({ events: [] });
    const app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat` });
    await flush();
    await click(button(app.container, 'Woche'));
    await flush();
    expect(button(app.container, 'Woche').getAttribute('aria-pressed')).toBe('true');
    expect(app.container.querySelector('[data-month]')).toBeNull();
    expect(lists(fetchMock).at(-1)).toMatch(/from=2026-10-26&to=2026-11-02/);
    await click(button(app.container, 'Monat'));
    await flush();
    expect(app.container.querySelector('[data-month]')).not.toBeNull();
  });

  it('an empty month offers "Termin anlegen" only with the right', async () => {
    stubCalendar({ events: [], rights: rightsOnly('core.calendar.manage') });
    let app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat` });
    await flush();
    expect([...app.container.querySelectorAll('button')].filter((b) => b.textContent?.trim() === 'Termin anlegen')).toHaveLength(2);
    app.root.unmount();
    stubCalendar({ events: [], rights: RIGHTS_NONE });
    app = await renderApp({ path: `${CALENDAR_PATH}?ansicht=monat` });
    await flush();
    expect(app.text()).toContain('In diesem Monat steht nichts an.');
    expect(app.text()).not.toContain('Termin anlegen');
  });

  it('builds whole weeks: 28 to 42 days', () => {
    expect(monthDays(new Date(2027, 1, 10)).map(isoDay)).toHaveLength(28);
    const nov = monthDays(new Date(2026, 10, 30));
    expect([isoDay(nov[0]!), isoDay(nov.at(-1)!), nov.length]).toEqual(['2026-10-26', '2026-12-06', 42]);
  });
});

describe('club events', () => {
  it('creates an event for a role; errors of the core stand at the field', async () => {
    const bodies: unknown[] = [];
    let fail = true;
    const fetchMock = stubCalendar({
      events: [],
      sources: CLUB_SOURCES,
      routes: {
        'GET /api/v1/roles': () => jsonResponse({ roles: [{ id: 'vorstand', name: 'Vorstand', builtin: false, rights: [] }] }),
        'GET /api/v1/accounts': () => jsonResponse({ accounts: [] }),
        [`POST ${EVENTS}`]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          if (fail) return jsonResponse({ error: 'invalid', fields: { end: 'too_long', to: 'unknown' } }, 400);
          return jsonResponse({ id: '00000000-0000-4000-8000-000000000001' }, 201);
        },
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(button(app.container, 'Verein')).toBeTruthy();
    const open = button(app.container, 'Termin anlegen');
    open.focus();
    await click(open);
    await flush();
    const d = dialog()!;
    expect(d.textContent).toContain('Wer sieht den Termin?');
    // The title is required in the browser already.
    await click(button(d, 'Anlegen'));
    expect(bodies).toHaveLength(0);
    expect(field(d, 'titleDe')?.getAttribute('aria-invalid')).toBe('true');
    expect(d.textContent).toContain('Gib einen Titel ein.');
    await type(field(d, 'titleDe'), 'Vorstandssitzung');
    await type(field(d, 'location'), 'Vereinsheim');
    await click(d.querySelector('input[value="role"]'));
    await flush();
    const select = d.querySelector<HTMLSelectElement>('select[name="role"]')!;
    await act(async () => {
      select.value = 'vorstand';
      select.dispatchEvent(new Event('change', { bubbles: true }));
    });
    await click(button(d, 'Anlegen'));
    await flush();
    expect(bodies[0]).toEqual({
      to: { role: 'vorstand' },
      title: { de: 'Vorstandssitzung' },
      location: 'Vereinsheim',
      allDay: false,
      start: new Date(2026, 9, 28, 19, 0).toISOString(),
      end: new Date(2026, 9, 28, 21, 0).toISOString(),
    });
    expect(field(d, 'end')?.getAttribute('aria-invalid')).toBe('true');
    expect(d.textContent).toContain('Ein Termin dauert höchstens 31 Tage.');
    expect(d.textContent).toContain('Diese Funktion oder Person gibt es nicht mehr.');
    fail = false;
    await click(button(d, 'Anlegen'));
    await flush();
    expect(dialog()).toBeUndefined();
    expect(document.activeElement).toBe(open);
    expect(app.text()).toContain('Der Termin ist angelegt.');
    expect(lists(fetchMock)).toHaveLength(2);
  });

  it('an all-day event sends the day after the last', async () => {
    const bodies: unknown[] = [];
    stubCalendar({
      events: [],
      rights: rightsOnly('core.calendar.manage'),
      routes: {
        [`POST ${EVENTS}`]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return jsonResponse({ id: 'x' }, 201);
        },
      },
    });
    const app = await renderApp({ path: `${CALENDAR_PATH}?datum=2026-11-02` });
    await flush();
    await click(button(app.container, 'Termin anlegen'));
    const d = dialog()!;
    // Without core.roles.read and core.accounts.read role and person are
    // there, but blocked with the reason.
    const kinds = [...d.querySelectorAll<HTMLInputElement>('input[name="kind"]')];
    expect(kinds.map((k) => [k.value, k.disabled])).toEqual([
      ['all', false],
      ['role', true],
      ['account', true],
    ]);
    expect(d.textContent).toContain('Nur mit dem Recht „Funktionen sehen“.');
    expect(d.textContent).toContain('Nur mit dem Recht „Zugänge sehen“.');
    // The hint is the description of the blocked radio, not part of its
    // name.
    const person = kinds[2]!;
    // aria-labelledby wins over the <label> around the row.
    const name = person.hasAttribute('aria-labelledby')
      ? document.getElementById(person.getAttribute('aria-labelledby')!)?.textContent
      : [...(person.labels ?? [])].map((l) => l.textContent).join(' ');
    const description = (person.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .map((id) => document.getElementById(id)?.textContent ?? '')
      .join(' ');
    expect(name).toBe('Eine Person');
    expect(description).toBe('Nur mit dem Recht „Zugänge sehen“.');
    expect(kinds[0]!.getAttribute('aria-describedby')).toBeNull();
    await type(field(d, 'titleDe'), 'Arbeitseinsatz');
    await type(field(d, 'titleEn'), 'Work day');
    await click(field(d, 'allDay'));
    await type(field(d, 'lastDay'), '2026-11-03');
    await click(button(d, 'Anlegen'));
    await flush();
    expect(bodies[0]).toEqual({
      to: { all: true },
      title: { de: 'Arbeitseinsatz', en: 'Work day' },
      allDay: true,
      startDate: '2026-11-02',
      endDate: '2026-11-04',
    });
  });

  it('changes an event under the same id and deletes it after asking', async () => {
    let puts: unknown[] = [];
    let events: unknown[] = [CLUB, WEEK[1]];
    const fetchMock = stubCalendar({
      sources: CLUB_SOURCES,
      routes: {
        [`GET ${LIST}`]: () => jsonResponse({ events, sources: CLUB_SOURCES, more: false }),
        [`GET ${EVENTS}/k1`]: () => jsonResponse({ ...CLUB, to: { all: true } }),
        [`PUT ${EVENTS}/k1`]: (init) => {
          puts = [...puts, JSON.parse(String(init?.body))];
          return jsonResponse({ id: 'k1' });
        },
        [`DELETE ${EVENTS}/k1`]: () => {
          events = [WEEK[1]];
          return new Response(null, { status: 204 });
        },
      },
    });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    // Only the club event can be changed.
    expect(app.container.querySelectorAll('main section[data-day] button')).toHaveLength(2);
    const edit = app.container.querySelector<HTMLButtonElement>('button[aria-label="„Titel k1“ ändern"]')!;
    await click(edit);
    await flush();
    const d = dialog()!;
    expect(field(d, 'titleDe')?.value).toBe('Titel k1');
    expect(field(d, 'titleEn')?.value).toBe('Title k1');
    expect(field(d, 'location')?.value).toBe('Vereinsheim');
    await type(field(d, 'titleDe'), 'Neuer Titel');
    await click(button(d, 'Speichern'));
    await flush();
    expect(puts).toHaveLength(1);
    expect((puts[0] as { title: unknown }).title).toEqual({ de: 'Neuer Titel', en: 'Title k1' });
    expect(dialog()).toBeUndefined();
    expect(app.text()).toContain('Der Termin ist gespeichert.');

    await click(app.container.querySelector('button[aria-label="„Titel k1“ löschen"]'));
    expect(dialog()?.textContent).toContain('Termin löschen?');
    await click(button(dialog()!, 'Abbrechen'));
    expect(calls(fetchMock)).not.toContain(`DELETE ${EVENTS}/k1`);
    await click(app.container.querySelector('button[aria-label="„Titel k1“ löschen"]'));
    await click(button(dialog()!, 'Löschen'));
    await flush();
    expect(calls(fetchMock)).toContain(`DELETE ${EVENTS}/k1`);
    expect(dialog()).toBeUndefined();
    expect(titles(app.container)).toEqual(['Titel b']);
    expect(app.text()).toContain('Der Termin ist gelöscht.');
    expect(document.activeElement).toBe(button(app.container, 'Termin anlegen'));
  });

  it('without the right there are no buttons, even for an editable event', async () => {
    stubCalendar({ events: [CLUB], sources: CLUB_SOURCES, rights: RIGHTS_NONE });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(titles(app.container)).toEqual(['Titel k1']);
    expect(app.text()).not.toContain('Termin anlegen');
    expect(app.container.querySelectorAll('main section[data-day] button')).toHaveLength(0);
  });

  it('links to its help page', async () => {
    stubCalendar({ events: [] });
    const app = await renderApp({ path: CALENDAR_PATH });
    await flush();
    expect(app.container.querySelector('a[href="/hilfe/kalender"]')?.textContent).toContain('Hilfe zum Kalender');
  });
});
