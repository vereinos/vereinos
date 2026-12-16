import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Navigate, Route, Routes } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { forgetInspection, invalidateSynced, keepPlans, useMe } from '@/api/hooks';
import { ForeignEntries } from '@/components/foreign-entries';
import { Layout } from '@/components/layout';
import { ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { helpOnly, salesOnly } from '@/lib/nav';
import { signIn } from '@/lib/session';
import { useTitle } from '@/lib/title';
import { ApiaryCreatePage, ApiaryEditPage } from '@/pages/apiary-form';
import { ApiaryDetailPage } from '@/pages/apiary-detail';
import { ApiaryListPage } from '@/pages/apiary-list';
import { BatchInspectPage } from '@/pages/batch/batch-inspect';
import { BatchNewPage } from '@/pages/batch/batch-new';
import { BoxConfiguratorPage } from '@/pages/box-configurator';
import { FeedTypesPage } from '@/pages/feed-types';
import { HarvestDetailPage } from '@/pages/harvest/harvest-detail';
import { HarvestListPage } from '@/pages/harvest/harvest-list';
import { HarvestWizardPage } from '@/pages/harvest/harvest-wizard';
import { HelperHomePage } from '@/pages/helper-home';
import { HiveCreatePage, HiveEditPage } from '@/pages/hive-form';
import { HoneyPage } from '@/pages/honey/honey-page';
import { JarTypesPage } from '@/pages/honey/jar-types';
import { LotDetailPage } from '@/pages/honey/lot-detail';
import { HiveDetailPage } from '@/pages/hive-detail';
import { HiveListPage } from '@/pages/hive-list';
import { InspectionCreatePage, InspectionEditPage } from '@/pages/inspection-form';
import { InspectionDetailPage } from '@/pages/inspection-detail';
import { InventoryPage } from '@/pages/inventory/inventory-page';
import { KeeperProfilePage } from '@/pages/keeper-profile';
import { MedicineRecordsPage } from '@/pages/medicine-records';
import { OverviewPage } from '@/pages/overview';
import { QueuePage } from '@/pages/queue';
import { RoundPage } from '@/pages/round/round-page';
import { CustomerDetailPage } from '@/pages/sales/customer-detail';
import { CustomersPage } from '@/pages/sales/customers';
import { PricesPage } from '@/pages/sales/prices';
import { QuickSalePage } from '@/pages/sales/quick-sale';
import { SalesReportPage } from '@/pages/sales/report';
import { SaleDetailPage } from '@/pages/sales/sale-detail';
import { SaleListPage } from '@/pages/sales/sale-list';
import { SalesSettingsPage } from '@/pages/sales/settings';
import { QueenFormPage } from '@/pages/queen-form';
import { SplitWizardPage } from '@/pages/split-wizard';
import { TreatmentProductsPage } from '@/pages/treatment-products';
import { VarroaThresholdsPage } from '@/pages/varroa-thresholds';
import { YearReportPage } from '@/pages/year-report';
import { clearExpired } from '@/lib/drafts';
import { initQueue } from '@/lib/queue';
import { startSync } from '@/lib/sync';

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

/** Routes with the paths of Stockkarte. */
export function App() {
  // Once at the start: local drafts older than 7 days go, so do old entries
  // and snapshots of the offline queue.
  useState(() => {
    clearExpired();
    void initQueue();
  });
  const qc = useQueryClient();
  // Sending waits for /api/me to bind the account (useMe).
  useEffect(() => startSync({ onSaved: () => invalidateSynced(qc), onDeleted: (id) => forgetInspection(qc, id), keepPlans }), [qc]);
  const me = useMe();

  let body;
  if (me.isPending) body = <Loading />;
  else if (me.isError && statusOf(me.error) === 401) {
    // api.ts started the redirect already, unless it would loop.
    body = signIn() === 'blocked' ? <SignInBlocked /> : <ErrorView error={me.error} />;
  } else if (me.isError) body = <ErrorView error={me.error} retry={() => void me.refetch()} />;
  // Entries of another account: only their number until the person decides.
  else if ((me.data.foreignEntries ?? 0) > 0) body = <ForeignEntries me={me.data} />;
  else {
    body = (
      <Routes>
        {/* With the help right alone the start is "Heute": the shared apiaries and what is due there; with the sales right alone the quick sale. */}
        <Route
          path="/"
          element={salesOnly(me.data.rights) ? <Navigate to="/sales" replace /> : helpOnly(me.data.rights) ? <HelperHomePage /> : <OverviewPage />}
        />
        <Route path="/apiaries" element={<ApiaryListPage />} />
        <Route path="/apiaries/create" element={<ApiaryCreatePage />} />
        <Route path="/apiaries/:id" element={<ApiaryDetailPage />} />
        <Route path="/apiaries/:id/edit" element={<ApiaryEditPage />} />
        <Route path="/apiaries/:id/round" element={<RoundPage />} />
        <Route path="/apiaries/:id/batch/new" element={<BatchNewPage />} />
        <Route path="/apiaries/:id/harvests/new" element={<HarvestWizardPage />} />
        <Route path="/harvests" element={<HarvestListPage />} />
        <Route path="/harvests/:id" element={<HarvestDetailPage />} />
        <Route path="/honey" element={<HoneyPage />} />
        <Route path="/honey/lots/:id" element={<LotDetailPage />} />
        <Route path="/honey/jar-types" element={<JarTypesPage />} />
        <Route path="/batch-inspections/:id/inspect" element={<BatchInspectPage />} />
        <Route path="/feed-types" element={<FeedTypesPage />} />
        <Route path="/treatment-products" element={<TreatmentProductsPage />} />
        <Route path="/varroa-thresholds" element={<VarroaThresholdsPage />} />
        <Route path="/inventory" element={<InventoryPage />} />
        <Route path="/medicine-records" element={<MedicineRecordsPage />} />
        <Route path="/medicine-records/keeper-profile" element={<KeeperProfilePage />} />
        <Route path="/year-report" element={<YearReportPage />} />
        <Route path="/queue" element={<QueuePage />} />
        <Route path="/sales" element={<QuickSalePage />} />
        <Route path="/sales/list" element={<SaleListPage />} />
        <Route path="/sales/customers" element={<CustomersPage />} />
        <Route path="/sales/customers/:id" element={<CustomerDetailPage />} />
        <Route path="/sales/prices" element={<PricesPage />} />
        <Route path="/sales/report" element={<SalesReportPage />} />
        <Route path="/sales/settings" element={<SalesSettingsPage />} />
        <Route path="/sales/:id" element={<SaleDetailPage />} />
        <Route path="/hives" element={<HiveListPage />} />
        <Route path="/hives/create" element={<HiveCreatePage />} />
        <Route path="/hives/:id" element={<HiveDetailPage />} />
        <Route path="/hives/:id/edit" element={<HiveEditPage />} />
        <Route path="/hives/:id/boxes" element={<BoxConfiguratorPage />} />
        <Route path="/hives/:id/split" element={<SplitWizardPage />} />
        <Route path="/hives/:id/queen" element={<QueenFormPage />} />
        <Route path="/hives/:hiveId/inspections/create" element={<InspectionCreatePage />} />
        <Route path="/inspections/:id" element={<InspectionDetailPage />} />
        {/* The keys force a fresh mount: record redirects to edit (<Navigate replace>), and React
            would otherwise keep the instance of the same component, refs and form state included. */}
        <Route path="/inspections/:id/edit" element={<InspectionEditPage key="edit" />} />
        {/* A route, not router state: reloading keeps the prefill. */}
        <Route path="/inspections/:id/record" element={<InspectionEditPage key="record" mode="record" />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    );
  }
  return (
    <Layout coreURL={me.data?.coreUrl ?? null} bare={(me.data?.foreignEntries ?? 0) > 0}>
      {body}
    </Layout>
  );
}
