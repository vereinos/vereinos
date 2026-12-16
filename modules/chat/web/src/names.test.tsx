import { describe, expect, it } from 'vitest';
import { body, button, calls, click, conversation, json, message, renderApp, stubApi, type, webStorage } from './test/helpers';

const GROUP = conversation({
  id: 1,
  kind: 'group',
  name: 'Vorstand',
  members: [
    { subject: 'sub-me', role: 'lead' },
    { subject: 'sub-max', role: 'member' },
    { subject: 'sub-gone', role: 'member' },
  ],
});

function authors(c: HTMLElement): string[] {
  return [...c.querySelectorAll('[data-author]')].map((a) => a.textContent ?? '');
}

describe('names', () => {
  it('the partner is named as in /people', async () => {
    stubApi();
    const { container } = await renderApp({ path: '/c/1' });
    expect(container.querySelector('#conversation-title')?.textContent).toBe('Max');
    expect(container.querySelector('[data-conversation-list] a')?.textContent).toContain('Max');
  });

  it('an unknown subject and author null are a former member', async () => {
    stubApi({
      'GET /api/v1/conversations': () => json({ conversations: [GROUP] }),
      'GET /api/v1/conversations/1/messages': () =>
        json({
          messages: [
            message({ id: 1, author: 'sub-max' }),
            message({ id: 2, author: 'sub-gone' }),
            message({ id: 3, author: null, body: '', deleted_at: '2026-10-26T09:00:00Z' }),
          ],
        }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    expect(authors(container)).toEqual(['Max', 'Ehemaliges Mitglied', 'Ehemaliges Mitglied']);
  });

  it('in English: Former member', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({ conversations: [conversation({ id: 1, members: [{ subject: 'sub-me', role: 'member' }, { subject: 'sub-gone', role: 'member' }] })] }),
    });
    const { container } = await renderApp({ path: '/c/1', language: 'en' });
    expect(container.querySelector('#conversation-title')?.textContent).toBe('Former member');
  });

  it('/people 503: "Name nicht verfügbar" and a banner, never "Ehemaliges Mitglied"', async () => {
    stubApi({
      'GET /api/v1/people': () => json({ error: 'directory_unavailable' }, 503),
      'GET /api/v1/conversations': () => json({ conversations: [GROUP] }),
      'GET /api/v1/conversations/1/messages': () =>
        json({ messages: [message({ id: 1, author: 'sub-max' }), message({ id: 2, author: 'sub-gone' })] }),
    });
    const r = await renderApp({ path: '/c/1' });
    expect(authors(r.container)).toEqual(['Name nicht verfügbar', 'Name nicht verfügbar']);
    expect(r.text()).not.toContain('Ehemaliges Mitglied');
    expect(r.container.querySelector('[role="status"]')?.textContent).toContain('Namen sind gerade nicht verfügbar');
  });

  it('/neu lists the others without oneself, filters and starts a conversation', async () => {
    let started: ReturnType<typeof conversation> | null = null;
    const mock = stubApi({
      'GET /api/v1/conversations': () => json({ conversations: started ? [started] : [] }),
      'POST /api/v1/conversations/direct': (init) => {
        started = conversation({
          id: 7,
          members: [
            { subject: 'sub-me', role: 'member' },
            { subject: String(body(init).subject), role: 'member' },
          ],
        });
        const { last_message: _l, unread: _u, last_read_message_id: _r, ...core } = started;
        return json(core, 201);
      },
      'GET /api/v1/conversations/7/messages': () => json({ messages: [] }),
    });
    const r = await renderApp({ path: '/' });
    expect(calls(mock).filter((c) => c === 'GET /api/v1/people')).toHaveLength(1);
    // Opening /neu loads the names again.
    await click(button(r.container, 'Neues Gespräch'));
    expect(r.path()).toBe('/neu');
    expect(calls(mock).filter((c) => c === 'GET /api/v1/people')).toHaveLength(2);
    const names = () => [...r.container.querySelectorAll('[data-people] button')].map((b) => b.textContent);
    expect(names()).toEqual(['Anna', 'Max', 'Zoë']);
    await type(r.container.querySelector('input[type="search"]'), 'zoe');
    expect(names()).toEqual(['Zoë']);
    await click(r.container.querySelector('[data-people] button'));
    expect(body(mock.mock.calls.find(([u, i]) => String(u).endsWith('/direct') && i?.method === 'POST')?.[1])).toEqual({
      subject: 'sub-zoe',
    });
    expect(r.path()).toBe('/c/7');
    expect(r.container.querySelector('#conversation-title')?.textContent).toBe('Zoë');
    // Names live in memory only.
    expect(webStorage().join('\n')).not.toMatch(/Zoë|Max|Anna|Erika/);
  });

  it('/neu without directory says so', async () => {
    stubApi({ 'GET /api/v1/people': () => json({ error: 'directory_unavailable' }, 503) });
    const r = await renderApp({ path: '/neu' });
    expect(r.container.querySelector('[data-people-unavailable]')).not.toBeNull();
    expect(r.container.querySelector('[data-people]')).toBeNull();
  });
});
