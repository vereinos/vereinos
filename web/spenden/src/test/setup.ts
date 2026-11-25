import { afterEach, vi } from 'vitest';
import { resetSignIn } from '@/lib/session';

// React's act() warns unless the environment declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Leaving the app for /login is replaced, so tests can count it.
vi.mock('@/lib/navigate', () => ({ goTo: vi.fn() }));

// jsdom has no matchMedia; wide (the tables) is switched per test.
let wide = false;
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string) => ({
    matches: query.includes('min-width') ? wide : false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }),
});

/** Renders the lists as tables (true) or cards (false, the default). */
export function setWide(value: boolean) {
  wide = value;
}

afterEach(() => {
  document.body.innerHTML = '';
  window.sessionStorage.clear();
  wide = false;
  resetSignIn();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});
