import { act } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { STORAGE_KEY } from '@/lib/settings';
import { setSystemDark } from '@/test/media';
import { click, flush, healthResponse, renderApp } from '@/test/render';

function stubHealth() {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(healthResponse({ status: 'ok', version: 'v' })));
}

function radio(container: HTMLElement, name: string, value: string) {
  return container.querySelector<HTMLInputElement>(`input[name="${name}"][value="${value}"]`);
}

describe('app shell', () => {
  it('has a skip link, a labelled nav and marks the current page', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();

    const skip = container.querySelector('a[href="#main"]');
    expect(skip?.textContent).toBe('Zum Inhalt springen');
    expect(container.querySelector('main#main')).not.toBeNull();

    const nav = container.querySelector('nav');
    expect(nav?.getAttribute('aria-label')).toBe('Hauptnavigation');
    const current = nav?.querySelector('[aria-current="page"]');
    expect(current?.getAttribute('href')).toBe('/');
    expect(current?.textContent).toContain('Start');
  });

  it('shows "not found" for unknown routes, with no nav item current', async () => {
    const { container, text } = await renderApp({ path: '/mitglieder/42' });
    expect(text()).toContain('Seite nicht gefunden');
    expect(container.querySelector('nav [aria-current="page"]')).toBeNull();
    expect(container.querySelector('main a[href="/"]')?.textContent).toBe('Zur Startseite');
  });
});

describe('settings menu', () => {
  it('opens, closes with Escape and returns focus', async () => {
    stubHealth();
    const { container } = await renderApp();
    const trigger = container.querySelector<HTMLButtonElement>('button[aria-expanded]')!;
    const panel = container.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(panel.hidden).toBe(true);

    await click(trigger);
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    expect(panel.hidden).toBe(false);
    expect(document.activeElement).toBe(radio(container, 'vos-scheme', 'system'));

    await act(async () => {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    });
    expect(panel.hidden).toBe(true);
    expect(document.activeElement).toBe(trigger);
  });

  it('switches to dark at once and remembers it', async () => {
    stubHealth();
    const { container } = await renderApp();
    expect(document.documentElement.classList.contains('dark')).toBe(false);
    const lightSurface = document.documentElement.style.getPropertyValue('--md-sys-color-surface');

    await click(container.querySelector('button[aria-expanded]'));
    await click(radio(container, 'vos-scheme', 'dark'));

    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(document.documentElement.style.getPropertyValue('--md-sys-color-surface')).not.toBe(
      lightSurface,
    );
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!)).toEqual({
      scheme: 'dark',
      language: 'de',
    });
  });

  it('follows the device in system mode', async () => {
    stubHealth();
    await renderApp();
    expect(document.documentElement.classList.contains('dark')).toBe(false);
    await act(async () => setSystemDark(true));
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it('switches the language at once and remembers it', async () => {
    stubHealth();
    const { container, text } = await renderApp();
    await flush();
    expect(text()).toContain('Willkommen');

    await click(container.querySelector('button[aria-expanded]'));
    await click(radio(container, 'vos-language', 'en'));

    expect(text()).toContain('Welcome');
    expect(document.documentElement.lang).toBe('en');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
  });
});
