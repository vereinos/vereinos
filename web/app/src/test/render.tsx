import { act, type ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter } from 'react-router';
import type { InitOptions } from 'i18next';
import { afterEach } from 'vitest';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import type { Settings } from '@/lib/settings';
import { SettingsProvider } from '@/lib/settings-context';

export interface Rendered {
  container: HTMLElement;
  root: Root;
  text: () => string;
}

const mounted: Root[] = [];
afterEach(() => {
  for (const root of mounted.splice(0)) act(() => root.unmount());
});

/** Minimal render helper on react-dom (no extra test library needed). */
export async function render(node: ReactNode): Promise<Rendered> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push(root);
  await act(async () => root.render(node));
  return { container, root, text: () => container.textContent ?? '' };
}

export function renderApp({
  path = '/',
  settings = { scheme: 'system', language: 'de' },
  i18nOptions,
}: {
  path?: string;
  settings?: Settings;
  i18nOptions?: InitOptions;
} = {}) {
  const i18n = createI18n(settings.language as Language, i18nOptions);
  return render(
    <I18nextProvider i18n={i18n}>
      <MemoryRouter initialEntries={[path]}>
        <SettingsProvider initial={settings}>
          <App />
        </SettingsProvider>
      </MemoryRouter>
    </I18nextProvider>,
  );
}

/** Lets pending promises (e.g. the health request) settle inside act(). */
export async function flush() {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
}

export async function click(el: Element | null) {
  if (!el) throw new Error('element not found');
  await act(async () => {
    (el as HTMLElement).click();
  });
}

/** fetch stub for GET /vos/health */
export function healthResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}
