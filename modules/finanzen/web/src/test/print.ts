import { vi } from 'vitest';
import type { FakeServer } from './fake-server';

export type FakeWindow = { opener: unknown; closed: boolean; location: { href: string }; document: { readyState: string }; close: () => void };

/** What the stubbed window.open and object URLs saw (as modules/spenden/web/src/test/print.ts). */
export interface Printing {
  window: FakeWindow;
  /** window.open answers null: a blocked pop-up. */
  blocked: boolean;
  urls: string[];
  blobs: Blob[];
  revoked: string[];
  /** How many calls the server had seen when a window opened. */
  callsAtOpen: number[];
}

/** Stubs window.open and object URLs for pages to print and files to save; call it after the server exists. */
export function stubPrinting(server: () => FakeServer): Printing {
  const p: Printing = {
    window: { opener: window, closed: false, location: { href: 'about:blank' }, document: { readyState: 'complete' }, close: vi.fn() },
    blocked: false,
    urls: [],
    blobs: [],
    revoked: [],
    callsAtOpen: [],
  };
  vi.stubGlobal(
    'open',
    vi.fn(() => {
      p.callsAtOpen.push(server().calls.length);
      return p.blocked ? null : p.window;
    }),
  );
  URL.createObjectURL = vi.fn((b: Blob) => {
    p.blobs.push(b);
    const u = `blob:https://finanzen.example/${p.urls.length}`;
    p.urls.push(u);
    return u;
  });
  URL.revokeObjectURL = vi.fn((u: string) => {
    p.revoked.push(u);
  });
  return p;
}
