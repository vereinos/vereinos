import { describe, expect, it, vi } from 'vitest';
import { advance, body, calls, click, conversation, flush, json, key, message, renderApp, stubApi, type } from './test/helpers';
import { screen, setVisibility } from './test/setup';

const field = (c: HTMLElement) => c.querySelector('textarea') as HTMLTextAreaElement;
const sendButton = (c: HTMLElement) => c.querySelector('button[type="submit"]') as HTMLButtonElement;

describe('history', () => {
  it('shows text as text and only http(s) addresses as links', async () => {
    stubApi({
      'GET /api/v1/conversations/1/messages': () =>
        json({
          messages: [
            message({ id: 1, body: '<b>x</b><img src=x onerror=alert(1)>' }),
            message({ id: 2, body: 'Infos: https://a.example und javascript:alert(1)' }),
          ],
        }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    const first = container.querySelector('[data-message="1"] [data-body]')!;
    expect(first.textContent).toBe('<b>x</b><img src=x onerror=alert(1)>');
    expect(first.querySelector('b, img')).toBeNull();
    const links = [...container.querySelectorAll('[data-message="2"] a')];
    expect(links).toHaveLength(1);
    expect(links[0]?.getAttribute('href')).toBe('https://a.example/');
    expect(links[0]?.getAttribute('rel')).toBe('noopener noreferrer');
    expect(links[0]?.getAttribute('target')).toBe('_blank');
    expect(container.querySelector('[data-message="2"]')?.textContent).toContain('javascript:alert(1)');
  });

  it('own messages right, authors in groups, days, edited, deleted', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({
          conversations: [
            conversation({
              id: 1,
              kind: 'group',
              name: 'Vorstand',
              members: [
                { subject: 'sub-me', role: 'lead' },
                { subject: 'sub-max', role: 'member' },
              ],
            }),
          ],
        }),
      'GET /api/v1/conversations/1/messages': () =>
        json({
          messages: [
            message({ id: 1, created_at: '2026-10-25T09:00:00Z' }),
            message({ id: 2, author: 'sub-me', created_at: '2026-10-26T09:00:00Z', edited_at: '2026-10-26T09:05:00Z' }),
            message({ id: 3, created_at: '2026-10-26T09:10:00Z', body: '', deleted_at: '2026-10-26T09:11:00Z' }),
          ],
        }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    const log = container.querySelector('[role="log"]')!;
    expect(container.querySelectorAll('[data-day]')).toHaveLength(2);
    expect(log.querySelector('[data-message="2"]')?.hasAttribute('data-own')).toBe(true);
    expect(log.querySelector('[data-message="2"]')?.className).toContain('justify-end');
    expect(log.querySelector('[data-message="1"]')?.className).toContain('justify-start');
    expect(log.querySelector('[data-message="1"] [data-author]')?.textContent).toBe('Max');
    expect(log.querySelector('[data-message="2"] [data-author]')).toBeNull();
    expect(log.querySelector('[data-message="2"]')?.textContent).toContain('(bearbeitet)');
    expect(log.querySelector('[data-message="3"] [data-deleted]')?.textContent).toBe('Nachricht gelöscht');
    expect(log.querySelector('[data-message="3"]')?.textContent).not.toContain('(bearbeitet)');
  });

  it('loads older messages with before=', async () => {
    const page = (from: number) => Array.from({ length: 50 }, (_, i) => message({ id: from + i }));
    const mock = stubApi({
      'GET /api/v1/conversations/1/messages': (_, url) =>
        json({ messages: url?.includes('before=51') ? [message({ id: 50 })] : page(51) }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    expect(container.querySelectorAll('[data-message]')).toHaveLength(50);
    await click([...container.querySelectorAll('button')].find((b) => b.textContent === 'Ältere Nachrichten laden'));
    expect(calls(mock)).toContain('GET /api/v1/conversations/1/messages?limit=50&before=51');
    expect(container.querySelectorAll('[data-message]')).toHaveLength(51);
    expect(container.querySelector('[data-message]')?.getAttribute('data-message')).toBe('50');
    // Fewer than a page: nothing older.
    expect([...container.querySelectorAll('button')].some((b) => b.textContent === 'Ältere Nachrichten laden')).toBe(false);
  });

  it('counts from 3800 characters and blocks over 4000', async () => {
    stubApi();
    const { container } = await renderApp({ path: '/c/1' });
    await type(field(container), 'x'.repeat(3799));
    expect(container.querySelector('[data-counter]')).toBeNull();
    await type(field(container), 'x'.repeat(3800));
    expect(container.querySelector('[data-counter]')?.textContent).toContain('3800 von 4000 Zeichen');
    expect(sendButton(container).disabled).toBe(false);
    await type(field(container), 'x'.repeat(4001));
    expect(sendButton(container).disabled).toBe(true);
    expect(field(container).getAttribute('aria-invalid')).toBe('true');
    // Characters, not UTF-16 units: 4000 emoji are allowed.
    await type(field(container), '😀'.repeat(4000));
    expect(sendButton(container).disabled).toBe(false);
  });

  it('a failed send keeps the text and says why', async () => {
    let fail = true;
    const mock = stubApi({
      'POST /api/v1/conversations/1/messages': (init) =>
        fail ? json({ error: 'rate_limited' }, 429) : json(message({ id: 9, author: 'sub-me', body: String(body(init).body) }), 201),
    });
    const { container } = await renderApp({ path: '/c/1' });
    await type(field(container), 'Hallo Max');
    await click(sendButton(container));
    expect(field(container).value).toBe('Hallo Max');
    expect(container.querySelector('[role="alert"]')?.textContent).toContain('Zu viele Nachrichten');

    fail = false;
    await click(sendButton(container));
    expect(field(container).value).toBe('');
    expect(container.querySelector('[role="alert"]')).toBeNull();
    expect(container.querySelector('[data-message="9"]')?.textContent).toContain('Hallo Max');
    expect(calls(mock).filter((c) => c.startsWith('POST /api/v1/conversations/1/messages'))).toHaveLength(2);
  });

  it('Enter sends on a desktop, Shift+Enter does not', async () => {
    const mock = stubApi({
      'POST /api/v1/conversations/1/messages': (init) => json(message({ id: 9, author: 'sub-me', body: String(body(init).body) }), 201),
    });
    const { container } = await renderApp({ path: '/c/1' });
    await type(field(container), 'Zeile');
    await key(field(container), 'Enter', { shiftKey: true });
    expect(calls(mock).some((c) => c.startsWith('POST'))).toBe(false);
    await key(field(container), 'Enter');
    expect(calls(mock).filter((c) => c.startsWith('POST'))).toHaveLength(1);
  });

  it('on touch screens only the button sends', async () => {
    const mock = stubApi();
    screen.width = 375;
    screen.touch = true;
    const { container } = await renderApp({ path: '/c/1' });
    await type(field(container), 'Zeile');
    await key(field(container), 'Enter');
    expect(calls(mock).some((c) => c.startsWith('POST'))).toBe(false);
  });
});

describe('read pointer', () => {
  const unread = () =>
    stubApi({
      'GET /api/v1/conversations': () =>
        json({ conversations: [conversation({ id: 1, unread: 2, last_message: { id: 2, created_at: '2026-10-26T09:00:00Z' } })] }),
      'GET /api/v1/conversations/1/messages': () => json({ messages: [message({ id: 1 }), message({ id: 2 })] }),
      'POST /api/v1/conversations/1/read': (init) =>
        json({ conversation_id: 1, last_read_message_id: body(init).message_id, unread: 0 }),
    });

  it('moves when the tab is visible and the newest message in view', async () => {
    const mock = unread();
    const { container } = await renderApp({ path: '/c/1' });
    const reads = mock.mock.calls.filter(([u]) => String(u).endsWith('/read'));
    expect(reads).toHaveLength(1);
    expect(body(reads[0]?.[1])).toEqual({ message_id: 2 });
    expect(container.querySelector('[data-unread]')).toBeNull();
  });

  it('waits while the tab is hidden', async () => {
    setVisibility('hidden');
    const mock = unread();
    await renderApp({ path: '/c/1' });
    expect(calls(mock).some((c) => c.endsWith('/read'))).toBe(false);
    setVisibility('visible');
    await flush();
    expect(calls(mock).filter((c) => c.endsWith('/read'))).toHaveLength(1);
  });

  it('at most once per second and conversation', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    const mock = unread();
    const r = await renderApp({ path: '/c/1' });
    const { FakeEventSource } = await import('./test/helpers');
    const es = FakeEventSource.latest();
    await es.emit('message.created', message({ id: 3 }));
    await es.emit('message.created', message({ id: 4 }));
    expect(calls(mock).filter((c) => c.endsWith('/read'))).toHaveLength(1);
    await advance(1000);
    const reads = mock.mock.calls.filter(([u]) => String(u).endsWith('/read'));
    expect(reads).toHaveLength(2);
    expect(body(reads[1]?.[1])).toEqual({ message_id: 4 });
    expect(r.container.querySelector('[data-unread]')).toBeNull();
  });
});
