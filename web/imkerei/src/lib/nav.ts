import { RIGHT_HELP, RIGHT_PRINT, RIGHT_READ, RIGHT_SALES, RIGHT_WRITE } from '@/types';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'home' | 'map' | 'list' | 'drop' | 'inventory' | 'chart' | 'description';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** The rights of which a person needs one to see the entry. */
  rights: readonly string[];
}

const ITEMS: readonly NavItem[] = [
  // "Übersicht" with the right to read; with the help right alone the start is "Heute" (navItems).
  { to: '/', labelKey: 'nav.overview', icon: 'home', rights: [RIGHT_READ, RIGHT_HELP] },
  { to: '/apiaries', labelKey: 'nav.apiaries', icon: 'map', rights: [RIGHT_READ, RIGHT_HELP] },
  { to: '/hives', labelKey: 'nav.hives', icon: 'list', rights: [RIGHT_READ] },
  // Before Futtersorten: with more than five entries <vos-nav> shows four and puts the rest under "Mehr",
  // and the stock is used more often than the feed types; the harvests come once a few times a year.
  // Short: <vos-nav> has one text per entry and the mobile bar cuts long ones; the page carries the full name.
  { to: '/inventory', labelKey: 'nav.inventory', icon: 'inventory', rights: [RIGHT_READ] },
  { to: '/harvests', labelKey: 'nav.harvests', icon: 'chart', rights: [RIGHT_READ] },
  // Lots, fillings and labels are the keeper's own: the right to write.
  { to: '/honey', labelKey: 'nav.honey', icon: 'drop', rights: [RIGHT_WRITE] },
  // Sales, customers and prices: a right of their own, which a person may hold alone (the quick sale is the start then).
  { to: '/sales', labelKey: 'nav.sales', icon: 'description', rights: [RIGHT_SALES] },
  { to: '/feed-types', labelKey: 'nav.feedTypes', icon: 'drop', rights: [RIGHT_READ] },
  // The keeper's own apiaries only: never with the help right alone.
  { to: '/year-report', labelKey: 'nav.yearReport', icon: 'chart', rights: [RIGHT_READ] },
  { to: '/medicine-records', labelKey: 'nav.medicineRecords', icon: 'description', rights: [RIGHT_PRINT] },
];

/** The menu entries a person with these rights sees, in their order. */
export function navItems(rights: readonly string[]): NavItem[] {
  const today = helpOnly(rights);
  return ITEMS.filter((item) => item.rights.some((r) => rights.includes(r))).map((item) =>
    today && item.to === '/' ? { ...item, labelKey: 'nav.today' } : item,
  );
}

/** Whether a person may only help at shared apiaries: the help right without the read right. */
export function helpOnly(rights: readonly string[]): boolean {
  return !rights.includes(RIGHT_READ) && rights.includes(RIGHT_HELP);
}

/** Whether a person may only sell: the sales right without the read or the help right; the start is the quick sale. */
export function salesOnly(rights: readonly string[]): boolean {
  return rights.includes(RIGHT_SALES) && !rights.includes(RIGHT_READ) && !rights.includes(RIGHT_HELP);
}

const under = (pathname: string, base: string) => pathname === base || pathname.startsWith(`${base}/`);

/** The `to` of the entry a path belongs to; null for paths outside the menu (the 404 page). */
export function activeItem(pathname: string): string | null {
  if (pathname === '/') return '/';
  // The wizard starts at the apiary but belongs to the harvests.
  if (under(pathname, '/harvests') || /^\/apiaries\/[^/]+\/harvests\/new$/.test(pathname)) return '/harvests';
  if (under(pathname, '/apiaries')) return '/apiaries';
  if (under(pathname, '/honey')) return '/honey';
  if (under(pathname, '/sales')) return '/sales';
  // Inspections belong to their hive.
  if (under(pathname, '/hives') || pathname.startsWith('/inspections/')) return '/hives';
  if (pathname === '/feed-types') return '/feed-types';
  // The own products and the varroa thresholds are managed from the stock.
  if (pathname === '/inventory' || pathname === '/treatment-products' || pathname === '/varroa-thresholds') return '/inventory';
  // The keeper data form belongs to the medicine record.
  if (under(pathname, '/medicine-records')) return '/medicine-records';
  if (pathname === '/year-report') return '/year-report';
  return null;
}
