import { RIGHT_PRINT, RIGHT_READ } from '@/types';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'map' | 'list' | 'inventory' | 'description';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** The right a person needs to see the entry. */
  right: string;
}

const ITEMS: readonly NavItem[] = [
  { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', right: RIGHT_READ },
  { to: '/hives', labelKey: 'nav.hives', icon: 'list', right: RIGHT_READ },
  { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'inventory', right: RIGHT_READ },
  { to: '/treatment-products', labelKey: 'nav.treatmentProducts', icon: 'inventory', right: RIGHT_READ },
  { to: '/medicine-records', labelKey: 'nav.medicineRecords', icon: 'description', right: RIGHT_PRINT },
];

/** The menu entries a person with these rights sees, in their order. */
export function navItems(rights: readonly string[]): NavItem[] {
  return ITEMS.filter((item) => rights.includes(item.right));
}

const under = (pathname: string, base: string) => pathname === base || pathname.startsWith(`${base}/`);

/** The `to` of the entry a path belongs to; null for paths outside the menu (the 404 page). */
export function activeItem(pathname: string): string | null {
  if (pathname === '/' || under(pathname, '/apiaries')) return '/apiaries';
  // Inspections belong to their hive.
  if (under(pathname, '/hives') || pathname.startsWith('/inspections/')) return '/hives';
  if (pathname === '/feed-types') return '/feed-types';
  if (pathname === '/treatment-products') return '/treatment-products';
  // The keeper data form belongs to the medicine record.
  if (under(pathname, '/medicine-records')) return '/medicine-records';
  return null;
}
