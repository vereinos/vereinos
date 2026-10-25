import { Navigate, Route, Routes, useLocation } from 'react-router';
import { AppShell } from '@/components/app-shell';
import { AuthGate, SETUP_PATH, SIGN_IN_PATH } from '@/components/auth-gate';
import { ACCOUNTS_PATH } from '@/lib/accounts';
import { AuthProvider } from '@/lib/auth-context';
import { CLUB_WIZARD_PATH } from '@/lib/club';
import { DOMAIN_PATH } from '@/lib/domain';
import { HELP_PATH } from '@/lib/help';
import { NOTIFICATION_SETTINGS_PATH, NOTIFICATIONS_PATH } from '@/lib/notifications';
import { ROLES_PATH } from '@/lib/roles';
import { AccountsPage } from '@/pages/accounts';
import { ClubWizardPage } from '@/pages/club-wizard';
import { DomainPage } from '@/pages/domain';
import { HelpPage } from '@/pages/help';
import { HomePage } from '@/pages/home';
import { INVITE_PATH, InvitePage } from '@/pages/invite';
import { MemberEditPage } from '@/pages/member-edit';
import { MemberNewPage } from '@/pages/member-new';
import { MembersPage } from '@/pages/members';
import { NotFoundPage } from '@/pages/not-found';
import { NotificationSettingsPage } from '@/pages/notification-settings';
import { NotificationsPage } from '@/pages/notifications';
import { RECOVER_PATH, RecoverPage } from '@/pages/recover';
import { RolesPage } from '@/pages/roles';
import { SECURITY_PATH, SecurityPage } from '@/pages/security';
import { SetupPage } from '@/pages/setup';
import { SignInPage } from '@/pages/sign-in';

/**
 * The core sends back to /sicherheit after linking a provider; the page
 * lives under SECURITY_PATH. The query (e.g. ?fehler=) goes along.
 */
function ToSecurity() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: SECURITY_PATH, search }} replace />;
}

export function App() {
  return (
    <AuthProvider>
      <Routes>
        {/* Reachable with and without a session: the link comes from vos-core recover. */}
        <Route path={RECOVER_PATH} element={<RecoverPage />} />
        {/* Outside the guard: the link is for someone without an account; whoever is signed in is asked to sign out first. */}
        <Route path={INVITE_PATH} element={<InvitePage />} />
        {/* Outside the guard: the help is needed when signing in does not work yet (domain, certificate). */}
        <Route path={HELP_PATH} element={<HelpPage />} />
        <Route path={`${HELP_PATH}/:id`} element={<HelpPage />} />
        <Route path="/sicherheit" element={<ToSecurity />} />
        <Route element={<AuthGate />}>
          <Route path={SETUP_PATH} element={<SetupPage />} />
          <Route path={SIGN_IN_PATH} element={<SignInPage />} />
          <Route element={<AppShell />}>
            <Route index element={<HomePage />} />
            <Route path="/mitglieder" element={<MembersPage />} />
            <Route path="/mitglieder/neu" element={<MemberNewPage />} />
            <Route path="/mitglieder/:id" element={<MemberEditPage />} />
            <Route path={ACCOUNTS_PATH} element={<AccountsPage />} />
            <Route path={ROLES_PATH} element={<RolesPage />} />
            <Route path={SECURITY_PATH} element={<SecurityPage />} />
            <Route path={CLUB_WIZARD_PATH} element={<ClubWizardPage />} />
            <Route path={DOMAIN_PATH} element={<DomainPage />} />
            <Route path={NOTIFICATIONS_PATH} element={<NotificationsPage />} />
            <Route path={NOTIFICATION_SETTINGS_PATH} element={<NotificationSettingsPage />} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  );
}
