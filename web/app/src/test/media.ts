// jsdom has no matchMedia; tests switch the system colour scheme with
// setSystemDark() and the device with setDevice(). Without setDevice the
// device is a computer with a mouse (1280 × 800, fine pointer).
let systemDark = false;
interface Device {
  width: number;
  height: number;
  coarse: boolean;
}
const COMPUTER: Device = { width: 1280, height: 800, coarse: false };
let device: Device = COMPUTER;
type Listener = (event: { matches: boolean; media: string }) => void;
const listeners = new Map<Listener, string>();

function notify() {
  for (const [l, query] of listeners) l({ matches: evaluate(query), media: query });
}

export function setSystemDark(dark: boolean) {
  systemDark = dark;
  notify();
}

/** Turns or swaps the device; the listeners hear it as a change event. */
export function setDevice(next: Device) {
  device = next;
  notify();
}

export function resetMedia() {
  systemDark = false;
  device = COMPUTER;
  listeners.clear();
}

/** One feature such as (max-width: 599.98px); unknown features never match. */
function feature(f: string): boolean {
  const m = /^\(\s*([a-z-]+)\s*:\s*([^)]+?)\s*\)$/.exec(f.trim());
  if (!m) return false;
  const [, name, value] = m;
  switch (name) {
    case 'prefers-color-scheme':
      return value === 'dark' && systemDark;
    case 'pointer':
      return value === (device.coarse ? 'coarse' : 'fine');
    case 'max-width':
      return device.width <= parseFloat(value!);
    case 'max-height':
      return device.height <= parseFloat(value!);
  }
  return false;
}

/** A media query list: any of its comma-separated queries, each a chain of "and". */
export function evaluate(query: string): boolean {
  return query.split(',').some((q) => q.split(/\s+and\s+/).every(feature));
}

Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: (query: string) => ({
    get matches() {
      return evaluate(query);
    },
    media: query,
    addEventListener: (_: string, l: Listener) => listeners.set(l, query),
    removeEventListener: (_: string, l: Listener) => listeners.delete(l),
    // The old API, which xterm still uses for the device pixel ratio.
    addListener: () => {},
    removeListener: () => {},
  }),
});

/** A phone upright as in the mobile projects of the browser check. */
export const PHONE = { width: 360, height: 780, coarse: true };
