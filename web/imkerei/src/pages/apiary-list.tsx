// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/apiaries/apiary-list-page.tsx, without search,
// map and photos.
import { Droplets, MapPin, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Card, CardContent, CardHeader, CardTitle } from '@vereinos/ui/components/card';
import { useApiaries } from '@/api/hooks';
import { RoleBadge } from '@/components/badges';
import { OfflineApiaryList } from '@/components/offline-apiaries';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { usePermissions } from '@/lib/permissions';

export function ApiaryListPage() {
  const { t } = useTranslation();
  const query = useApiaries();
  const { write } = usePermissions();

  const create = write && (
    <Button asChild>
      <Link to="/apiaries/create">
        <Plus aria-hidden="true" />
        {t('apiary.create')}
      </Link>
    </Button>
  );

  // Anyone may look at the own feed types; changing them needs the right to write.
  const feedTypes = (
    <Button asChild variant="outline">
      <Link to="/feed-types">
        <Droplets aria-hidden="true" />
        {t('nav.feedTypes')}
      </Link>
    </Button>
  );

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  if (query.data.offline) {
    return (
      <>
        <PageHeader title={t('apiary.listTitle')} />
        <OfflineApiaryList at={query.data.offline.at} apiaries={query.data.offline.apiaries} />
      </>
    );
  }
  const apiaries = query.data.apiaries;

  return (
    <>
      <PageHeader
        title={t('apiary.listTitle')}
        actions={
          <>
            {feedTypes}
            {apiaries.length > 0 && create}
          </>
        }
      />
      {apiaries.length === 0 ? (
        <section className="bg-surface-container-low flex flex-col items-start gap-4 rounded-large p-6">
          <h2 className="text-title-large">{t('apiary.emptyTitle')}</h2>
          <p className="text-body-large text-on-surface-variant">
            {t(write ? 'apiary.emptyText' : 'apiary.emptyTextReadOnly')}
          </p>
          {write && (
            <Button asChild>
              <Link to="/apiaries/create">
                <Plus aria-hidden="true" />
                {t('apiary.createFirst')}
              </Link>
            </Button>
          )}
        </section>
      ) : (
        <ul className="medium:grid-cols-2 grid gap-3" aria-label={t('apiary.listTitle')}>
          {apiaries.map((a) => (
            <li key={a.id}>
              <Card className="hover:bg-surface-container relative h-full transition-colors">
                <CardHeader>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <CardTitle>
                      {/* The link covers the card; the badge stays readable on top. */}
                      <Link
                        to={`/apiaries/${a.id}`}
                        className="after:absolute after:inset-0 after:rounded-medium focus-visible:outline-0 focus-visible:after:outline-3 focus-visible:after:outline-solid focus-visible:after:outline-ring"
                      >
                        {a.name}
                      </Link>
                    </CardTitle>
                    <RoleBadge role={a.role} />
                  </div>
                </CardHeader>
                <CardContent className="text-body-medium text-on-surface-variant flex flex-col gap-1">
                  {a.location && (
                    <span className="inline-flex items-center gap-1">
                      <MapPin aria-hidden="true" className="size-4" />
                      {a.location}
                    </span>
                  )}
                  <span>{t('apiary.hiveCount', { count: a.hiveCount })}</span>
                </CardContent>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
