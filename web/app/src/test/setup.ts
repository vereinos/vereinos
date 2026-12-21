import { afterEach, vi } from 'vitest';
import { resetCoreVersion } from '@/lib/core-version';
import { resetMedia } from './media';

// React's act() warns unless the environment declares it.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  document.body.innerHTML = '';
  document.documentElement.className = '';
  document.documentElement.removeAttribute('style');
  window.localStorage.clear();
  resetMedia();
  resetCoreVersion();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  // After restoreAllMocks: a test may have replaced the getter.
  window.sessionStorage.clear();
});

// jsdom has no showModal()/close(); enough of <dialog> for the components.
if (typeof HTMLDialogElement !== 'undefined' && typeof HTMLDialogElement.prototype.showModal !== 'function') {
  HTMLDialogElement.prototype.showModal = function showModal(this: HTMLDialogElement) {
    this.setAttribute('open', '');
  };
  HTMLDialogElement.prototype.close = function close(this: HTMLDialogElement) {
    this.removeAttribute('open');
    this.dispatchEvent(new Event('close'));
  };
}

// jsdom constructs stylesheets but has no adoptedStyleSheets; enough of it
// for the style shim of the terminal (src/terminal/styles.ts).
if (!Array.isArray((document as { adoptedStyleSheets?: unknown }).adoptedStyleSheets)) {
  const adopted = new WeakMap<Document, CSSStyleSheet[]>();
  Object.defineProperty(Document.prototype, 'adoptedStyleSheets', {
    configurable: true,
    get(this: Document) {
      return adopted.get(this) ?? [];
    },
    set(this: Document, sheets: CSSStyleSheet[]) {
      adopted.set(this, [...sheets]);
    },
  });
}

// jsdom has no canvas and says so on every call (xterm measures with one);
// null is what it returns anyway.
HTMLCanvasElement.prototype.getContext = (() => null) as typeof HTMLCanvasElement.prototype.getContext;
