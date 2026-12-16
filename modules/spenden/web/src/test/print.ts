import { vi } from 'vitest';
import type { FakeServer } from './fake-server';

export type FakeWindow = { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void };

/** What the stubbed window.open and object URLs saw. */
export interface Printing {
  window: FakeWindow;
  urls: string[];
  blobs: Blob[];
  /** How many POSTs the server had seen when a window opened. */
  postsAtOpen: number[];
  /** How many calls of any kind the server had seen when a window opened. */
  callsAtOpen: number[];
}

/**
 * Stubs window.open and object URLs for pages to print; call it in
 * beforeEach after the server exists (server() is read at each opening).
 */
export function stubPrinting(server: () => FakeServer): Printing {
  const p: Printing = {
    window: { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() },
    urls: [],
    blobs: [],
    postsAtOpen: [],
    callsAtOpen: [],
  };
  vi.stubGlobal(
    'open',
    vi.fn(() => {
      p.postsAtOpen.push(server().calls.filter((c) => c.method === 'POST').length);
      p.callsAtOpen.push(server().calls.length);
      return p.window;
    }),
  );
  URL.createObjectURL = vi.fn((b: Blob) => {
    p.blobs.push(b);
    const u = `blob:https://spenden.example/${p.urls.length}`;
    p.urls.push(u);
    return u;
  });
  URL.revokeObjectURL = vi.fn();
  return p;
}
