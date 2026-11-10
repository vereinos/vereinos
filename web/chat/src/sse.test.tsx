import { describe, expect, it, vi } from 'vitest';
import { goTo } from '@/lib/navigate';
import { advance, calls, conversation, FakeEventSource, json, message, renderApp, stubApi } from './test/helpers';

vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

const TWO = () =>
  json({
    conversations: [
      conversation({ id: 1, last_message: { id: 1, created_at: '2026-10-26T09:00:00Z' }, last_read_message_id: 1 }),
      conversation({
        id: 2,
        kind: 'group',
        name: 'Vorstand',
        members: [
          { subject: 'sub-me', role: 'member' },
          { subject: 'sub-max', role: 'lead' },
        ],
      }),
    ],
  });

const unreadOf = (c: HTMLElement, id: number) =>
  c.querySelector(`a[href="/c/${id}"] [data-unread]`)?.getAttribute('data-unread') ?? '0';

describe('events', () => {
  it('message.created shows in the open history and counts as unread elsewhere', async () => {
    stubApi({
      'GET /api/v1/conversations': TWO,
      'GET /api/v1/conversations/1/messages': () => json({ messages: [message({ id: 1 })] }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    const es = FakeEventSource.latest();
    expect(es.url).toBe('/api/v1/events');
    await es.emit('message.created', message({ id: 5, body: 'Live dabei' }));
    expect(container.querySelector('[data-message="5"]')?.textContent).toContain('Live dabei');

    await es.emit('message.created', message({ id: 6, conversation_id: 2, body: 'In der Gruppe' }));
    expect(unreadOf(container, 2)).toBe('1');
    expect(container.textContent).not.toContain('In der Gruppe');
    // The list follows the latest message.
    expect(container.querySelector('[data-conversation-list] a')?.getAttribute('href')).toBe('/c/2');
    // Own messages from another tab do not count.
    await es.emit('message.created', message({ id: 7, conversation_id: 2, author: 'sub-me' }));
    expect(unreadOf(container, 2)).toBe('1');
  });

  it('message.updated and .deleted change the message', async () => {
    stubApi({ 'GET /api/v1/conversations/1/messages': () => json({ messages: [message({ id: 1, body: 'alt' })] }) });
    const { container } = await renderApp({ path: '/c/1' });
    const es = FakeEventSource.latest();
    await es.emit('message.updated', message({ id: 1, body: 'neu', edited_at: '2026-10-26T09:01:00Z' }));
    expect(container.querySelector('[data-message="1"] [data-body]')?.textContent).toBe('neu');
    expect(container.querySelector('[data-message="1"]')?.textContent).toContain('(bearbeitet)');
    await es.emit('message.deleted', message({ id: 1, body: '', deleted_at: '2026-10-26T09:02:00Z' }));
    expect(container.querySelector('[data-message="1"]')?.textContent).toContain('Nachricht gelöscht');
  });

  it('conversation.updated adds a conversation; conversation.removed takes it away', async () => {
    const KASSE = conversation({ id: 3, kind: 'group', name: 'Kasse', unread: 5, last_message: { id: 50, created_at: '2026-10-26T11:00:00Z' } });
    let added = false;
    const mock = stubApi({
      'GET /api/v1/conversations': async () => {
        const list = (await TWO().json()) as { conversations: unknown[] };
        return json({ conversations: added ? [...list.conversations, KASSE] : list.conversations });
      },
    });
    const { container } = await renderApp({ path: '/c/2' });
    const es = FakeEventSource.latest();
    added = true;
    const { last_message: _l, unread: _u, last_read_message_id: _r, ...core } = KASSE;
    await es.emit('conversation.updated', core);
    expect(container.querySelector('a[href="/c/3"]')?.textContent).toContain('Kasse');
    // The list is loaded again for the history one joins.
    expect(calls(mock).filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(2);
    expect(unreadOf(container, 3)).toBe('5');
    await es.emit('conversation.removed', { id: 2 });
    expect(container.querySelector('a[href="/c/2"]')).toBeNull();
    expect(container.textContent).toContain('Dieses Gespräch gibt es nicht oder nicht mehr.');
  });

  it('an unknown subject in conversation.updated loads the names again, at most once a minute', async () => {
    const mock = stubApi();
    await renderApp();
    const es = FakeEventSource.latest();
    const update = (who: string) => ({
      ...conversation({ id: 4, members: [{ subject: 'sub-me', role: 'member' }, { subject: who, role: 'member' }] }),
    });
    await es.emit('conversation.updated', update('sub-max')); // known
    expect(calls(mock).filter((c) => c === 'GET /api/v1/people')).toHaveLength(1);
    // Still within a minute of the first load.
    await es.emit('conversation.updated', update('sub-new'));
    expect(calls(mock).filter((c) => c === 'GET /api/v1/people')).toHaveLength(1);
  });

  it('read moves the pointer from another tab', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({ conversations: [conversation({ id: 1, unread: 4, last_message: { id: 4, created_at: '2026-10-26T09:00:00Z' } })] }),
    });
    const { container } = await renderApp({ path: '/' });
    expect(unreadOf(container, 1)).toBe('4');
    await FakeEventSource.latest().emit('read', { conversation_id: 1, last_read_message_id: 4, unread: 0 });
    expect(unreadOf(container, 1)).toBe('0');
  });

  it('reset loads list and open history again', async () => {
    const mock = stubApi();
    await renderApp({ path: '/c/1' });
    const before = calls(mock);
    expect(before.filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(1);
    expect(before.filter((c) => c.startsWith('GET /api/v1/conversations/1/messages'))).toHaveLength(1);
    await FakeEventSource.latest().emit('reset', {});
    const after = calls(mock);
    expect(after.filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(2);
    expect(after.filter((c) => c.startsWith('GET /api/v1/conversations/1/messages'))).toHaveLength(2);
  });

  it('CLOSED with /me 401 starts the renewal', async () => {
    let signedIn = true;
    stubApi({ 'GET /api/v1/me': () => (signedIn ? json({ subject: 'sub-me', name: 'Erika', core_url: '' }) : json({ error: 'not_signed_in' }, 401)) });
    await renderApp();
    signedIn = false;
    await FakeEventSource.latest().fail();
    expect(goTo).toHaveBeenCalledWith('/login?silent=1');
  });

  it('503 from the chat or the core: CLOSED, then GET /me and a new stream after 2 s', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    const mock = stubApi();
    await renderApp();
    const me = () => calls(mock).filter((c) => c === 'GET /api/v1/me').length;
    const before = me();
    // A 503 response makes the browser give up: readyState CLOSED, error.
    await FakeEventSource.latest().fail();
    expect(FakeEventSource.instances[0]?.closed).toBe(true);
    expect(me()).toBe(before + 1);
    await advance(1999);
    expect(FakeEventSource.instances).toHaveLength(1);
    await advance(1);
    expect(FakeEventSource.instances).toHaveLength(2);
    expect(FakeEventSource.latest().url).toBe('/api/v1/events');
    expect(goTo).not.toHaveBeenCalled();
  });

  it('CLOSED with /me 200 reconnects after 2 s, then 4 s, at most 60 s', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    stubApi();
    await renderApp();
    expect(FakeEventSource.instances).toHaveLength(1);
    await FakeEventSource.latest().fail();
    expect(FakeEventSource.instances[0]?.closed).toBe(true);
    await advance(1999);
    expect(FakeEventSource.instances).toHaveLength(1);
    await advance(1);
    expect(FakeEventSource.instances).toHaveLength(2);

    await FakeEventSource.latest().fail();
    await advance(3999);
    expect(FakeEventSource.instances).toHaveLength(2);
    await advance(1);
    expect(FakeEventSource.instances).toHaveLength(3);

    for (let i = 0; i < 6; i++) {
      await FakeEventSource.latest().fail();
      await advance(60_000);
    }
    expect(FakeEventSource.instances).toHaveLength(9);
    await FakeEventSource.latest().fail();
    await advance(59_999);
    expect(FakeEventSource.instances).toHaveLength(9);
    await advance(1);
    expect(FakeEventSource.instances).toHaveLength(10);

    // An open stream starts the backoff anew.
    await FakeEventSource.latest().open();
    await FakeEventSource.latest().fail();
    await advance(2000);
    expect(FakeEventSource.instances).toHaveLength(11);
    expect(goTo).not.toHaveBeenCalled();
  });
});
