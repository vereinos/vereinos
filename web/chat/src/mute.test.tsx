import { describe, expect, it, vi } from 'vitest';
import {
  advance,
  body,
  button,
  calls,
  click,
  conversation,
  FakeEventSource,
  flush,
  json,
  message,
  renderApp,
  stubApi,
} from './test/helpers';
import { setVisibility } from './test/setup';
import { act } from 'react';

const mutedIcon = (c: HTMLElement, id: number) => c.querySelector(`a[href="/c/${id}"] [data-muted]`);
const status = (c: HTMLElement) => c.querySelector('[data-mute-status]')?.textContent;

describe('muting', () => {
  it('the menu of the history mutes and unmutes', async () => {
    const sent: unknown[] = [];
    const mock = stubApi({
      'PUT /api/v1/conversations/1/mute': (init) => {
        const b = body(init);
        sent.push(b);
        return json({ conversation_id: 1, muted: b.muted });
      },
    });
    const { container } = await renderApp({ path: '/c/1' });
    expect(mutedIcon(container, 1)).toBeNull();

    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschalten'));
    expect(sent).toEqual([{ muted: true }]);
    expect(calls(mock)).toContain('PUT /api/v1/conversations/1/mute');
    const icon = mutedIcon(container, 1);
    expect(icon?.getAttribute('role')).toBe('img');
    expect(icon?.getAttribute('aria-label')).toBe('Stummgeschaltet');
    expect(container.querySelector('header [data-muted]')?.getAttribute('aria-label')).toBe('Stummgeschaltet');
    expect(status(container)).toBe('Keine Hinweise mehr zu diesem Gespräch');
    expect(container.querySelector('[data-mute-status]')?.getAttribute('role')).toBe('status');
    // Focus goes back to the menu button.
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Optionen zum Gespräch');

    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschaltung aufheben'));
    expect(sent).toEqual([{ muted: true }, { muted: false }]);
    expect(mutedIcon(container, 1)).toBeNull();
    expect(status(container)).toBe('Hinweise zu diesem Gespräch sind wieder an');
  });

  it('a failure says so visibly and changes nothing', async () => {
    let fail = true;
    stubApi({
      'PUT /api/v1/conversations/1/mute': (init) =>
        fail ? json({ error: 'internal' }, 500) : json({ conversation_id: 1, muted: body(init).muted }),
    });
    const { container } = await renderApp({ path: '/c/1' });
    const alert = () => container.querySelector('[data-mute-error]');
    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschalten'));
    expect(mutedIcon(container, 1)).toBeNull();
    expect(alert()?.getAttribute('role')).toBe('alert');
    expect(alert()?.className).not.toContain('sr-only');
    expect(alert()?.textContent).toBe('Das hat nicht geklappt. Versuche es noch einmal.');
    expect(status(container)).toBe('');

    // Another try that works takes the alert away.
    fail = false;
    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschalten'));
    expect(alert()).toBeNull();
    expect(mutedIcon(container, 1)).not.toBeNull();
    expect(status(container)).toBe('Keine Hinweise mehr zu diesem Gespräch');
  });

  it('a failure does not come back after switching to another conversation and back', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({ conversations: [conversation({ id: 1 }), conversation({ id: 2, kind: 'group', name: 'Vorstand' })] }),
      'PUT /api/v1/conversations/1/mute': () => json({ error: 'internal' }, 500),
    });
    const { container, path } = await renderApp({ path: '/c/1' });
    const alert = () => container.querySelector('[data-mute-error]');
    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschalten'));
    expect(alert()).not.toBeNull();

    await click(container.querySelector('a[href="/c/2"]'));
    expect(path()).toBe('/c/2');
    expect(alert()).toBeNull();
    await click(container.querySelector('a[href="/c/1"]'));
    expect(path()).toBe('/c/1');
    expect(container.querySelector('[data-conversation="1"]')).not.toBeNull();
    expect(alert()).toBeNull();
    expect(status(container)).toBe('');
  });

  it('the list shows a muted conversation with a named symbol and a toned-down badge', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({
          conversations: [
            conversation({ id: 1, muted: true, unread: 3, last_message: { id: 3, created_at: '2026-10-26T09:00:00Z' } }),
            conversation({ id: 2, kind: 'group', name: 'Vorstand', unread: 2, last_message: { id: 2, created_at: '2026-10-26T08:00:00Z' } }),
          ],
        }),
    });
    const { container } = await renderApp({ path: '/', language: 'en' });
    expect(mutedIcon(container, 1)?.getAttribute('aria-label')).toBe('Muted');
    expect(mutedIcon(container, 2)).toBeNull();
    const badge = (id: number) => container.querySelector(`a[href="/c/${id}"] [data-unread]`);
    expect(badge(1)?.className).toContain('bg-surface-container-highest');
    expect(badge(1)?.className).not.toContain('bg-primary');
    expect(badge(1)?.getAttribute('aria-label')).toBe('3 unread messages');
    expect(badge(2)?.className).toContain('bg-primary');
  });

  it('the event muted from another tab updates the list', async () => {
    stubApi();
    const { container } = await renderApp({ path: '/' });
    await FakeEventSource.latest().emit('muted', { conversation_id: 1, muted: true });
    expect(mutedIcon(container, 1)).not.toBeNull();
    await FakeEventSource.latest().emit('muted', { conversation_id: 1, muted: false });
    expect(mutedIcon(container, 1)).toBeNull();
  });
});

describe('hidden tab', () => {
  it('closes the stream after 60 s hidden and reconnects and reloads when visible', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    let history = [message({ id: 1 })];
    const mock = stubApi({ 'GET /api/v1/conversations/1/messages': () => json({ messages: history }) });
    const { container } = await renderApp({ path: '/c/1' });
    const first = FakeEventSource.latest();
    const loads = (path: string) => calls(mock).filter((c) => c.split('?')[0] === `GET ${path}`).length;
    expect(loads('/api/v1/conversations')).toBe(1);

    await act(async () => setVisibility('hidden'));
    await advance(59_999);
    expect(first.closed).toBe(false);
    await advance(1);
    expect(first.closed).toBe(true);
    expect(FakeEventSource.instances).toHaveLength(1);
    // Hidden it stays closed, also later.
    await advance(10 * 60_000);
    expect(FakeEventSource.instances).toHaveLength(1);

    history = [message({ id: 1 }), message({ id: 2, body: 'Verpasst' })];
    await act(async () => setVisibility('visible'));
    await advance(0);
    expect(FakeEventSource.instances).toHaveLength(2);
    expect(FakeEventSource.latest().closed).toBe(false);
    expect(loads('/api/v1/conversations')).toBe(2);
    expect(loads('/api/v1/conversations/1/messages')).toBe(2);
    expect(container.querySelector('[data-message="2"]')?.textContent).toContain('Verpasst');
  });

  it('catches the open history up in place, keeping older messages and the scroll position', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    const all = Array.from({ length: 60 }, (_, i) => message({ id: i + 1 }));
    let release: (() => void) | undefined;
    const mock = stubApi({
      'GET /api/v1/conversations/1/messages': async (_init, url) => {
        const q = new URL(String(url), 'http://x').searchParams;
        if (q.has('before')) return json({ messages: all.filter((m) => m.id < Number(q.get('before'))).slice(-50) });
        if (q.has('after')) {
          await new Promise<void>((resolve) => (release = resolve));
          return json({ messages: all.filter((m) => m.id > Number(q.get('after'))).slice(0, 50) });
        }
        return json({ messages: all.slice(-50) });
      },
    });
    const { container, store } = await renderApp({ path: '/c/1' });
    await act(async () => store.loadOlder(1));
    await flush();
    const log = container.querySelector<HTMLElement>('[role="log"]')!;
    expect(log.querySelectorAll('[data-message]')).toHaveLength(60);
    // Scrolled up, reading older messages.
    Object.defineProperty(log, 'scrollHeight', { configurable: true, value: 5000 });
    Object.defineProperty(log, 'clientHeight', { configurable: true, value: 500 });
    await act(async () => {
      log.scrollTop = 1200;
      log.dispatchEvent(new Event('scroll'));
    });

    await act(async () => setVisibility('hidden'));
    await advance(60_000);
    all[2] = message({ id: 3, body: 'Geändert', edited_at: '2026-10-26T10:00:00Z' });
    all.push(message({ id: 61, body: 'Verpasst' }));
    await act(async () => setVisibility('visible'));
    await advance(0);

    // While it loads, the messages stay and nothing says "loading".
    expect(log.querySelectorAll('[data-message]')).toHaveLength(60);
    expect(log.querySelector('[role="status"]')).toBeNull();
    await act(async () => release?.());
    await flush();
    await act(async () => release?.());
    await flush();

    expect(calls(mock)).toContain('GET /api/v1/conversations/1/messages?limit=50&after=0');
    expect(calls(mock)).toContain('GET /api/v1/conversations/1/messages?limit=50&after=50');
    expect(container.querySelector('[role="log"]')).toBe(log);
    expect(log.querySelectorAll('[data-message]')).toHaveLength(61);
    expect(log.querySelector('[data-message="3"]')?.textContent).toContain('Geändert');
    expect(log.querySelector('[data-message="61"]')?.textContent).toContain('Verpasst');
    expect(log.scrollTop).toBe(1200);
  });

  it('loads the newest page instead when far too much was missed', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    const all = [message({ id: 1 })];
    const mock = stubApi({
      'GET /api/v1/conversations/1/messages': (_init, url) => {
        const q = new URL(String(url), 'http://x').searchParams;
        if (q.has('after')) return json({ messages: all.filter((m) => m.id > Number(q.get('after'))).slice(0, 50) });
        return json({ messages: all.slice(-50) });
      },
    });
    const { container } = await renderApp({ path: '/c/1' });
    await act(async () => setVisibility('hidden'));
    await advance(60_000);
    for (let id = 2; id <= 150; id++) all.push(message({ id }));
    await act(async () => setVisibility('visible'));
    await advance(0);
    await flush();
    const after = calls(mock).filter((c) => c.includes('after='));
    expect(after).toEqual([
      'GET /api/v1/conversations/1/messages?limit=50&after=0',
      'GET /api/v1/conversations/1/messages?limit=50&after=50',
    ]);
    const shown = [...container.querySelectorAll('[data-message]')].map((e) => Number(e.getAttribute('data-message')));
    expect(shown).toEqual(all.slice(-50).map((m) => m.id));
  });

  it('keeps the stream when the tab is back within 60 s', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    const mock = stubApi();
    await renderApp({ path: '/' });
    await act(async () => setVisibility('hidden'));
    await advance(30_000);
    await act(async () => setVisibility('visible'));
    await advance(60_000);
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(FakeEventSource.latest().closed).toBe(false);
    expect(calls(mock).filter((c) => c === 'GET /api/v1/conversations')).toHaveLength(1);
    // Hidden again, the 60 s start anew.
    await act(async () => setVisibility('hidden'));
    await advance(59_000);
    expect(FakeEventSource.latest().closed).toBe(false);
    await advance(1000);
    expect(FakeEventSource.latest().closed).toBe(true);
  });
});
