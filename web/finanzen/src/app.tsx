import { useTranslation } from 'react-i18next';
import { Route, Routes } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useMe } from '@/api/hooks';
import { Layout } from '@/components/layout';
import { ErrorView, Loading, NoAccessPage, NotFoundPage, statusOf } from '@/components/states';
import { NotForSubCash, SubCashNone, SubCashUnavailable } from '@/components/sub-cash';
import { permissionsOf } from '@/lib/rights';
import { signIn } from '@/lib/session';
import { useTitle } from '@/lib/title';
import { AccountsPage } from '@/pages/accounts';
import { ApprovalsPage } from '@/pages/approvals';
import { AuditPage } from '@/pages/audit';
import { BookPage } from '@/pages/book';
import { BudgetPage } from '@/pages/budget';
import { CategoriesPage } from '@/pages/categories';
import { ClosingPage } from '@/pages/closing';
import { CountPage } from '@/pages/count';
import { ImportPage } from '@/pages/import';
import { InboxEntryPage, InboxPage } from '@/pages/inbox';
import { LedgerPage } from '@/pages/ledger';
import { MissingReadPage } from '@/pages/missing-read';
import { OverviewPage } from '@/pages/overview';
import { ReservePage } from '@/pages/reserve';
import { ReservesPage } from '@/pages/reserves';
import { SettingsPage } from '@/pages/settings';
import { SetupPage } from '@/pages/setup';
import { SetupOnly } from '@/pages/setup-page';

/** After a 401 that came right after a sign-in: no loop, sign in by hand. */
function SignInBlocked() {
  const { t } = useTranslation();
  useTitle(t('session.blockedTitle'));
  return (
    <section className="flex flex-col items-start gap-4">
      <h1 className="text-headline-small">{t('session.blockedTitle')}</h1>
      <p className="text-body-large text-on-surface-variant">{t('session.blocked')}</p>
      <Button asChild>
        <a href="/login">{t('session.signIn')}</a>
      </Button>
    </section>
  );
}

export function App() {
  const me = useMe();
  const may = permissionsOf(me.data?.rights ?? [], me.data?.sub_cash);
  let body;
  let nav = false;
  if (me.isPending) body = <Loading />;
  else if (me.isError && statusOf(me.error) === 401) {
    // api.ts started the redirect already, unless it would loop.
    body = signIn() === 'blocked' ? <SignInBlocked /> : <ErrorView error={me.error} />;
  } else if (me.isError) body = <ErrorView error={me.error} retry={() => void me.refetch()} />;
  // A right to decide without finanzen.lesen: what waits and which right is missing, on every route.
  else if (!may.access) body = may.withoutRead ? <MissingReadPage /> : <NoAccessPage />;
  // Fail closed: without sub_cash the cash boxes are unknown, never all.
  else if (may.subCash && !me.data.sub_cash) body = <SubCashUnavailable retry={() => void me.refetch()} busy={me.isFetching} />;
  else if (may.subCash && me.data.sub_cash?.account_ids.length === 0) body = <SubCashNone retry={() => void me.refetch()} busy={me.isFetching} />;
  else {
    nav = true;
    body = (
      <Routes>
        <Route path="/" element={<LedgerPage />} />
        <Route path="/book" element={<BookPage />} />
        <Route path="/count" element={<CountPage />} />
        <Route path="/approvals" element={<ApprovalsPage />} />
        {/* Its own card for a sub cash box: it names the rights the import needs. */}
        <Route path="/import" element={<ImportPage />} />
        <Route
          path="/overview"
          element={
            <NotForSubCash>
              <OverviewPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/closing"
          element={
            <NotForSubCash>
              <ClosingPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/budget"
          element={
            <NotForSubCash>
              <BudgetPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/reserves"
          element={
            <NotForSubCash>
              <ReservesPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/reserves/:id"
          element={
            <NotForSubCash>
              <ReservePage />
            </NotForSubCash>
          }
        />
        <Route
          path="/inbox"
          element={
            <NotForSubCash>
              <InboxPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/inbox/:n"
          element={
            <NotForSubCash>
              <InboxEntryPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/audit"
          element={
            <NotForSubCash>
              <AuditPage />
            </NotForSubCash>
          }
        />
        <Route
          path="/settings"
          element={
            <SetupOnly>
              <SettingsPage />
            </SetupOnly>
          }
        />
        <Route
          path="/accounts"
          element={
            <SetupOnly>
              <AccountsPage />
            </SetupOnly>
          }
        />
        <Route
          path="/categories"
          element={
            <SetupOnly>
              <CategoriesPage />
            </SetupOnly>
          }
        />
        <Route
          path="/setup"
          element={
            <SetupOnly>
              <SetupPage />
            </SetupOnly>
          }
        />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    );
  }
  return (
    <Layout coreURL={me.data?.coreUrl ?? null} nav={nav}>
      {body}
    </Layout>
  );
}
