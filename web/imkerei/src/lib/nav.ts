import { RIGHT_PRINT, RIGHT_READ } from '@/types';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'home' | 'map' | 'list' | 'drop' | 'inventory' | 'chart' | 'description';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** The right a person needs to see the entry. */
  right: string;
}

const ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.overview', icon: 'home', right: RIGHT_READ },
  { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', right: RIGHT_READ },
  { to: '/hives', labelKey: 'nav.hives', icon: 'list', right: RIGHT_READ },
  // Before Futtersorten: with more than five entries <vos-nav> shows four and puts the rest under "Mehr",
  // and the stock is used more often than the feed types; the harvests come once a few times a year.
  // Short: <vos-nav> has one text per entry and the mobile bar cuts long ones; the page carries the full name.
  { to: '/inventory', labelKey: 'nav.inventory', icon: 'inventory', right: RIGHT_READ },
  { to: '/harvests', labelKey: 'nav.harvests', icon: 'chart', right: RIGHT_READ },
  { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'drop', right: RIGHT_READ },
  { to: '/medicine-records', labelKey: 'nav.medicineRecords', icon: 'description', right: RIGHT_PRINT },
];

/** The menu entries a person with these rights sees, in their order. */
export function navItems(rights: readonly string[]): NavItem[] {
  return ITEMS.filter((item) => rights.includes(item.right));
}

const under = (pathname: string, base: string) => pathname === base || pathname.startsWith(`${base}/`);

/** The `to` of the entry a path belongs to; null for paths outside the menu (the 404 page). */
export function activeItem(pathname: string): string | null {
  if (pathname === '/') return '/';
  // The wizard starts at the apiary but belongs to the harvests.
  if (under(pathname, '/harvests') || /^\/apiaries\/[^/]+\/harvests\/new$/.test(pathname)) return '/harvests';
  if (under(pathname, '/apiaries')) return '/apiaries';
  // Inspections belong to their hive.
  if (under(pathname, '/hives') || pathname.startsWith('/inspections/')) return '/hives';
  if (pathname === '/feed-types') return '/feed-types';
  // The own products are managed from the stock.
  if (pathname === '/inventory' || pathname === '/treatment-products') return '/inventory';
  // The keeper data form belongs to the medicine record.
  if (under(pathname, '/medicine-records')) return '/medicine-records';
  return null;
}
