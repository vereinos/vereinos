import type { Permissions } from './rights';

/** The symbols of <vos-nav> this app uses (sdk/nav.md). */
export type NavIcon = 'list' | 'people' | 'description' | 'inventory' | 'settings' | 'info';

export interface NavItem {
  to: string;
  labelKey: string;
  icon: NavIcon;
  /** Shown only with this permission besides reading. */
  needs?: Exclude<keyof Permissions, 'read'>;
}

/** The menu: every page needs the right to read, which the app checks first; the import also spenden.verwalten, the setup wizard spenden.einrichten. */
export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/', labelKey: 'nav.donations', icon: 'list' },
  { to: '/donors', labelKey: 'nav.donors', icon: 'people' },
  { to: '/receipts', labelKey: 'nav.receipts', icon: 'description' },
  { to: '/import', labelKey: 'nav.import', icon: 'inventory', needs: 'manage' },
  { to: '/settings', labelKey: 'nav.settings', icon: 'settings' },
  { to: '/setup', labelKey: 'nav.setup', icon: 'info', needs: 'setup' },
];

/** Pages below an entry of the menu, by the `to` of that entry. */
const BELOW: Record<string, string> = { '/donor': '/donors', '/run': '/receipts', '/numbers': '/receipts' };

/** The `to` of the entry a path belongs to; null for paths outside the menu. */
export function activeItem(pathname: string): string | null {
  if (BELOW[pathname]) return BELOW[pathname];
  return NAV_ITEMS.find((i) => pathname === i.to)?.to ?? null;
}
