import { describe, expect, it } from 'vitest';
import { button, click, conversation, json, renderApp, stubApi } from './test/helpers';
import { screen } from './test/setup';

const panes = (c: HTMLElement) => [...c.querySelectorAll('[data-pane]')].map((p) => p.getAttribute('data-pane'));

describe('layout', () => {
  it('phone: / shows only the list', async () => {
    stubApi();
    screen.width = 375;
    const { container } = await renderApp({ path: '/' });
    expect(panes(container)).toEqual(['list']);
    expect(container.querySelector('[data-conversation-list] a')?.getAttribute('href')).toBe('/c/1');
  });

  it('phone: /c/1 shows only the history, with a back button', async () => {
    stubApi();
    screen.width = 375;
    const r = await renderApp({ path: '/c/1' });
    expect(panes(r.container)).toEqual(['detail']);
    expect(r.container.querySelector('[role="log"]')).not.toBeNull();
    await click(button(r.container, 'Zurück zu den Gesprächen'));
    expect(r.path()).toBe('/');
    expect(panes(r.container)).toEqual(['list']);
  });

  it('desktop: list and history side by side, without back button', async () => {
    stubApi();
    screen.width = 1024;
    const { container } = await renderApp({ path: '/c/1' });
    expect(panes(container)).toEqual(['list', 'detail']);
    expect([...container.querySelectorAll('button')].some((b) => b.getAttribute('aria-label') === 'Zurück zu den Gesprächen')).toBe(false);
    expect(container.querySelector('[aria-current="page"]')?.getAttribute('href')).toBe('/c/1');
  });

  it('list to history puts the focus into the text field', async () => {
    stubApi();
    screen.width = 1024;
    const { container } = await renderApp({ path: '/' });
    await click(container.querySelector('a[href="/c/1"]'));
    const field = container.querySelector('textarea');
    expect(field).not.toBeNull();
    expect(document.activeElement).toBe(field);
    expect(container.querySelector(`label[for="${field?.id}"]`)?.textContent).toBe('Nachricht');
  });

  it('has the shared top bar of the core', async () => {
    stubApi();
    const { container } = await renderApp();
    const bar = container.querySelector('vos-topbar');
    expect(bar?.getAttribute('current')).toBe('chat');
    expect(bar?.getAttribute('core')).toBe('https://verein.example');
    expect(bar?.getAttribute('app-name')).toBe('Chat');
    const scripts = [...document.head.querySelectorAll('script')].map((s) => s.getAttribute('src'));
    expect(scripts).toEqual(['https://verein.example/sdk/topbar.v1.js']);
  });

  it('loads no script for a core_url like javascript:', async () => {
    stubApi({ 'GET /api/v1/me': () => json({ subject: 'sub-me', name: null, core_url: 'javascript:alert(1)' }) });
    const { container } = await renderApp();
    const bar = container.querySelector('vos-topbar');
    expect(bar?.getAttribute('current')).toBe('chat');
    expect(bar?.hasAttribute('core')).toBe(false);
    expect(document.querySelectorAll('script')).toHaveLength(0);
  });

  it('empty list: new conversation and a word on privacy', async () => {
    stubApi({ 'GET /api/v1/conversations': () => json({ conversations: [] }) });
    screen.width = 375;
    const r = await renderApp();
    expect(r.text()).toContain('Noch keine Gespräche.');
    expect(r.text()).toContain('keine Ende-zu-Ende-Verschlüsselung');
    expect(r.text()).toContain('12 Monaten');
    const buttons = [...r.container.querySelectorAll('button')].filter((b) => b.textContent?.includes('Neues Gespräch'));
    await click(buttons[0]);
    expect(r.path()).toBe('/neu');
  });

  it('sorts by the latest message and shows unread', async () => {
    stubApi({
      'GET /api/v1/conversations': () =>
        json({
          conversations: [
            conversation({ id: 1, last_message: { id: 5, created_at: '2026-10-26T09:00:00Z' } }),
            conversation({ id: 2, kind: 'group', name: 'Vorstand', unread: 3, last_message: { id: 9, created_at: '2026-10-26T10:00:00Z' } }),
          ],
        }),
    });
    const { container } = await renderApp();
    const links = [...container.querySelectorAll('[data-conversation-list] a')];
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['/c/2', '/c/1']);
    expect(links[0]?.querySelector('[data-unread]')?.getAttribute('aria-label')).toBe('3 ungelesene Nachrichten');
    expect(links[0]?.textContent).toContain('Vorstand');
    expect(links[1]?.textContent).toContain('Max');
  });

  it('an unknown route goes to the list', async () => {
    stubApi();
    const r = await renderApp({ path: '/x/y' });
    expect(r.path()).toBe('/');
  });

  it('shows the Enter hint below the field without touch, linked by aria-describedby', async () => {
    stubApi();
    const { container } = await renderApp({ path: '/c/1' });
    const hint = container.querySelector('[data-hint]');
    expect(hint?.textContent).toBe('Enter sendet, Umschalt + Enter macht eine neue Zeile.');
    expect(hint?.className).not.toContain('sr-only');
    expect(hint?.className).toContain('text-on-surface-variant');
    expect(container.querySelector('textarea')?.getAttribute('aria-describedby')?.split(' ')).toContain(hint?.id);
  });

  it('has no Enter hint on a touch screen', async () => {
    screen.touch = true;
    stubApi();
    const { container } = await renderApp({ path: '/c/1' });
    expect(container.querySelector('[data-hint]')).toBeNull();
    expect(container.textContent).not.toContain('Umschalt + Enter');
  });
});
