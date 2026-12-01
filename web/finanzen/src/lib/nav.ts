import type { Permissions } from './rights';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'add' | 'chart' | 'inventory' | 'settings';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides access. */
  needs?: Extract<keyof Permissions, 'read' | 'book' | 'setup'>;
  /** Further paths on which the entry is the active one. */
  also?: readonly string[];
  /** Also active on every path below to ("/inbox/12"). */
  below?: boolean;
}

/**
 * The menu: every page needs access (finanzen.lesen or a sub cash box),
 * which the app checks first; the overview finanzen.lesen (closed to a
 * sub cash box), booking finanzen.buchen or at least one own sub cash
 * box (Permissions.book), the setup finanzen.einrichten. The ledger
 * inbox needs finanzen.lesen like the overview; it stands after it, so
 * with the pages of the group the overview keeps its place in the bar and
 * the inbox goes under "Mehr" before the setup (sdk/nav.md).
 */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.ledger', icon: 'list', also: ['/count', '/approvals'] },
  { to: '/book', labelKey: 'nav.book', icon: 'add', needs: 'book' },
  { to: '/overview', labelKey: 'nav.overview', icon: 'chart', needs: 'read', also: ['/closing', '/audit', '/budget', '/reserves'] },
  { to: '/inbox', labelKey: 'nav.inbox', icon: 'inventory', needs: 'read', below: true },
  { to: '/settings', labelKey: 'nav.setup', icon: 'settings', needs: 'setup', also: ['/accounts', '/categories', '/setup'] },
];

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  return NAV_ITEMS.find((i) => pathname === i.to || i.also?.includes(pathname) || (i.below && pathname.startsWith(`${i.to}/`)))?.to ?? null;
}
