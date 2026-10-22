import { afterEach, vi } from 'vitest';
import { resetMedia } from './media';

// React's act() warns unless the environment declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  document.body.innerHTML = '';
  document.documentElement.className = '';
  document.documentElement.removeAttribute('style');
  window.localStorage.clear();
  resetMedia();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});
