import { Route, Routes } from 'react-router';
import { AppShell } from '@/components/app-shell';
import { AuthGate, SETUP_PATH, SIGN_IN_PATH } from '@/components/auth-gate';
import { AuthProvider } from '@/lib/auth-context';
import { HomePage } from '@/pages/home';
import { MemberEditPage } from '@/pages/member-edit';
import { MemberNewPage } from '@/pages/member-new';
import { MembersPage } from '@/pages/members';
import { NotFoundPage } from '@/pages/not-found';
import { SetupPage } from '@/pages/setup';
import { SignInPage } from '@/pages/sign-in';

export function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route element={<AuthGate />}>
          <Route path={SETUP_PATH} element={<SetupPage />} />
          <Route path={SIGN_IN_PATH} element={<SignInPage />} />
          <Route element={<AppShell />}>
            <Route index element={<HomePage />} />
            <Route path="/mitglieder" element={<MembersPage />} />
            <Route path="/mitglieder/neu" element={<MemberNewPage />} />
            <Route path="/mitglieder/:id" element={<MemberEditPage />} />
            <Route path="*" element={<NotFoundPage />} />
          </Route>
        </Route>
      </Routes>
    </AuthProvider>
  );
}
