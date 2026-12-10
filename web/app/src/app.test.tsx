import { act } from 'react';
import { describe, expect, it } from 'vitest';
import { TOPBAR_LANGUAGE_EVENT } from '@vereinos/ui/lib/languages';
import { OFFERED } from '@/i18n';
import { STORAGE_KEY } from '@/lib/settings';
import { setSystemDark } from '@/test/media';
import { calls, click, flush, jsonResponse, renderApp, settingsButton, SIGNED_OUT, stubApi } from '@/test/render';

function stubHealth() {
  stubApi();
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
    expect(current?.textContent).toContain('Schreibtisch');
  });

  it('shows "not found" for unknown routes, with no nav item current', async () => {
    stubHealth();
    const { container, text } = await renderApp({ path: '/gibt-es-nicht' });
    await flush();
    expect(text()).toContain('Seite nicht gefunden');
    expect(container.querySelector('nav [aria-current="page"]')).toBeNull();
    expect(container.querySelector('main a[href="/"]')?.textContent).toBe('Zur Startseite');
  });
});

describe('top bar', () => {
  it('sits above the content and replaces the settings entry of the navigation', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();
    const bar = container.querySelector('vos-topbar');
    expect(bar).not.toBeNull();
    expect(bar!.compareDocumentPosition(container.querySelector('main')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const nav = container.querySelector('nav')!;
    expect(nav.textContent).not.toContain('Einstellungen');
    // Its only button shows or hides the labels of the rail.
    expect([...nav.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual(['Beschriftung der Seitenleiste']);
    // With initials the name is hidden text in the button, not aria-label (topbar.ts).
    expect(settingsButton(container)?.querySelector('.vh')?.textContent).toBe('E – Profil und Einstellungen');
  });

  it('has a button found by the name "Einstellungen", with a tooltip, that opens the settings', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();
    const shadow = container.querySelector('vos-topbar')!.shadowRoot!;
    const named = [...shadow.querySelectorAll('button')].filter((b) =>
      (b.getAttribute('aria-label') ?? b.textContent ?? '').includes('Einstellungen'),
    );
    expect(named).toHaveLength(1);
    expect(named[0]!.getAttribute('title')).toBe('E – Profil und Einstellungen');
    await click(named[0]!);
    expect(container.querySelector<HTMLElement>('[role="dialog"]')!.hidden).toBe(false);
  });

  it('shows the app grid from the core API and opens the settings menu from the profile button', async () => {
    stubApi({
      routes: {
        'GET /api/v1/topbar': () =>
          jsonResponse({
            account: { displayName: 'Erika' },
            coreUrl: 'http://localhost:8300',
            modules: [{ id: 'imkerei', name: { de: 'Imkerei', en: 'Beekeeping' }, url: 'http://imkerei-k7m2qx9a.localhost:8300/' }],
            counters: {},
          }),
      },
    });
    const { container } = await renderApp();
    await flush();
    const shadow = container.querySelector('vos-topbar')!.shadowRoot!;
    expect(shadow.querySelector('.app-name')?.textContent).toBe('Verein');
    expect(shadow.querySelector('.grid-btn')).not.toBeNull();
    expect(shadow.querySelector('.tile[aria-current="page"]')?.textContent).toContain('Verein');

    const panel = container.querySelector<HTMLElement>('[role="dialog"]')!;
    await click(settingsButton(container));
    expect(panel.hidden).toBe(false);
    expect(panel.querySelector('h2')?.textContent).toBe('Einstellungen');
    // The small menu of modules stays closed in the core.
    expect(shadow.querySelector<HTMLElement>('.profile')!.hidden).toBe(true);

    // A second press on the profile button closes the menu again.
    await act(async () => {
      settingsButton(container)!.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, composed: true }));
    });
    expect(panel.hidden).toBe(false);
    await click(settingsButton(container));
    expect(panel.hidden).toBe(true);
    expect(settingsButton(container)!.getAttribute('aria-expanded')).toBe('false');
  });

  it('closes the settings menu on a pointer outside', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();
    await click(settingsButton(container));
    const panel = container.querySelector<HTMLElement>('[role="dialog"]')!;
    expect(panel.hidden).toBe(false);
    await act(async () => {
      container.querySelector('main')!.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, composed: true }));
    });
    expect(panel.hidden).toBe(true);
  });
});

describe('settings menu', () => {
  it('opens, closes with Escape and returns focus', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();
    const trigger = settingsButton(container)!;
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
    expect((trigger.getRootNode() as ShadowRoot).activeElement).toBe(trigger);
  });

  it('switches to dark at once and remembers it', async () => {
    stubHealth();
    const { container } = await renderApp();
    await flush();
    expect(document.documentElement.classList.contains('dark')).toBe(false);
    const lightSurface = document.documentElement.style.getPropertyValue('--md-sys-color-surface');

    await click(settingsButton(container));
    await click(radio(container, 'vos-scheme', 'dark'));

    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(document.documentElement.style.getPropertyValue('--md-sys-color-surface')).not.toBe(
      lightSurface,
    );
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!)).toEqual({
      scheme: 'dark',
      language: 'de',
      rail: 'labels',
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

    await click(settingsButton(container));
    const offered = [...container.querySelectorAll<HTMLInputElement>('input[name="vos-language"]')].map((r) => r.value);
    expect(offered).toEqual(OFFERED);
    await click(radio(container, 'vos-language', 'en'));

    expect(text()).toContain('Welcome');
    expect(document.documentElement.lang).toBe('en');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
  });
});

describe('language of the account', () => {
  const PUT = 'PUT /api/v1/me/language';

  it('a change in the settings goes to the account and stays local', async () => {
    const bodies: unknown[] = [];
    stubApi({
      routes: {
        [PUT]: (init) => {
          bodies.push(JSON.parse(String(init?.body)));
          return new Response(null, { status: 204 });
        },
      },
    });
    const { container, text } = await renderApp();
    await flush();
    await click(settingsButton(container));
    expect(text()).toContain('Gilt für deinen Zugang, auch in den Modulen.');
    await click(radio(container, 'vos-language', 'en'));
    await flush();
    expect(bodies).toEqual([{ language: 'en' }]);
    expect(text()).toContain('Applies to your account, in the modules too.');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
  });

  it('applies locally and says so when the account does not take it', async () => {
    stubApi({ routes: { [PUT]: () => jsonResponse({ error: 'internal' }, 500) } });
    const { container, text } = await renderApp();
    await flush();
    await click(settingsButton(container));
    await click(radio(container, 'vos-language', 'en'));
    await flush();
    expect(text()).toContain('The language could not be saved to your account.');
    expect(document.documentElement.lang).toBe('en');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
  });

  it('follows the language the top bar announces and remembers it', async () => {
    const fetchMock = stubApi({
      routes: {
        'GET /api/v1/topbar': () =>
          jsonResponse({ account: { displayName: 'Erika', language: 'en' }, coreUrl: 'http://localhost:8300', modules: [], counters: {} }),
      },
    });
    const { text } = await renderApp();
    await flush();
    expect(text()).toContain('Welcome');
    expect(document.documentElement.lang).toBe('en');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
    // Taking the language of the account writes nothing back.
    expect(calls(fetchMock)).not.toContain(PUT);
  });

  it('ignores a language it does not offer', async () => {
    stubApi();
    const { text } = await renderApp();
    await flush();
    await act(async () => {
      document.dispatchEvent(new CustomEvent(TOPBAR_LANGUAGE_EVENT, { detail: { language: 'fr' } }));
    });
    await flush();
    expect(text()).toContain('Willkommen');
    expect(document.documentElement.lang).toBe('de');
    expect(window.localStorage.getItem(STORAGE_KEY)).toBeNull();
  });

  it('an event with en switches to English', async () => {
    stubApi();
    const { text } = await renderApp();
    await flush();
    await act(async () => {
      document.dispatchEvent(new CustomEvent(TOPBAR_LANGUAGE_EVENT, { detail: { language: 'en' } }));
    });
    await flush();
    expect(text()).toContain('Welcome');
    expect(JSON.parse(window.localStorage.getItem(STORAGE_KEY)!).language).toBe('en');
  });

  it('writes nothing to the core without a session', async () => {
    const fetchMock = stubApi({ status: SIGNED_OUT });
    const { container } = await renderApp({ path: '/anmelden' });
    await flush();
    const button = settingsButton(container);
    if (button) {
      await click(button);
      const en = radio(container, 'vos-language', 'en');
      if (en) await click(en);
      await flush();
    }
    expect(calls(fetchMock)).not.toContain(PUT);
  });
});
