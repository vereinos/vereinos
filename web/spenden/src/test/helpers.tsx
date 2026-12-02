import { type QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, vi } from 'vitest';
import { createQueryClient } from '@/api/hooks';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';

const mounted: { root: Root; container: HTMLElement }[] = [];

/** Unmounts every app rendered so far and removes its container. */
export function unmountAll() {
  for (const { root, container } of mounted.splice(0)) {
    act(() => root.unmount());
    container.remove();
  }
}
afterEach(unmountAll);

let currentPath = '/';
function PathProbe() {
  const l = useLocation();
  currentPath = l.pathname + l.search;
  return null;
}

export interface Rendered {
  container: HTMLElement;
  /** The query cache of the app, to check what it keeps. */
  client: QueryClient;
  text: () => string;
  path: () => string;
}

/** Renders the app at path with a fresh query cache and lets it load. */
export async function renderApp({ path = '/', language = 'de' }: { path?: string; language?: Language } = {}): Promise<Rendered> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push({ root, container });
  const client = createQueryClient({ retry: false });
  await act(async () =>
    root.render(
      <I18nextProvider i18n={createI18n(language)}>
        <QueryClientProvider client={client}>
          <MemoryRouter initialEntries={[path]}>
            <App />
            <PathProbe />
          </MemoryRouter>
        </QueryClientProvider>
      </I18nextProvider>,
    ),
  );
  for (let i = 0; i < 3; i++) await flush();
  return { container, client, text: () => container.textContent ?? '', path: () => currentPath };
}

const realSetTimeout = globalThis.setTimeout;

/**
 * Lets pending promises and renders settle. Under a fake setTimeout a real
 * setTimeout(0) would never fire, so it runs the due fake timers instead
 * (many tests fake only Date; for them it waits as before).
 */
export async function flush() {
  for (let i = 0; i < 6; i++) {
    await act(async () => {
      if (vi.isFakeTimers() && globalThis.setTimeout !== realSetTimeout) await vi.advanceTimersByTimeAsync(0);
      else await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

/**
 * Flushes until cond holds, for steps that take more rounds than one flush
 * (a query loaded anew after a command). Throws after timeout ms. Measured
 * with performance.now(): Date.now() stands still in tests that fake Date.
 */
export async function until(cond: () => boolean | Promise<boolean>, { timeout = 5000 }: { timeout?: number } = {}) {
  const end = performance.now() + timeout;
  while (!(await cond())) {
    if (performance.now() > end) throw new Error(`condition not met within ${timeout} ms`);
    await flush();
  }
}

/**
 * Calls get until it no longer throws and returns its result, as in
 * eventually(() => field(root, 'Name')): how many flushes a page needs to
 * load varies under load (docs/tests-unter-last.md). After timeout ms the
 * last error of get is thrown.
 */
export async function eventually<T>(get: () => T, { timeout = 5000 }: { timeout?: number } = {}): Promise<T> {
  const end = performance.now() + timeout;
  for (;;) {
    try {
      return get();
    } catch (e) {
      if (performance.now() > end) throw e;
    }
    await flush();
  }
}

/**
 * Renders the app once at path and removes it again, for beforeAll. The
 * first render in a test file is several times slower than the next ones
 * (cold JIT, first run of i18n and the components); under load that alone
 * can exceed the timeout of whichever test comes first, and a test cut off
 * keeps running into the next ones (docs/tests-unter-last.md). prepare
 * stubs the API (a FakeServer); with ready it waits until the page shows
 * its data, so that its components are warm too.
 */
export async function warmUp(path: string, prepare: () => void, ready?: (page: HTMLElement) => boolean) {
  prepare();
  const app = await renderApp({ path });
  if (ready) await until(() => ready(app.container));
  unmountAll();
  // Each test starts from its own FakeServer.
  vi.unstubAllGlobals();
}

export async function click(el: Element | null | undefined) {
  if (!el) throw new Error('element not found');
  await act(async () => {
    (el as HTMLElement).click();
  });
  await flush();
}

/**
 * Chooses the entry of the module menu with this label as <vos-nav> does on
 * a plain click (sdk/nav.md): a cancelable vos-nav-navigate with its href.
 */
export async function menu(root: ParentNode, label: string) {
  const nav = root.querySelector('vos-nav');
  const entry = [...(nav?.children ?? [])].find((a) => a.textContent === label);
  if (!nav || !entry) throw new Error(`no menu entry "${label}"`);
  const href = new URL(entry.getAttribute('href') ?? '', window.location.href).href;
  await act(async () => {
    nav.dispatchEvent(new CustomEvent('vos-nav-navigate', { bubbles: true, composed: true, cancelable: true, detail: { href } }));
  });
  await flush();
}

/**
 * Buttons and links of the page itself. The children of <vos-nav> are not
 * shown: the element draws its own links in its shadow DOM (sdk/nav.md).
 */
function reachable(root: ParentNode): Element[] {
  return [...root.querySelectorAll('button, a')].filter((e) => !e.closest('vos-nav'));
}

function named(el: Element, name: string) {
  return el.textContent?.trim() === name || el.getAttribute('aria-label') === name;
}

export function button(root: ParentNode, name: string): HTMLElement {
  const b = reachable(root).find((e) => named(e, name));
  if (!b) throw new Error(`no button or link "${name}"`);
  return b as HTMLElement;
}

export function queryButton(root: ParentNode, name: string): HTMLElement | undefined {
  return reachable(root).find((e) => named(e, name)) as HTMLElement | undefined;
}

/** The control a <label> with this text points at. */
export function field<T extends HTMLElement = HTMLInputElement>(root: ParentNode, label: string): T {
  const l = [...root.querySelectorAll('label')].find((e) => e.textContent?.trim() === label);
  if (!l) throw new Error(`no label "${label}"`);
  const target = l.htmlFor ? document.getElementById(l.htmlFor) : l.querySelector('input');
  if (!target) throw new Error(`label "${label}" points at nothing`);
  return target as T;
}

/** Types into a field or picks a value of a select, as a person would. */
export async function type(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  await act(async () => {
    const proto =
      el instanceof HTMLTextAreaElement
        ? HTMLTextAreaElement.prototype
        : el instanceof HTMLSelectElement
          ? HTMLSelectElement.prototype
          : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value);
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }));
  });
}

/** Submits the form of the page with its submit button. */
export async function submit(root: ParentNode, name: string) {
  const b = [...root.querySelectorAll('button[type="submit"]')].find((e) => named(e, name));
  if (!b) throw new Error(`no submit button "${name}"`);
  await click(b);
}

/** The names of the buttons and links one can reach (not in a closed dialog). */
export function controls(root: ParentNode): string[] {
  return reachable(root)
    .filter((e) => !e.closest('dialog:not([open])'))
    .map((e) => e.textContent?.trim() || e.getAttribute('aria-label') || '');
}

/** The open dialog. */
export function openDialog(root: ParentNode = document): HTMLDialogElement {
  const d = root.querySelector<HTMLDialogElement>('dialog[open]');
  if (!d) throw new Error('no open dialog');
  return d;
}

/** The fieldset of a question (its legend). */
export function question(root: ParentNode, text: string): HTMLFieldSetElement {
  const f = [...root.querySelectorAll('fieldset')].find((e) => e.querySelector('legend')?.textContent?.trim() === text);
  if (!f) throw new Error(`no question "${text}"`);
  return f as HTMLFieldSetElement;
}

/** Answers a yes/no question: true clicks "Ja", false "Nein". */
export async function answer(root: ParentNode, text: string, yes: boolean) {
  await click(question(root, text).querySelectorAll('input[type="radio"]')[yes ? 0 : 1]);
}

/** The text with the spaces of Intl (no-break spaces in "12,50 €") as plain ones. */
export function plain(s: string): string {
  return s.replace(/\s/g, ' ');
}
