import { useTranslation } from 'react-i18next';
import { Route, Routes } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useMe } from '@/api/hooks';
import { Layout } from '@/components/layout';
import { ErrorView, Loading, NoAccessPage, NotFoundPage, statusOf } from '@/components/states';
import { permissionsOf } from '@/lib/rights';
import { signIn } from '@/lib/session';
import { useTitle } from '@/lib/title';
import { AuditPage } from '@/pages/audit';
import { ChargeRunPage } from '@/pages/charge-run';
import { ChargesPage } from '@/pages/charges';
import { CollectionPage } from '@/pages/collection';
import { CollectionNewPage } from '@/pages/collection-new';
import { CollectionsPage } from '@/pages/collections';
import { ItemPage } from '@/pages/item';
import { MandatePage } from '@/pages/mandate';
import { MandatesPage } from '@/pages/mandates';
import { PayersPage } from '@/pages/payers';
import { RatesPage } from '@/pages/rates';
import { ReductionsPage } from '@/pages/reductions';
import { ReportPage } from '@/pages/report';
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
        <a href="/login">{t('session.signIn')}</a>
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
  else if (!permissionsOf(me.data.rights).read) body = <NoAccessPage />;
  else {
    nav = true;
    body = (
      <Routes>
        <Route path="/" element={<ChargesPage />} />
        <Route path="/charge-run" element={<ChargeRunPage />} />
        <Route path="/item" element={<ItemPage />} />
        <Route path="/rates" element={<RatesPage />} />
        <Route path="/reductions" element={<ReductionsPage />} />
        <Route path="/payers" element={<PayersPage />} />
        <Route path="/mandates" element={<MandatesPage />} />
        <Route path="/mandate" element={<MandatePage />} />
        <Route path="/collections" element={<CollectionsPage />} />
        <Route path="/collections/new" element={<CollectionNewPage />} />
        <Route path="/collection" element={<CollectionPage />} />
        <Route path="/audit" element={<AuditPage />} />
        <Route path="/report" element={<ReportPage />} />
        <Route path="/einrichten" element={<SetupPage />} />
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
