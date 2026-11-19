// Critical administration only on a computer (docs/nur-am-computer.md): on
// a phone the pages show a notice instead of their writing controls. A
// guard rail of the surface, not a security boundary: the core does not
// look at the device.
import { apiCall } from './api';

/** The locked areas; the core checks the same list (core/internal/auth/desktop_view.go). */
export const DESKTOP_ONLY_AREAS = ['roles', 'accounts', 'modules', 'transport', 'domain', 'club', 'terminal', 'members', 'groups', 'backup'] as const;
export type DesktopOnlyArea = (typeof DESKTOP_ONLY_AREAS)[number];

/**
 * A phone: a coarse pointer and compact in one direction (Material 3
 * window size "compact", below 600 px). The width alone would lock narrow
 * desktop windows with a mouse, the pointer alone tablets; the height
 * catches phones held sideways.
 */
export const PHONE_QUERY = '(pointer: coarse) and (max-width: 599.98px), (pointer: coarse) and (max-height: 599.98px)';

function phoneQuery(): MediaQueryList | null {
  return typeof window.matchMedia === 'function' ? window.matchMedia(PHONE_QUERY) : null;
}

/** Whether the device counts as a phone now. */
export function isPhone(): boolean {
  return phoneQuery()?.matches === true;
}

/** Calls onChange when the device turns or the window changes so that isPhone may differ. */
export function watchPhone(onChange: () => void): () => void {
  const query = phoneQuery();
  if (!query) return () => {};
  query.addEventListener('change', onChange);
  return () => query.removeEventListener('change', onChange);
}

const KEY_PREFIX = 'vos.desktopView.';

/**
 * Whether this tab opened area anyway for account: the entry holds the
 * account ID, an entry of another account does not count.
 */
export function hasDesktopView(area: DesktopOnlyArea, accountId: string | undefined): boolean {
  if (!accountId) return false;
  try {
    return window.sessionStorage.getItem(KEY_PREFIX + area) === accountId;
  } catch {
    return false;
  }
}

function remember(area: DesktopOnlyArea, accountId: string): void {
  try {
    window.sessionStorage.setItem(KEY_PREFIX + area, accountId);
  } catch {
    // Without storage the area stays open until the page is left.
  }
}

/** Drops every exception of this tab, e.g. when signing out. */
export function forgetDesktopViews(): void {
  try {
    for (const area of DESKTOP_ONLY_AREAS) window.sessionStorage.removeItem(KEY_PREFIX + area);
  } catch {
    // Nothing was stored then.
  }
}

/**
 * Opens area on this phone anyway: POST /api/v1/auth/desktop-view records
 * it in the audit log; only after that is the exception kept for this
 * tab, this area and accountId. Throws ApiError like the other calls.
 */
export async function openDesktopView(area: DesktopOnlyArea, accountId: string): Promise<void> {
  await apiCall('POST', '/api/v1/auth/desktop-view', { area });
  remember(area, accountId);
}
