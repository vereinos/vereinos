import 'fake-indexeddb/auto';
import { afterEach, vi } from 'vitest';
import { resetHarvestReminders } from '@/lib/harvests';
import { resetQueue } from '@/lib/queue';
import { resetSignIn } from '@/lib/session';
import { resetSync } from '@/lib/sync';

// React's act() warns unless the environment declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Leaving the app for /login is replaced, so tests can count it.
vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

// jsdom has no matchMedia.
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }),
});

let online = true;
Object.defineProperty(navigator, 'onLine', { configurable: true, get: () => online });

/** Switches the network and fires online/offline. */
export function setOnline(value: boolean) {
  online = value;
  window.dispatchEvent(new Event(value ? 'online' : 'offline'));
}

afterEach(async () => {
  resetSync();
  await resetQueue();
  document.body.innerHTML = '';
  document.head.querySelectorAll('script').forEach((s) => s.remove());
  window.localStorage.clear();
  window.sessionStorage.clear();
  online = true;
  resetSignIn();
  resetHarvestReminders();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});
