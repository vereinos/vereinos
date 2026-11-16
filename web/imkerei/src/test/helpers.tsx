import { QueryClientProvider } from '@tanstack/react-query';
import type { InitOptions } from 'i18next';
import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, type NavigateFunction, useLocation, useNavigate } from 'react-router';
import { afterEach, vi } from 'vitest';
import { createQueryClient } from '@/api/hooks';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import { bindAccount } from '@/lib/offline';
import { accountBound, syncNow } from '@/lib/sync';
import type { Me } from '@/types';

const mounted: { root: Root; container: HTMLElement }[] = [];

/**
 * Unmounts every app rendered so far and removes its container: a test
 * that renders several apps one after the other keeps only one running
 * (docs/tests-unter-last.md).
 */
export function unmountAll() {
  for (const { root, container } of mounted.splice(0)) {
    act(() => root.unmount());
    container.remove();
  }
}
afterEach(unmountAll);

/** As useMe after /api/me: binds the store and this tab to the account, so snapshots may be written. */
export async function bindTab(me: Me, now?: Date) {
  const binding = await bindAccount(me, now);
  if (binding.state === 'bound') {
    accountBound(me.account ?? '');
    // The run accountBound starts, done before the test goes on.
    await syncNow();
  }
  return binding;
}

let currentPath = '/';
let currentState: unknown = null;
let navigateTo: NavigateFunction | undefined;
function PathProbe() {
  const l = useLocation();
  currentPath = l.pathname + l.search;
  currentState = l.state;
  navigateTo = useNavigate();
  return null;
}

export interface Rendered {
  container: HTMLElement;
  text: () => string;
  path: () => string;
  /** The state of the current history entry (location.state). */
  state: () => unknown;
  /** Goes to path inside the app, keeping its query cache (as a link would); a number steps through the history (back/forward). */
  go: (to: string | number) => Promise<void>;
}

/**
 * Renders the app at path with a fresh query cache and lets it load; state
 * is the state of that history entry (as after "back" or a reload).
 */
export async function renderApp({
  path = '/',
  state,
  language = 'de',
  i18nOptions,
}: { path?: string; state?: unknown; language?: Language; i18nOptions?: InitOptions } = {}): Promise<Rendered> {
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push({ root, container });
  await act(async () =>
    root.render(
      <I18nextProvider i18n={createI18n(language, i18nOptions)}>
        <QueryClientProvider client={createQueryClient({ retry: false })}>
          <MemoryRouter initialEntries={[state === undefined ? path : { ...splitPath(path), state }]}>
            <App />
            <PathProbe />
          </MemoryRouter>
        </QueryClientProvider>
      </I18nextProvider>,
    ),
  );
  // /api/me binds the offline store (IndexedDB) before the pages load: more rounds.
  for (let i = 0; i < 3; i++) await flush();
  const go = async (to: string | number) => {
    await act(async () => {
      // Both branches are the same call: navigate has one overload for a path and one
      // for a step in the history, and TypeScript picks one only for a narrowed type.
      await (typeof to === 'number' ? navigateTo?.(to) : navigateTo?.(to));
    });
    await flush();
  };
  return { container, text: () => container.textContent ?? '', path: () => currentPath, state: () => currentState, go };
}

function splitPath(path: string): { pathname: string; search: string } {
  const at = path.indexOf('?');
  return at < 0 ? { pathname: path, search: '' } : { pathname: path.slice(0, at), search: path.slice(at) };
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
