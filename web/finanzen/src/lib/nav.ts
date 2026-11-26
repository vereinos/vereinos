import type { Permissions } from './rights';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'add';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading. */
  needs?: Exclude<keyof Permissions, 'read'>;
}

/** The menu: every page needs the right to read, which the app checks first; booking also finanzen.buchen. */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.ledger', icon: 'list' },
  { to: '/book', labelKey: 'nav.book', icon: 'add', needs: 'book' },
];

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  return NAV_ITEMS.find((i) => pathname === i.to)?.to ?? null;
}
