import { describe, expect, it, vi } from 'vitest';
import {
  advance,
  body,
  button,
  calls,
  click,
  conversation,
  FakeEventSource,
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

  it('a failure says so and changes nothing', async () => {
    stubApi({ 'PUT /api/v1/conversations/1/mute': () => json({ error: 'internal' }, 500) });
    const { container } = await renderApp({ path: '/c/1' });
    await click(button(container, 'Optionen zum Gespräch'));
    await click(button(container, 'Stummschalten'));
    expect(mutedIcon(container, 1)).toBeNull();
    expect(status(container)).toBe('Das hat nicht geklappt. Versuche es noch einmal.');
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
