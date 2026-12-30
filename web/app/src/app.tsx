import { lazy, Suspense } from 'react';
import { Navigate, Route, Routes, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';
import { AppShell } from '@/components/app-shell';
import { AuthGate, SETUP_PATH, SIGN_IN_PATH } from '@/components/auth-gate';
import { RequireExport, RequireOverview } from '@/components/export-access';
import { RequireImport } from '@/components/import-access';
import { RequireRight } from '@/components/require-right';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { ADMIN_PATH, CLUB_PATH } from '@/lib/admin';
import { AI_PATH, RIGHT_AI_MANAGE } from '@/lib/ai';
import { AuthProvider } from '@/lib/auth-context';
import { CALENDAR_PATH } from '@/lib/calendar';
import { DEPARTMENTS_PATH, DEPARTMENTS_WIZARD_PATH, RIGHT_DEPARTMENTS_WRITE } from '@/lib/departments';
import { EXPORT_PATH } from '@/lib/club-export';
import { IMPORT_PATH } from '@/lib/club-import';
import { MY_DATA_PATH, RIGHT_PRIVACY_MANAGE } from '@/lib/data-export';
import { CLUB_WIZARD_PATH, RIGHT_CLUB_WRITE } from '@/lib/club';
import { DOMAIN_PATH, RIGHT_SYSTEM_READ } from '@/lib/domain';
import { ERASURES_PATH } from '@/lib/erasures';
import { GrantsProvider } from '@/lib/grants-context';
import { GROUP_PRINT_SEGMENT, GROUPS_PATH, GROUPS_WIZARD_PATH, RIGHT_GROUPS_READ, RIGHT_GROUPS_WRITE } from '@/lib/groups';
import { GUEST_ACCESS_PATH, GUEST_SIGN_OUT_PATH, GUEST_PATH, GUEST_START_PATH, HELPERS_PATH } from '@/lib/guests';
import { HELP_PATH } from '@/lib/help';
import { INBOX_PATH } from '@/lib/inbox';
import { MAIL_PATH } from '@/lib/mail';
import { MEMBER_FIELDS_PATH } from '@/lib/member-fields';
import { CONNECT_PATH } from '@/lib/mcp';
import { DELIVER_PATH, INBOX_ADMIN_PATH, PRINT_LIST_PATH, RIGHT_INBOX_MANAGE } from '@/lib/inbox-admin';
import { MEMBERS_PATH } from '@/lib/members';
import { PERSON_CHANGE_SEGMENT } from '@/lib/person-change';
import { MODULES_PATH, RIGHT_MODULES_MANAGE } from '@/lib/modules';
import { BACKUP_PATH } from '@/lib/backup';
import { BROADCAST_PATH, RIGHT_MAIL_BROADCAST, UNSUBSCRIBE_PATH } from '@/lib/broadcast';
import { NOTIFICATION_SETTINGS_PATH, NOTIFICATIONS_PATH } from '@/lib/notifications';
import { RECORDS_PATH } from '@/lib/records';
import { RIGHT_TERMINAL_USE, TERMINAL_PATH } from '@/lib/terminal';
import { RIGHT_TRANSPORT_APPLY, TRANSPORT_PATH } from '@/lib/transport';
import { SYSTEM_PATH } from '@/lib/system';
import { RIGHT_ACCOUNTS_MANAGE, RIGHT_ACCOUNTS_READ, RIGHT_MEMBERS_READ, RIGHT_MEMBERS_WRITE, RIGHT_ROLES_READ, RIGHT_ROLES_WRITE, ROLE_NEW_PATH, ROLES_PATH } from '@/lib/roles';
import { WHO_MAY_WHAT_PATH } from '@/lib/who-may-what';
import { AccountDataPage } from '@/pages/account-data';
import { AccountsPage } from '@/pages/accounts';
import { AdminAiPage } from '@/pages/admin-ai';
import { AdminClubPage } from '@/pages/admin-club';
import { AdminMemberFieldsPage } from '@/pages/admin-member-fields';
import { AdminDepartmentsPage } from '@/pages/admin-departments';
import { AdminErasuresPage } from '@/pages/admin-erasures';
import { AdminExportPage } from '@/pages/admin-export';
import { AdminGroupPage } from '@/pages/admin-group';
import { AdminGroupPrintPage } from '@/pages/admin-group-print';
import { AdminGroupsPage } from '@/pages/admin-groups';
import { ImportPage } from '@/pages/import';
import { AdminHomePage } from '@/pages/admin-home';
import { AdminInboxPage } from '@/pages/admin-inbox';
import { AdminInboxDeliverPage } from '@/pages/admin-inbox-deliver';
import { AdminInboxProtocolPage } from '@/pages/admin-inbox-protocol';
import { AdminMailPage } from '@/pages/admin-mail';
import { AdminModulesPage } from '@/pages/admin-modules';
import { AdminBackupPage } from '@/pages/admin-backup';
import { AdminBroadcastPage } from '@/pages/admin-broadcast';
import { AdminPrintListPage } from '@/pages/admin-print-list';
import { AdminRecordsPage } from '@/pages/admin-records';
import { AdminTransportPage } from '@/pages/admin-transport';
import { AdminSystemPage } from '@/pages/admin-system';
import { CalendarPage } from '@/pages/calendar';
import { ClubWizardPage } from '@/pages/club-wizard';
import { ConnectPage } from '@/pages/connect';
import { DepartmentsWizardPage } from '@/pages/departments-wizard';
import { DomainPage } from '@/pages/domain';
import { GroupsWizardPage } from '@/pages/groups-wizard';
import { GuestAcceptPage } from '@/pages/guest-accept';
import { GuestAccessPage } from '@/pages/guest-access';
import { GuestSignOutPage } from '@/pages/guest-sign-out';
import { GuestStartPage } from '@/pages/guest-start';
import { HelpPage } from '@/pages/help';
import { HomePage } from '@/pages/home';
import { InboxPage } from '@/pages/inbox';
import { INVITE_PATH, InvitePage } from '@/pages/invite';
import { MemberEditPage } from '@/pages/member-edit';
import { PersonChangePage } from '@/pages/person-change';
import { PersonWizardPage } from '@/pages/person-wizard';
import { PeoplePage } from '@/pages/people';
import { MyDataPage } from '@/pages/my-data';
import { MyHelpersPage } from '@/pages/my-helpers';
import { NotFoundPage } from '@/pages/not-found';
import { NotificationSettingsPage } from '@/pages/notification-settings';
import { NotificationsPage } from '@/pages/notifications';
import { RECOVER_PATH, RecoverPage } from '@/pages/recover';
import { RoleEditPage } from '@/pages/role-edit';
import { RolesPage } from '@/pages/roles';
import { SECURITY_PATH, SecurityPage } from '@/pages/security';
import { SetupPage } from '@/pages/setup';
import { SignInPage } from '@/pages/sign-in';
import { UnsubscribePage } from '@/pages/unsubscribe';
import { WhoMayWhatPage } from '@/pages/who-may-what';

// xterm is large and only for a few accounts: the terminal page and xterm
// come in a chunk of their own, loaded when the page opens.
const AdminTerminalPage = lazy(() => import('@/pages/admin-terminal').then((m) => ({ default: m.AdminTerminalPage })));

function LazyTerminal() {
  const { t } = useTranslation();
  return (
    <Suspense
      fallback={
        <p role="status" className="text-body-large">
          {t('admin.loading')}
        </p>
      }
    >
      <AdminTerminalPage />
    </Suspense>
  );
}

/**
 * The core sends back to /sicherheit after linking a provider; the page
 * lives under SECURITY_PATH. The query (e.g. ?fehler=) goes along.
 */
function ToSecurity() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: SECURITY_PATH, search }} replace />;
}

/**
 * An old path of the administration (before /verwaltung) sends on to the new
 * one, with the rest of the path, query and fragment, so stored links such
 * as notification URLs keep working. replace: "Back" skips the old path.
 */
function Moved({ from, to }: { from: string; to: string }) {
  const { pathname, search, hash, state } = useLocation();
  const rest = pathname.startsWith(from) ? pathname.slice(from.length) : '';
  return <Navigate to={{ pathname: to + rest, search, hash }} state={state} replace />;
}

/** Old path → new path; /mitglieder takes its subpages along. */
const MOVED: { path: string; from: string; to: string }[] = [
  { path: '/mitglieder/*', from: '/mitglieder', to: MEMBERS_PATH },
  { path: `${ADMIN_PATH}/mitglieder/*`, from: `${ADMIN_PATH}/mitglieder`, to: MEMBERS_PATH },
  { path: '/konten', from: '/konten', to: ACCOUNTS_PATH },
  { path: '/rollen', from: '/rollen', to: ROLES_PATH },
  { path: '/verein/einrichten', from: '/verein/einrichten', to: CLUB_WIZARD_PATH },
  { path: '/einstellungen/domain', from: '/einstellungen/domain', to: DOMAIN_PATH },
];

export function App() {
  return (
    <AuthProvider>
      <GrantsProvider>
        <Routes>
          {/* Reachable with and without a session: the link comes from vos-core recover. */}
          <Route path={RECOVER_PATH} element={<RecoverPage />} />
          {/* Outside the guard: the link is for someone without an account; whoever is signed in is asked to sign out first. */}
          <Route path={INVITE_PATH} element={<InvitePage />} />
          {/* Outside the guard as well: a guest link, for anyone, signed in or not. */}
          <Route path={GUEST_PATH} element={<GuestAcceptPage />} />
          {/* Outside the guard: the help is needed when signing in does not work yet (domain, certificate). */}
          <Route path={HELP_PATH} element={<HelpPage />} />
          {/* Outside the guard: the link in a club mail, for members with or without an account. */}
          <Route path={UNSUBSCRIBE_PATH} element={<UnsubscribePage />} />
          <Route path={`${HELP_PATH}/:id`} element={<HelpPage />} />
          <Route path="/sicherheit" element={<ToSecurity />} />
          {MOVED.map((m) => (
            <Route key={m.path} path={m.path} element={<Moved from={m.from} to={m.to} />} />
          ))}
          <Route element={<AuthGate />}>
            <Route path={SETUP_PATH} element={<SetupPage />} />
            <Route path={SIGN_IN_PATH} element={<SignInPage />} />
            {/* A decision page for an AI application, without the shell: allow or refuse. */}
            <Route path={CONNECT_PATH} element={<ConnectPage />} />
            {/* The pages of a guest, without the shell; the guard lets guests reach only these. */}
            <Route path={GUEST_START_PATH} element={<GuestStartPage />} />
            <Route path={GUEST_ACCESS_PATH} element={<GuestAccessPage />} />
            <Route path={GUEST_SIGN_OUT_PATH} element={<GuestSignOutPage />} />
            <Route element={<AppShell />}>
              {/* Members' area: every signed-in account. */}
              <Route index element={<HomePage />} />
              <Route path={SECURITY_PATH} element={<SecurityPage />} />
              <Route path={MY_DATA_PATH} element={<MyDataPage />} />
              <Route path={HELPERS_PATH} element={<MyHelpersPage />} />
              <Route path={CALENDAR_PATH} element={<CalendarPage />} />
              <Route path={INBOX_PATH} element={<InboxPage />} />
              <Route path={`${INBOX_PATH}/:id`} element={<InboxPage />} />
              <Route path={NOTIFICATIONS_PATH} element={<NotificationsPage />} />
              <Route path={NOTIFICATION_SETTINGS_PATH} element={<NotificationSettingsPage />} />
              {/* Administration: each route with its right; the APIs check again. A module right of an export kind opens overview and export only, that of an import list overview and import. */}
              <Route element={<RequireOverview />}>
                <Route path={ADMIN_PATH} element={<AdminHomePage />} />
              </Route>
              {/* Also within a scope: the core shows the members of its departments only (docs/rollen.md). */}
              <Route element={<RequireRight anyOf={[RIGHT_MEMBERS_READ]} somewhere />}>
                <Route path={MEMBERS_PATH} element={<PeoplePage />} />
                <Route path={`${MEMBERS_PATH}/:id`} element={<MemberEditPage />} />
              </Route>
              {/* Within a scope too: the new person needs a department of it. */}
              <Route element={<RequireRight anyOf={[RIGHT_MEMBERS_WRITE]} somewhere />}>
                <Route path={`${MEMBERS_PATH}/neu`} element={<PersonWizardPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_ROLES_WRITE]} />}>
                <Route path={`${MEMBERS_PATH}/:id/${PERSON_CHANGE_SEGMENT}`} element={<PersonChangePage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_MEMBERS_READ, RIGHT_DEPARTMENTS_WRITE]} />}>
                <Route path={DEPARTMENTS_PATH} element={<AdminDepartmentsPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_DEPARTMENTS_WRITE]} />}>
                <Route path={DEPARTMENTS_WIZARD_PATH} element={<DepartmentsWizardPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_GROUPS_READ]} />}>
                <Route path={GROUPS_PATH} element={<AdminGroupsPage />} />
                <Route path={`${GROUPS_PATH}/:id`} element={<AdminGroupPage />} />
                <Route path={`${GROUPS_PATH}/:id/${GROUP_PRINT_SEGMENT}`} element={<AdminGroupPrintPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_GROUPS_WRITE]} />}>
                <Route path={GROUPS_WIZARD_PATH} element={<GroupsWizardPage />} />
              </Route>
              <Route element={<RequireExport />}>
                <Route path={EXPORT_PATH} element={<AdminExportPage />} />
              </Route>
              <Route element={<RequireImport />}>
                <Route path={IMPORT_PATH} element={<ImportPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_ACCOUNTS_READ]} />}>
                <Route path={ACCOUNTS_PATH} element={<AccountsPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_ROLES_READ]} />}>
                <Route path={ROLES_PATH} element={<RolesPage />} />
                <Route path={WHO_MAY_WHAT_PATH} element={<WhoMayWhatPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_ROLES_WRITE]} />}>
                <Route path={ROLE_NEW_PATH} element={<RoleEditPage />} />
                <Route path={`${ROLES_PATH}/:id`} element={<RoleEditPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_CLUB_WRITE, RIGHT_SYSTEM_READ, RIGHT_AI_MANAGE]} />}>
                <Route path={CLUB_PATH} element={<AdminClubPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_AI_MANAGE]} />}>
                <Route path={AI_PATH} element={<AdminAiPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_CLUB_WRITE]} />}>
                <Route path={CLUB_WIZARD_PATH} element={<ClubWizardPage />} />
                <Route path={MAIL_PATH} element={<AdminMailPage />} />
                <Route path={MEMBER_FIELDS_PATH} element={<AdminMemberFieldsPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_SYSTEM_READ]} />}>
                <Route path={DOMAIN_PATH} element={<DomainPage />} />
                <Route path={SYSTEM_PATH} element={<AdminSystemPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_SYSTEM_READ, RIGHT_MODULES_MANAGE]} />}>
                <Route path={MODULES_PATH} element={<AdminModulesPage />} />
                <Route path={`${MODULES_PATH}/:id`} element={<AdminModulesPage />} />
                <Route path={BACKUP_PATH} element={<AdminBackupPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_ACCOUNTS_MANAGE]} />}>
                <Route path={ERASURES_PATH} element={<AdminErasuresPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_PRIVACY_MANAGE]} />}>
                <Route path={RECORDS_PATH} element={<AdminRecordsPage />} />
                <Route path={`${ACCOUNTS_PATH}/:id/auskunft`} element={<AccountDataPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_INBOX_MANAGE]} />}>
                <Route path={INBOX_ADMIN_PATH} element={<AdminInboxPage />} />
                <Route path={PRINT_LIST_PATH} element={<AdminPrintListPage />} />
                <Route path={DELIVER_PATH} element={<AdminInboxDeliverPage />} />
                <Route path={`${INBOX_ADMIN_PATH}/:id`} element={<AdminInboxProtocolPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_TERMINAL_USE]} />}>
                <Route path={TERMINAL_PATH} element={<LazyTerminal />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_MAIL_BROADCAST]} somewhere />}>
                <Route path={BROADCAST_PATH} element={<AdminBroadcastPage />} />
              </Route>
              <Route element={<RequireRight anyOf={[RIGHT_TRANSPORT_APPLY]} />}>
                <Route path={TRANSPORT_PATH} element={<AdminTransportPage />} />
              </Route>
              {/* Later in the administration: operations. */}
              <Route path="*" element={<NotFoundPage />} />
            </Route>
          </Route>
        </Routes>
      </GrantsProvider>
    </AuthProvider>
  );
}
