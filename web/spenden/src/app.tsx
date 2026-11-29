import { useTranslation } from 'react-i18next';
import { Navigate, Route, Routes } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useMe } from '@/api/hooks';
import { Layout } from '@/components/layout';
import { ErrorView, Loading, NoAccessPage, NotFoundPage, statusOf } from '@/components/states';
import { permissionsOf } from '@/lib/rights';
import { loginHref, signIn } from '@/lib/session';
import { useTitle } from '@/lib/title';
import { DonationsPage } from '@/pages/donations';
import { DonorPage } from '@/pages/donor';
import { DonorsPage } from '@/pages/donors';
import { ImportPage } from '@/pages/import';
import { MinePage } from '@/pages/mine';
import { NumbersPage } from '@/pages/numbers';
import { ReceiptsPage } from '@/pages/receipts';
import { RunPage } from '@/pages/run';
import { SettingsPage } from '@/pages/settings';
import { SetupPage } from '@/pages/setup';

/** After a 401 that came right after a sign-in: no loop, sign in by hand. */
function SignInBlocked() {
  const { t } = useTranslation();
  useTitle(t('session.blockedTitle'));
  return (
    <section className="flex flex-col items-start gap-4">
      <h1 className="text-headline-small">{t('session.blockedTitle')}</h1>
      <p className="text-body-large text-on-surface-variant">{t('session.blocked')}</p>
      <Button asChild>
        <a href={loginHref()}>{t('session.signIn')}</a>
      </Button>
    </section>
  );
}

export function App() {
  const me = useMe();
  let body;
  let nav = false;
  if (me.isPending) body = <Loading />;
  else if (me.isError && statusOf(me.error) === 401) {
    // api.ts started the redirect already, unless it would loop.
    body = signIn() === 'blocked' ? <SignInBlocked /> : <ErrorView error={me.error} />;
  } else if (me.isError) body = <ErrorView error={me.error} retry={() => void me.refetch()} />;
  else if (!permissionsOf(me.data.rights).read) {
    // Without a right of the module only /mine, the page "Für mich" links to
    // for every member (provides.self_service); /api/my shows nobody else's
    // donations. A donor is led there from everywhere, anyone else sees
    // "Kein Zugriff" elsewhere.
    body = (
      <Routes>
        <Route path="/mine" element={<MinePage />} />
        <Route path="*" element={me.data.self ? <Navigate to="/mine" replace /> : <NoAccessPage />} />
      </Routes>
    );
  } else {
    nav = true;
    body = (
      <Routes>
        <Route path="/" element={<DonationsPage />} />
        <Route path="/donors" element={<DonorsPage />} />
        <Route path="/donor" element={<DonorPage />} />
        <Route path="/receipts" element={<ReceiptsPage />} />
        <Route path="/run" element={<RunPage />} />
        <Route path="/numbers" element={<NumbersPage />} />
        <Route path="/import" element={<ImportPage />} />
        <Route path="/settings" element={<SettingsPage />} />
        <Route path="/setup" element={<SetupPage />} />
        <Route path="/mine" element={<MinePage />} />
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
