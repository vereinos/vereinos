// jsdom has no matchMedia; tests switch the system colour scheme with setSystemDark().
let systemDark = false;
const listeners = new Set<() => void>();

export function setSystemDark(dark: boolean) {
  systemDark = dark;
  for (const l of listeners) l();
}

export function resetMedia() {
  systemDark = false;
  listeners.clear();
}

Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string) => ({
    get matches() {
      return query === '(prefers-color-scheme: dark)' && systemDark;
    },
    media: query,
    addEventListener: (_: string, l: () => void) => listeners.add(l),
    removeEventListener: (_: string, l: () => void) => listeners.delete(l),
    // The old API, which xterm still uses for the device pixel ratio.
    addListener: () => {},
    removeListener: () => {},
  }),
});
