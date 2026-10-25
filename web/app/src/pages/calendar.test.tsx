import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CALENDAR_PATH, onDay, parseCalendar, weekStart } from '@/lib/calendar';
import { calls, click, flush, jsonResponse, renderApp, stubApi } from '@/test/render';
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
} = {}) {
  return stubApi({
    routes: {
      [`GET ${LIST}`]: () => jsonResponse({ events, sources: SOURCES, more: false, tz: 'UTC' }),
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
