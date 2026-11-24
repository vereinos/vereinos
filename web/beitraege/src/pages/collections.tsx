import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useCollections } from '@/api/hooks';
import { CollectionStateBadge, RestoreBanner, SetupNotice } from '@/components/collect';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { usePermissions } from '@/lib/rights';
import { useWide } from '@/lib/wide';
import type { Collection } from '@/types';

/** The collections (Lastschrift-Läufe), newest first; "Neuer Einzug" with beitraege.einziehen. */
export function CollectionsPage() {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const may = usePermissions();
  const wide = useWide();
  const collections = useCollections();

  let body;
  if (collections.isError) body = <ErrorView error={collections.error} retry={() => void collections.refetch()} />;
  else if (!collections.data) body = <Loading />;
  else if (collections.data.length === 0) body = <Empty title={t('collections.empty')} text={t(may.collect ? 'collections.emptyCollect' : 'collections.emptyRead')} />;
  else {
    const rows = [...collections.data].sort((a, b) => b.created_at.localeCompare(a.created_at));
    body = (
      <>
        <p role="status" className="text-body-medium text-on-surface-variant">
          {t('collections.count', { count: rows.length })}
        </p>
        {wide ? <CollectionTable rows={rows} lang={lang} /> : <CollectionCards rows={rows} lang={lang} />}
      </>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title={t('collections.title')}
        subtitle={t('collections.intro')}
        help="/hilfe/beitraege-einzug#einzug"
        actions={
          <>
            <Button asChild variant="outline">
              <Link to="/audit">{t('audit.title')}</Link>
            </Button>
            {may.collect && (
              <Button asChild>
                <Link to="/collections/new">{t('collections.new')}</Link>
              </Button>
            )}
          </>
        }
      />
      <RestoreBanner />
      {may.collect && <SetupNotice need="creditor" />}
      {body}
    </div>
  );
}

function DayLink({ c, lang }: { c: Collection; lang: string }) {
  return (
    <Link to={`/collection?id=${encodeURIComponent(c.id)}`} className="text-primary inline-flex min-h-12 min-w-12 items-center underline-offset-4 hover:underline">
      {formatDay(c.collection_date, lang)}
    </Link>
  );
}

function CollectionTable({ rows, lang }: { rows: Collection[]; lang: string }) {
  const { t } = useTranslation();
  return (
    <div className="overflow-x-auto">
      <table className="text-body-medium w-full border-collapse">
        <caption className="sr-only">{t('collections.title')}</caption>
        <thead>
          <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
            <th scope="col" className="p-2 text-start">
              {t('collections.col.date')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('collections.col.state')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('collections.col.count')}
            </th>
            <th scope="col" className="p-2 text-end">
              {t('collections.col.total')}
            </th>
            <th scope="col" className="p-2 text-start">
              {t('collections.col.account')}
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((c) => (
            <tr key={c.id} className="border-outline-variant border-b">
              <th scope="row" className="p-2 text-start font-normal">
                <DayLink c={c} lang={lang} />
              </th>
              <td className="p-2">
                <CollectionStateBadge state={c.state} />
              </td>
              <td className="p-2 text-end tabular-nums">{c.nb_of_txs}</td>
              <td className="p-2 text-end tabular-nums">{formatCents(c.ctrl_sum_cents, lang)}</td>
              <td className="p-2 font-mono">{c.creditor_iban}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function CollectionCards({ rows, lang }: { rows: Collection[]; lang: string }) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col gap-2">
      {rows.map((c) => (
        <li key={c.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-title-medium">
              <DayLink c={c} lang={lang} />
            </h2>
            <CollectionStateBadge state={c.state} />
          </div>
          <dl className="text-body-medium grid grid-cols-2 gap-x-4 gap-y-1">
            <dt className="text-on-surface-variant">{t('collections.col.count')}</dt>
            <dd className="text-end tabular-nums">{c.nb_of_txs}</dd>
            <dt className="text-on-surface-variant">{t('collections.col.total')}</dt>
            <dd className="text-end tabular-nums">{formatCents(c.ctrl_sum_cents, lang)}</dd>
            <dt className="text-on-surface-variant">{t('collections.col.account')}</dt>
            <dd className="text-end font-mono">{c.creditor_iban}</dd>
          </dl>
        </li>
      ))}
    </ul>
  );
}
