import { afterEach, vi } from 'vitest';

// React's act() warns unless the environment declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

/** Simulated screen: width in CSS pixels and whether it is a touch screen. */
export const screen = { width: 1024, touch: false };

// jsdom has no matchMedia; enough for min-width, pointer and colour scheme.
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string) => ({
    get matches() {
      const min = /\(min-width:\s*(\d+)px\)/.exec(query);
      if (min) return screen.width >= Number(min[1]);
      if (query === '(pointer: coarse)') return screen.touch;
      return false;
    },
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }),
});

let visibility: DocumentVisibilityState = 'visible';
Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => visibility });

/** Switches the tab's visibility and fires visibilitychange. */
export function setVisibility(v: DocumentVisibilityState) {
  visibility = v;
  document.dispatchEvent(new Event('visibilitychange'));
}

afterEach(() => {
  document.body.innerHTML = '';
  document.head.querySelectorAll('script').forEach((s) => s.remove());
  window.localStorage.clear();
  window.sessionStorage.clear();
  screen.width = 1024;
  screen.touch = false;
  visibility = 'visible';
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});
