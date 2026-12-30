import { Activity, ArrowRightLeft, Bell, Mails, Blocks, Building2, CalendarDays, DatabaseBackup, Eraser, FileDown, FileUp, House, Inbox, KeyRound, LayoutGrid, Network, ScrollText, ShieldCheck, SquareTerminal, Users, UsersRound, type LucideIcon } from 'lucide-react';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { ADMIN_PATH, CLUB_PATH } from '@/lib/admin';
import { RIGHT_AI_MANAGE } from '@/lib/ai';
import { BACKUP_PATH } from '@/lib/backup';
import { BROADCAST_PATH, RIGHT_MAIL_BROADCAST } from '@/lib/broadcast';
import { CALENDAR_PATH } from '@/lib/calendar';
import { DEPARTMENTS_PATH, RIGHT_DEPARTMENTS_WRITE } from '@/lib/departments';
import { EXPORT_PATH } from '@/lib/club-export';
import { IMPORT_PATH } from '@/lib/club-import';
import { RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { ERASURES_PATH } from '@/lib/erasures';
import { GROUPS_PATH, RIGHT_GROUPS_READ } from '@/lib/groups';
import { INBOX_PATH } from '@/lib/inbox';
import { INBOX_ADMIN_PATH, RIGHT_INBOX_MANAGE } from '@/lib/inbox-admin';
import { RIGHT_CLUB_WRITE } from '@/lib/club';
import { RIGHT_SYSTEM_READ } from '@/lib/domain';
import { MEMBERS_PATH } from '@/lib/members';
import { MODULES_PATH, RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { NOTIFICATIONS_PATH } from '@/lib/notifications';
import { RECORDS_PATH } from '@/lib/records';
import { SYSTEM_PATH } from '@/lib/system';
import { RIGHT_TERMINAL_USE, TERMINAL_PATH } from '@/lib/terminal';
import { RIGHT_TRANSPORT_APPLY, TRANSPORT_PATH } from '@/lib/transport';
import { RIGHT_ACCOUNTS_MANAGE, RIGHT_ACCOUNTS_READ, RIGHT_MEMBERS_READ, RIGHT_ROLES_READ, ROLES_PATH } from '@/lib/roles';

/** Pages whose access does not follow from core rights alone. */
export type DestinationAccess = 'export' | 'import';

export interface Destination {
  to: string;
  /** i18n key of the label */
  label: string;
  icon: LucideIcon;
  /** Shown only with at least one of these rights; without anyOf for every signed-in account. */
  anyOf?: readonly string[];
  /**
   * anyOf counts also when held only for some departments
   * (hasAnyRightSomewhere): only for pages whose API the core filters by
   * the scope.
   */
  somewhere?: true;
  /** Shown by useExportAccess or useImportAccess instead of anyOf. */
  access?: DestinationAccess;
  /** i18n key of a sentence for the tile on the start page of the administration. */
  hint?: string;
  /** Router state of the link, e.g. to start the setup wizard again. */
  linkState?: unknown;
  /**
   * Pages that share this destination, each with its own rights and tile:
   * the destination leads to the first one allowed and is current on all
   * of them; the pages link each other (StructureTabs).
   */
  sections?: Destination[];
}

/** Departments and groups: one destination "Structure" in the navigation, a tile each on the start page. */
export const STRUCTURE_SECTIONS: Destination[] = [
  {
    to: DEPARTMENTS_PATH,
    label: 'nav.departments',
    icon: Network,
    anyOf: [RIGHT_MEMBERS_READ, RIGHT_DEPARTMENTS_WRITE],
    hint: 'admin.home.departments',
  },
  { to: GROUPS_PATH, label: 'nav.groups', icon: UsersRound, anyOf: [RIGHT_GROUPS_READ], hint: 'admin.home.groups' },
];

/** The list of people and the other access: one destination "People", a tile each on the start page. */
export const PEOPLE_SECTIONS: Destination[] = [
  { to: MEMBERS_PATH, label: 'nav.people', icon: Users, anyOf: [RIGHT_MEMBERS_READ], somewhere: true, hint: 'admin.home.people' },
  { to: ACCOUNTS_PATH, label: 'nav.otherAccess', icon: KeyRound, anyOf: [RIGHT_ACCOUNTS_READ], hint: 'admin.home.otherAccess' },
];

/** The members' area: for every signed-in account. */
export const MEMBER_DESTINATIONS: Destination[] = [
  { to: '/', label: 'nav.desk', icon: House },
  { to: CALENDAR_PATH, label: 'nav.calendar', icon: CalendarDays },
  { to: INBOX_PATH, label: 'nav.inbox', icon: Inbox },
  { to: NOTIFICATIONS_PATH, label: 'nav.notifications', icon: Bell },
];

/**
 * The administration area under /verwaltung. The navigation rail from 600px
 * shows all of them (M3: up to seven, so keep at most seven here; pages
 * that belong together share one destination with sections); the
 * navigation bar below 600px at most BAR_MAX, the rest behind "More"
 * (Navigation). Modules and the terminal are tiles (ADMIN_TILES).
 * Destinations with a hint, and sections with one, are tiles on the start
 * page too.
 */
export const ADMIN_DESTINATIONS: Destination[] = [
  { to: ADMIN_PATH, label: 'nav.overview', icon: LayoutGrid },
  {
    to: MEMBERS_PATH,
    label: 'nav.people',
    icon: Users,
    anyOf: PEOPLE_SECTIONS.flatMap((d) => d.anyOf ?? []),
    somewhere: true,
    sections: PEOPLE_SECTIONS,
  },
  {
    to: DEPARTMENTS_PATH,
    label: 'nav.structure',
    icon: Network,
    anyOf: STRUCTURE_SECTIONS.flatMap((d) => d.anyOf ?? []),
    sections: STRUCTURE_SECTIONS,
  },
  { to: INBOX_ADMIN_PATH, label: 'nav.inbox', icon: Inbox, anyOf: [RIGHT_INBOX_MANAGE], hint: 'admin.home.inbox' },
  { to: CLUB_PATH, label: 'nav.club', icon: Building2, anyOf: [RIGHT_CLUB_WRITE, RIGHT_SYSTEM_READ, RIGHT_AI_MANAGE], hint: 'admin.home.club' },
  { to: ROLES_PATH, label: 'nav.roles', icon: ShieldCheck, anyOf: [RIGHT_ROLES_READ], hint: 'admin.home.roles' },
];

/**
 * Further tiles on the start page of the administration, without a place in
 * the navigation. The tiles are the destinations with a hint and these.
 */
export const ADMIN_TILES: Destination[] = [
  {
    to: MODULES_PATH,
    label: 'nav.modules',
    icon: Blocks,
    anyOf: [RIGHT_SYSTEM_READ, RIGHT_MODULES_MANAGE],
    hint: 'admin.home.modules',
  },
  { to: BACKUP_PATH, label: 'nav.backup', icon: DatabaseBackup, anyOf: [RIGHT_SYSTEM_READ, RIGHT_MODULES_MANAGE], hint: 'admin.home.backup' },
  { to: ERASURES_PATH, label: 'nav.erasures', icon: Eraser, anyOf: [RIGHT_ACCOUNTS_MANAGE], hint: 'admin.home.erasures' },
  { to: RECORDS_PATH, label: 'nav.records', icon: ScrollText, anyOf: [RIGHT_PRIVACY_MANAGE], hint: 'admin.home.records' },
  { to: EXPORT_PATH, label: 'nav.export', icon: FileDown, access: 'export', hint: 'admin.home.export' },
  { to: BROADCAST_PATH, label: 'nav.broadcast', icon: Mails, anyOf: [RIGHT_MAIL_BROADCAST], somewhere: true, hint: 'admin.home.broadcast' },
  { to: IMPORT_PATH, label: 'nav.import', icon: FileUp, access: 'import', hint: 'admin.home.import' },
  { to: SYSTEM_PATH, label: 'nav.system', icon: Activity, anyOf: [RIGHT_SYSTEM_READ], hint: 'admin.home.system' },
  { to: TERMINAL_PATH, label: 'nav.terminal', icon: SquareTerminal, anyOf: [RIGHT_TERMINAL_USE], hint: 'admin.terminal.hint' },
  // Until there is a page Administration → System, the transport is a tile of its own.
  { to: TRANSPORT_PATH, label: 'nav.transport', icon: ArrowRightLeft, anyOf: [RIGHT_TRANSPORT_APPLY], hint: 'admin.home.transport' },
];
