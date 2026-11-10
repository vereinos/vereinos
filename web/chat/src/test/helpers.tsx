import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { I18nextProvider } from 'react-i18next';
import { MemoryRouter, useLocation } from 'react-router';
import type { InitOptions } from 'i18next';
import { afterEach, vi } from 'vitest';
import { App } from '@/app';
import { createI18n, type Language } from '@/i18n';
import type { Conversation, Message } from '@/lib/api';
import { ChatStore } from '@/lib/chat';
import { ChatProvider } from '@/lib/context';

export const ME = {
  subject: 'sub-me',
  name: 'Erika',
  core_url: 'https://verein.example',
  files: { max_bytes: 25 << 20, chunk_bytes: 2 << 20 },
};
export const PEOPLE = [
  { subject: 'sub-me', name: 'Erika' },
  { subject: 'sub-max', name: 'Max' },
  { subject: 'sub-zoe', name: 'Zoë' },
  { subject: 'sub-anna', name: 'Anna' },
];

export function conversation(over: Partial<Conversation> & { id: number }): Conversation {
  return {
    kind: 'direct',
    name: '',
    description: '',
    created_at: '2026-10-26T08:00:00Z',
    members: [
      { subject: 'sub-me', role: 'member' },
      { subject: 'sub-max', role: 'member' },
    ],
    last_message: null,
    last_read_message_id: 0,
    unread: 0,
    muted: false,
    role: null,
    ...over,
  };
}

export function message(over: Partial<Message> & { id: number }): Message {
  return {
    conversation_id: 1,
    author: 'sub-max',
    body: `Nachricht ${over.id}`,
    reply_to: null,
    edited_at: null,
    deleted_at: null,
    created_at: '2026-10-26T09:00:00Z',
    attachments: [],
    ...over,
  };
}

export function json(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

type Handler = (init?: RequestInit, url?: string) => Response | Promise<Response>;

/**
 * Stubs fetch by "METHOD path" (a route without query also answers the
 * path with one). Defaults: /me, one conversation, people, empty history.
 */
export function stubApi(routes: Record<string, Handler> = {}) {
  const defaults: Record<string, Handler> = {
    'GET /api/v1/me': () => json(ME),
    'GET /api/v1/conversations': () => json({ conversations: [conversation({ id: 1 })] }),
    'GET /api/v1/people': () => json({ people: PEOPLE }),
    'GET /api/v1/conversations/1/messages': () => json({ messages: [] }),
    'POST /logout': () => json(null, 204),
    'POST /api/v1/presence': () => json(null, 204),
  };
  const all = { ...defaults, ...routes };
  const mock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input);
    const method = init?.method ?? 'GET';
    const route = all[`${method} ${url}`] ?? all[`${method} ${url.split('?')[0]}`];
    if (route) return route(init, url);
    return json({ error: 'not_found' }, 404);
  });
  vi.stubGlobal('fetch', mock);
  return mock;
}

/**
 * Calls of the fetch mock as "METHOD url", without the signs of life
 * (POST /api/v1/presence) unless presence is set.
 */
export function calls(mock: ReturnType<typeof stubApi>, presence = false): string[] {
  return mock.mock.calls
    .map(([input, init]) => `${init?.method ?? 'GET'} ${String(input)}`)
    .filter((c) => presence || c !== 'POST /api/v1/presence');
}

export function body(init?: RequestInit): Record<string, unknown> {
  return JSON.parse(String(init?.body ?? '{}')) as Record<string, unknown>;
}

/** EventSource that tests drive by hand. */
export class FakeEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;
  static instances: FakeEventSource[] = [];

  readyState = FakeEventSource.CONNECTING;
  closed = false;
  private listeners = new Map<string, ((e: Event) => void)[]>();

  constructor(readonly url: string) {
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, fn: (e: Event) => void) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn]);
  }

  removeEventListener() {}

  close() {
    this.closed = true;
    this.readyState = FakeEventSource.CLOSED;
  }

  /** Delivers a server event. */
  async emit(type: string, data: unknown) {
    await act(async () => {
      for (const fn of this.listeners.get(type) ?? []) {
        fn(new MessageEvent(type, { data: JSON.stringify(data) }));
      }
    });
    await flush();
  }

  async open() {
    this.readyState = FakeEventSource.OPEN;
    await act(async () => {
      for (const fn of this.listeners.get('open') ?? []) fn(new Event('open'));
    });
  }

  /** The browser gave up (401, 503 or no network). */
  async fail() {
    this.readyState = FakeEventSource.CLOSED;
    await act(async () => {
      for (const fn of this.listeners.get('error') ?? []) fn(new Event('error'));
    });
    await flush();
  }

  static latest(): FakeEventSource {
    const es = FakeEventSource.instances.at(-1);
    if (!es) throw new Error('no EventSource');
    return es;
  }
}

export function stubEventSource() {
  FakeEventSource.instances = [];
  vi.stubGlobal('EventSource', FakeEventSource);
}

export interface Rendered {
  container: HTMLElement;
  store: ChatStore;
  text: () => string;
  /** The current route of the app. */
  path: () => string;
  /** The query of the current route, with "?" (or ""). */
  search: () => string;
}

const mounted: { root: Root; store: ChatStore }[] = [];
afterEach(() => {
  for (const m of mounted.splice(0)) {
    act(() => m.root.unmount());
    m.store.dispose();
  }
});

let currentPath = '/';
let currentSearch = '';
function PathProbe() {
  const location = useLocation();
  currentPath = location.pathname;
  currentSearch = location.search;
  return null;
}

/** Renders the app at path, lets it load and returns it. */
export async function renderApp({
  path = '/',
  language = 'de',
  i18nOptions,
  store = new ChatStore(),
}: { path?: string; language?: Language; i18nOptions?: InitOptions; store?: ChatStore } = {}): Promise<Rendered> {
  if (!(globalThis as { EventSource?: unknown }).EventSource || (globalThis.EventSource as unknown) !== FakeEventSource) {
    stubEventSource();
  }
  const container = document.createElement('div');
  document.body.append(container);
  const root = createRoot(container);
  mounted.push({ root, store });
  await act(async () =>
    root.render(
      <I18nextProvider i18n={createI18n(language, i18nOptions)}>
        <MemoryRouter initialEntries={[path]}>
          <ChatProvider store={store}>
            <App />
            <PathProbe />
          </ChatProvider>
        </MemoryRouter>
      </I18nextProvider>,
    ),
  );
  await flush();
  return {
    container,
    store,
    text: () => container.textContent ?? '',
    path: () => currentPath,
    search: () => currentSearch,
  };
}

/** Lets pending promises settle inside act(). */
export async function flush() {
  for (let i = 0; i < 3; i++) {
    await act(async () => {
      if (vi.isFakeTimers()) await vi.advanceTimersByTimeAsync(0);
      else await new Promise((resolve) => setTimeout(resolve, 0));
    });
  }
}

/** Moves fake time on by ms and lets the app react. */
export async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
  await flush();
}

export async function click(el: Element | null | undefined) {
  if (!el) throw new Error('element not found');
  await act(async () => {
    (el as HTMLElement).click();
  });
  await flush();
}

export function button(root: ParentNode, name: string): HTMLButtonElement {
  const b = [...root.querySelectorAll('button')].find(
    (e) => e.textContent?.trim() === name || e.getAttribute('aria-label') === name,
  );
  if (!b) throw new Error(`no button "${name}"`);
  return b;
}

/** Types into a textarea or input as a person would (React sees the change). */
export async function type(el: HTMLTextAreaElement | HTMLInputElement | null, value: string) {
  if (!el) throw new Error('field not found');
  await act(async () => {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  });
}

export async function key(el: Element | null, k: string, init: KeyboardEventInit = {}) {
  if (!el) throw new Error('element not found');
  await act(async () => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init }));
  });
  await flush();
}

/** All values in localStorage and sessionStorage. */
export function webStorage(): string[] {
  const out: string[] = [];
  for (const s of [window.localStorage, window.sessionStorage]) {
    for (let i = 0; i < s.length; i++) {
      const k = s.key(i)!;
      out.push(`${k}=${s.getItem(k)}`);
    }
  }
  return out;
}
