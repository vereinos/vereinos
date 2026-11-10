/** Esc and then Tab within this many milliseconds leaves the terminal. */
export const LEAVE_WINDOW_MS = 1000;

export type LeaveDirection = 'forward' | 'backward';

/**
 * The key handler of the focus trap (WCAG 2.1.2), for
 * Terminal.attachCustomKeyEventHandler: Tab and Shift+Tab go to the shell,
 * but Esc and then, within a second, Tab or Shift+Tab leave the terminal,
 * as in CodeMirror. The Esc still goes to the shell, the Tab after it does
 * not. Returns false for the events xterm must not handle.
 */
export function createLeaveHandler(
  onLeave: (direction: LeaveDirection) => void,
  now: () => number = () => performance.now(),
): (event: KeyboardEvent) => boolean {
  let escapeAt = Number.NEGATIVE_INFINITY;
  return (event) => {
    if (event.type !== 'keydown') return true;
    const modified = event.ctrlKey || event.altKey || event.metaKey;
    if (event.key === 'Escape' && !modified && !event.shiftKey) {
      escapeAt = now();
      return true;
    }
    if (event.key === 'Tab' && !modified && now() - escapeAt <= LEAVE_WINDOW_MS) {
      escapeAt = Number.NEGATIVE_INFINITY;
      event.preventDefault();
      onLeave(event.shiftKey ? 'backward' : 'forward');
      return false;
    }
    // Shift on its way to Shift+Tab keeps the Esc; any other key ends it.
    if (event.key !== 'Shift') escapeAt = Number.NEGATIVE_INFINITY;
    return true;
  };
}
