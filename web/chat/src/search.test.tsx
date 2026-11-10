import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { Hit } from './lib/api';
import {
  advance,
  button,
  calls,
  click,
  conversation,
  FakeEventSource,
  flush,
  json,
  key,
  message,
  renderApp,
  stubApi,
  type,
  webStorage,
} from './test/helpers';
import { screen } from './test/setup';

const field = (c: HTMLElement) => c.querySelector('input[type="search"]') as HTMLInputElement;
const hits = (c: HTMLElement) => [...c.querySelectorAll<HTMLAnchorElement>('a[data-hit]')];
const status = (c: HTMLElement) => c.querySelector('[data-search-status]')?.textContent;

function hit(over: Partial<Hit> & { message_id: number }): Hit {
  return {
    conversation_id: 1,
    author_subject: 'sub-max',
    created_at: '2026-10-26T09:00:00Z',
    snippet: 'Wann ist der \uE000Arbeitseinsatz\uE001?',
    ...over,
  };
}

const group = conversation({
  id: 2,
  kind: 'group',
  name: 'Vorstand',
  members: [
    { subject: 'sub-me', role: 'lead' },
    { subject: 'sub-zoe', role: 'member' },
  ],
});

/** The API with two conversations and search answers from answer. */
function stub(answer: (url: string, init?: RequestInit) => Response | Promise<Response>) {
  return stubApi({
    'GET /api/v1/conversations': () => json({ conversations: [conversation({ id: 1 }), group] }),
    'GET /api/v1/search': (init, url) => answer(url ?? '', init),
  });
}

const searches = (mock: ReturnType<typeof stubApi>) => calls(mock).filter((c) => c.includes('/api/v1/search'));

describe('search', () => {
  it('the magnifier above the list opens it, empty with a word on what it searches', async () => {
    const mock = stub(() => json({ hits: [], next_before: null }));
    const r = await renderApp();
    await click(button(r.container, 'Nachrichten suchen'));
    expect(r.path()).toBe('/suche');
    expect(r.container.querySelector('[data-search-empty]')?.textContent).toBe(
      'Suche in deinen GesprächenNur Gespräche, in denen du bist. Gelöschte Nachrichten werden nicht gefunden.',
    );
    expect(document.activeElement).toBe(field(r.container));
    expect(r.container.querySelector('[data-conversation-list]')).toBeNull();
    expect(searches(mock)).toHaveLength(0);
  });

  it('waits 300 ms after the last key, from 2 characters on, and keeps q only in the URL', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const mock = stub(() => json({ hits: [hit({ message_id: 5 })], next_before: null }));
    const r = await renderApp({ path: '/suche' });
    await type(field(r.container), 'a');
    await advance(1000);
    expect(r.container.querySelector('[data-search-short]')?.textContent).toBe(
      'Gib mindestens 2 Zeichen ein, Buchstaben oder Ziffern.',
    );
    await type(field(r.container), 'ar');
    await advance(200);
    await type(field(r.container), 'arbeit');
    await advance(299);
    expect(searches(mock)).toHaveLength(0);
    await advance(1);
    expect(searches(mock)).toEqual(['GET /api/v1/search?q=arbeit&limit=20']);
    expect(r.search()).toBe('?q=arbeit');
    expect(hits(r.container)).toHaveLength(1);
    expect(webStorage().join()).not.toContain('arbeit');
    // Leaving the field empty takes q off the URL.
    await type(field(r.container), '');
    expect(r.search()).toBe('');
    expect(r.container.querySelector('[data-search-empty]')).not.toBeNull();
  });

  it('Enter searches at once; a new text stops the running query', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const signals: AbortSignal[] = [];
    const mock = stub(
      (_, init) =>
        new Promise<Response>((resolve) => {
          signals.push(init!.signal!);
          if (signals.length > 1) resolve(json({ hits: [], next_before: null }));
        }),
    );
    const r = await renderApp({ path: '/suche' });
    await type(field(r.container), 'honig');
    await key(field(r.container), 'Enter');
    expect(searches(mock)).toHaveLength(1);
    expect(r.container.querySelector('[data-search-loading]')?.textContent).toBe('Sucht …');
    await type(field(r.container), 'honigschleudern');
    expect(signals[0]?.aborted).toBe(true);
    await advance(300);
    expect(searches(mock)).toHaveLength(2);
    expect(r.container.querySelector('[data-search-none]')?.textContent).toBe('Keine Nachrichten gefunden');
    expect(status(r.container)).toBe('Keine Treffer');
  });

  it('shows conversation, author, date and the excerpt as text with <mark> around the matches only', async () => {
    stub(() =>
      json({
        hits: [
          hit({ message_id: 7, conversation_id: 2, author_subject: 'sub-zoe', snippet: '<b>fett</b> \uE000<img src=x onerror=alert(1)>\uE001 ende' }),
          hit({ message_id: 5, author_subject: null }),
          hit({ message_id: 3, author_subject: 'sub-gone' }),
        ],
        next_before: null,
      }),
    );
    const r = await renderApp({ path: '/suche?q=arbeit' });
    const [first, second, third] = hits(r.container);
    expect(first?.textContent).toContain('Vorstand');
    expect(first?.textContent).toContain('Zoë');
    expect(first?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-10-26T09:00:00Z');
    const snippet = first!.querySelector('[data-snippet]')!;
    expect(snippet.textContent).toBe('<b>fett</b> <img src=x onerror=alert(1)> ende');
    expect(snippet.querySelector('b, img')).toBeNull();
    expect([...snippet.querySelectorAll('mark')].map((m) => m.textContent)).toEqual(['<img src=x onerror=alert(1)>']);
    expect(second?.textContent).toContain('Max'); // direct conversation: the other person
    expect(second?.textContent).toContain('Ehemaliges Mitglied');
    expect(third?.textContent).toContain('Ehemaliges Mitglied');
    expect(status(r.container)).toBe('3 Treffer');
  });

  it('names are "not available" when the directory is down', async () => {
    stubApi({
      'GET /api/v1/people': () => json({ error: 'directory_unavailable' }, 503),
      'GET /api/v1/search': () => json({ hits: [hit({ message_id: 5 })], next_before: null }),
    });
    const r = await renderApp({ path: '/suche?q=arbeit' });
    expect(hits(r.container)[0]?.textContent).toContain('Name nicht verfügbar');
  });

  it('loads more hits with next_before', async () => {
    const mock = stub((url) =>
      url.includes('before=5')
        ? json({ hits: [hit({ message_id: 2 })], next_before: null })
        : json({ hits: [hit({ message_id: 9 }), hit({ message_id: 5 })], next_before: 5 }),
    );
    const r = await renderApp({ path: '/suche?q=arbeit' });
    await click(button(r.container, 'Weitere Treffer laden'));
    expect(searches(mock)).toEqual(['GET /api/v1/search?q=arbeit&limit=20', 'GET /api/v1/search?q=arbeit&limit=20&before=5']);
    expect(hits(r.container).map((a) => a.dataset.hit)).toEqual(['9', '5', '2']);
    expect(() => button(r.container, 'Weitere Treffer laden')).toThrow();
  });

  it('a time-out and other errors offer to try again', async () => {
    let answer = json({ error: 'search_timeout' }, 503);
    const mock = stub(() => answer);
    const r = await renderApp({ path: '/suche?q=arbeit' });
    expect(r.container.querySelector('[data-search-failed] [role="alert"]')?.textContent).toBe(
      'Die Suche hat zu lange gedauert. Versuche es noch einmal, am besten mit genaueren Wörtern.',
    );
    answer = json({ error: 'internal' }, 500);
    await click(button(r.container, 'Erneut versuchen'));
    expect(r.container.querySelector('[data-search-failed] [role="alert"]')?.textContent).toBe(
      'Die Suche hat nicht geklappt. Versuche es noch einmal.',
    );
    answer = json({ hits: [hit({ message_id: 5 })], next_before: null });
    await click(button(r.container, 'Erneut versuchen'));
    expect(hits(r.container)).toHaveLength(1);
    expect(searches(mock)).toHaveLength(3);
  });

  it('bad_query of the server counts as too short', async () => {
    stub(() => json({ error: 'bad_query' }, 400));
    const r = await renderApp({ path: '/suche?q=%3F%21' });
    expect(r.container.querySelector('[data-search-short]')).not.toBeNull();
  });

  it('a click on a hit opens the conversation at the message', async () => {
    stub(() => json({ hits: [hit({ message_id: 7, conversation_id: 2 })], next_before: null }));
    const r = await renderApp({ path: '/suche?q=arbeit' });
    expect(hits(r.container)[0]?.getAttribute('href')).toBe('/c/2?m=7');
    await click(hits(r.container)[0]);
    expect(r.path()).toBe('/c/2');
    expect(r.search()).toBe('?m=7');
  });

  it('works in English', async () => {
    stub(() => json({ hits: [], next_before: null }));
    const r = await renderApp({ path: '/suche?q=arbeit', language: 'en' });
    expect(r.text()).toContain('No messages found');
    expect(status(r.container)).toBe('No results');
    expect(field(r.container).getAttribute('placeholder')).toBe('Search your conversations');
  });
});

describe('search by keyboard', () => {
  const three = () =>
    stub(() => json({ hits: [hit({ message_id: 9 }), hit({ message_id: 7 }), hit({ message_id: 5 })], next_before: null }));

  it('"/" outside fields and Ctrl/Cmd+K open it; "/" in a field is typed', async () => {
    stub(() => json({ hits: [], next_before: null }));
    const r = await renderApp({ path: '/c/1' });
    const composer = r.container.querySelector('textarea')!;
    await key(composer, '/');
    expect(r.path()).toBe('/c/1');
    await key(composer, 'k', { ctrlKey: true });
    expect(r.path()).toBe('/suche');
    await key(field(r.container), 'Escape');
    expect(r.path()).toBe('/');
    await key(document.body, '/');
    expect(r.path()).toBe('/suche');
    expect(document.activeElement).toBe(field(r.container));
    await key(document.body, 'Escape');
    await key(field(r.container), 'Escape');
    await key(document.body, 'k', { metaKey: true });
    expect(r.path()).toBe('/suche');
  });

  it('Escape empties the field, a second Escape closes the search', async () => {
    three();
    const r = await renderApp({ path: '/suche?q=arbeit' });
    expect(hits(r.container)).toHaveLength(3);
    await key(field(r.container), 'Escape');
    expect(field(r.container).value).toBe('');
    expect(r.path()).toBe('/suche');
    expect(r.search()).toBe('');
    await key(field(r.container), 'Escape');
    expect(r.path()).toBe('/');
  });

  it('arrow down goes from the field to the hits, arrow up and down between them', async () => {
    three();
    const r = await renderApp({ path: '/suche?q=arbeit' });
    const input = field(r.container);
    const [a, b, c] = hits(r.container);
    await key(input, 'ArrowDown');
    expect(document.activeElement).toBe(a);
    await key(a!, 'ArrowDown');
    expect(document.activeElement).toBe(b);
    await key(b!, 'ArrowDown');
    await key(c!, 'ArrowDown');
    expect(document.activeElement).toBe(c);
    await key(c!, 'ArrowUp');
    expect(document.activeElement).toBe(b);
    await key(b!, 'ArrowUp');
    await key(a!, 'ArrowUp');
    expect(document.activeElement).toBe(input);
  });

  it('arrow up in the field goes to the last hit; without hits it does nothing', async () => {
    three();
    const r = await renderApp({ path: '/suche?q=arbeit' });
    const input = field(r.container);
    input.focus();
    await key(input, 'ArrowUp');
    expect(document.activeElement).toBe(hits(r.container).at(-1));
    await key(document.activeElement, 'ArrowUp');
    expect(document.activeElement).toBe(hits(r.container).at(-2));
  });

  it('arrow up without hits leaves the focus in the field', async () => {
    stub(() => json({ hits: [], next_before: null }));
    const r = await renderApp({ path: '/suche?q=arbeit' });
    const input = field(r.container);
    input.focus();
    await key(input, 'ArrowUp');
    expect(document.activeElement).toBe(input);
  });

  it('on the phone the search takes the whole screen; on the desktop the detail asks for a hit', async () => {
    stub(() => json({ hits: [], next_before: null }));
    const desktop = await renderApp({ path: '/suche' });
    expect(desktop.container.querySelector('[data-pane="detail"]')?.textContent).toBe(
      'Wähle links einen Treffer, um die Nachricht im Gespräch zu sehen.',
    );
    screen.width = 375;
    const phone = await renderApp({ path: '/suche' });
    expect(phone.container.querySelector('[data-pane="detail"]')).toBeNull();
    expect(phone.container.querySelector('[data-pane="list"] [data-search]')).not.toBeNull();
  });
});

describe('jump to a message', () => {
  const page = (from: number, n: number) => Array.from({ length: n }, (_, i) => message({ id: from + i }));

  /** Conversation 1 with the messages 1 to 100; 100 is the newest. */
  function history() {
    return stubApi({
      'GET /api/v1/conversations': () =>
        json({ conversations: [conversation({ id: 1, last_message: { id: 100, created_at: '2026-10-26T09:00:00Z' } })] }),
      'GET /api/v1/conversations/1/messages': (_, url = '') => {
        const q = new URL(url, 'http://x').searchParams;
        const limit = Number(q.get('limit'));
        if (q.has('before')) {
          const before = Number(q.get('before'));
          const from = Math.max(1, before - limit);
          return json({ messages: page(from, before - from) });
        }
        if (q.has('after')) {
          const after = Number(q.get('after'));
          return json({ messages: page(after + 1, Math.min(limit, 100 - after)) });
        }
        return json({ messages: page(101 - limit, limit) });
      },
    });
  }

  it('loads 25 on each side, highlights and focuses the message while it has the focus', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    const mock = history();
    const r = await renderApp({ path: '/c/1?m=30' });
    const loads = calls(mock).filter((c) => c.includes('/messages'));
    expect(loads).toEqual([
      'GET /api/v1/conversations/1/messages?limit=25&before=31',
      'GET /api/v1/conversations/1/messages?limit=25&after=30',
    ]);
    const shown = [...r.container.querySelectorAll('[data-message]')].map((e) => Number(e.getAttribute('data-message')));
    expect(shown[0]).toBe(6);
    expect(shown.at(-1)).toBe(55);
    const target = r.container.querySelector('[data-message="30"]')!;
    expect(target.hasAttribute('data-highlight')).toBe(true);
    expect(document.activeElement).toBe(target);
    expect(r.container.querySelectorAll('[data-highlight]')).toHaveLength(1);
    // No timer ends it: it stays while the message has the focus.
    await advance(5000);
    expect(target.hasAttribute('data-highlight')).toBe(true);
    expect(r.container.querySelector('[data-jump-missing]')).toBeNull();
    await act(async () => (target as HTMLElement).blur());
    expect(target.hasAttribute('data-highlight')).toBe(false);
  });

  it('a message that is gone shows a notice until the route changes', async () => {
    const mock = history();
    const routes = mock.getMockImplementation()!;
    // Message 30 was deleted by the retention: the pages around it lack it.
    mock.mockImplementation(async (input, init) => {
      const res = await routes(input, init);
      if (!String(input).includes('/messages')) return res;
      const { messages } = (await res.json()) as { messages: { id: number }[] };
      return json({ messages: messages.filter((m) => m.id !== 30) });
    });
    const r = await renderApp({ path: '/c/1?m=30' });
    const notice = r.container.querySelector('[data-jump-missing]');
    expect(notice?.textContent).toBe(
      'Diese Nachricht gibt es nicht mehr. Sie wurde gelöscht oder ihre Aufbewahrungsfrist ist abgelaufen.',
    );
    expect(notice?.closest('[role="status"]')).not.toBeNull();
    expect(r.container.querySelector('[data-highlight]')).toBeNull();
    // A jump to a message that is there takes the notice away.
    await click(r.container.querySelector('[data-latest]'));
    expect(r.container.querySelector('[data-jump-missing]')).toBeNull();
  });

  it('adds live messages only once the history reaches the newest; "Zu den neuesten" loads it', async () => {
    const mock = history();
    const r = await renderApp({ path: '/c/1?m=30' });
    await FakeEventSource.latest().emit('message.created', message({ id: 101 }));
    expect(r.container.querySelector('[data-message="101"]')).toBeNull();
    // The read pointer stays: the newest messages are not in view.
    expect(calls(mock).some((c) => c.endsWith('/read'))).toBe(false);
    await click(r.container.querySelector('[data-latest]'));
    expect(r.search()).toBe('');
    expect(calls(mock)).toContain('GET /api/v1/conversations/1/messages?limit=50');
    expect(r.container.querySelector('[data-latest]')).toBeNull();
    expect(r.container.querySelector('[data-message="100"]')).not.toBeNull();
  });

  it('scrolling to the bottom loads newer messages', async () => {
    const mock = history();
    const r = await renderApp({ path: '/c/1?m=30' });
    const log = r.container.querySelector<HTMLElement>('[role="log"]')!;
    // jsdom lays nothing out: every height is 0, so the view counts as at the bottom.
    await act(async () => {
      log.dispatchEvent(new Event('scroll'));
    });
    await flush();
    expect(calls(mock)).toContain('GET /api/v1/conversations/1/messages?limit=50&after=55');
    expect(r.container.querySelector('[data-message="100"]')).not.toBeNull();
    expect(r.container.querySelector('[data-latest]')).toBeNull();
    await FakeEventSource.latest().emit('message.created', message({ id: 101 }));
    expect(r.container.querySelector('[data-message="101"]')).not.toBeNull();
  });

  it('a message already loaded is shown without loading again', async () => {
    const mock = history();
    const routes = mock.getMockImplementation()!;
    mock.mockImplementation(async (input, init) =>
      String(input).startsWith('/api/v1/search') ? json({ hits: [hit({ message_id: 60 })], next_before: null }) : routes(input, init),
    );
    const r = await renderApp({ path: '/c/1' });
    expect(r.container.querySelector('[data-message="60"]')).not.toBeNull();
    const loads = calls(mock).filter((c) => c.includes('/messages')).length;
    await key(document.body, 'k', { ctrlKey: true });
    await type(field(r.container), 'arbeit');
    await key(field(r.container), 'Enter');
    await click(hits(r.container)[0]);
    expect(r.search()).toBe('?m=60');
    expect(calls(mock).filter((c) => c.includes('/messages')).length).toBe(loads);
    expect(r.container.querySelector('[data-message="60"]')?.hasAttribute('data-highlight')).toBe(true);
    // The message keeps the focus; the field of the composer does not take it.
    expect(document.activeElement).toBe(r.container.querySelector('[data-message="60"]'));
    expect(r.container.querySelector('[data-latest]')).toBeNull();
  });
});
