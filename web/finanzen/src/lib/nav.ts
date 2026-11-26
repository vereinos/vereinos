import type { Permissions } from './rights';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'add' | 'chart' | 'settings';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading. */
  needs?: Exclude<keyof Permissions, 'read'>;
  /** Further paths on which the entry is the active one. */
  also?: readonly string[];
}

/**
 * The menu: every page needs the right to read, which the app checks
 * first; booking also finanzen.buchen, the setup finanzen.einrichten.
 */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.ledger', icon: 'list', also: ['/count'] },
  { to: '/book', labelKey: 'nav.book', icon: 'add', needs: 'book' },
  { to: '/overview', labelKey: 'nav.overview', icon: 'chart' },
  { to: '/settings', labelKey: 'nav.setup', icon: 'settings', needs: 'setup', also: ['/accounts', '/categories', '/setup'] },
];

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  return NAV_ITEMS.find((i) => pathname === i.to || i.also?.includes(pathname))?.to ?? null;
}
