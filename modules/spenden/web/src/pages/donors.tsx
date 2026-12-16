import { Plus } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation, useNavigate } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { StatusBanners } from '@/components/banners';
import { DonorCreateDialog } from '@/components/donor-dialog';
import { Field } from '@/components/field';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { Empty, ErrorView, Loading } from '@/components/states';
import { donorMatches, placeOf } from '@/lib/donors';
import { useNamedDonors } from '@/lib/named-donors';
import { usePermissions } from '@/lib/rights';
import { useWide } from '@/lib/wide';
import type { CreatedDonor } from '@/types';

const link = 'text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline';

/** The donors with kind, name, place and number of donations; a search in the page. */
export function DonorsPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const wide = useWide();
  const navigate = useNavigate();
  const location = useLocation();
  const { donors, named } = useNamedDonors();
  const [search, setSearch] = useState('');
  const [creating, setCreating] = useState(false);
  const [message, setMessage] = useState<string | null>((location.state as { message?: string } | null)?.message ?? null);
  const [duplicates, setDuplicates] = useState<CreatedDonor | null>(null);
  const shown = useMemo(() => named.filter((n) => donorMatches(n.name, placeOf(n.donor), search)), [named, search]);

  const kind = (k: string) => t(`donors.kind.${k}`);
  const name = (n: (typeof named)[number]) => (
    <Link to={`/donor?id=${encodeURIComponent(n.donor.id)}`} className={link}>
      {n.name}
    </Link>
  );
  const blocked = (n: (typeof named)[number]) => (n.donor.blocked ? <Badge variant="destructive">{t('donors.blocked')}</Badge> : null);

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={t('donors.title')}
        help="/hilfe/spenden#spender"
        actions={
          may.manage && (
            <Button onClick={() => setCreating(true)}>
              <Plus aria-hidden="true" />
              {t('donors.create')}
            </Button>
          )
        }
      />
      <StatusBanners />
      <Message text={message} />
      {duplicates && (
        <Alert role="status">
          <AlertDescription className="flex flex-col gap-2">
            <span>{t('donors.duplicates', { count: duplicates.possible_duplicates.length })}</span>
            <span className="flex flex-wrap gap-x-4">
              {duplicates.possible_duplicates.map((id, i) => (
                <Link key={id} to={`/donor?id=${encodeURIComponent(id)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
                  {t('donors.duplicateLink', { n: i + 1 })}
                </Link>
              ))}
              <Link to={`/donor?id=${encodeURIComponent(duplicates.id)}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
                {t('donors.newLink')}
              </Link>
            </span>
          </AlertDescription>
        </Alert>
      )}
      <Field label={t('donors.searchList')}>
        <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} autoComplete="off" />
      </Field>
      {donors.isPending ? (
        <Loading />
      ) : donors.isError ? (
        <ErrorView error={donors.error} retry={() => void donors.refetch()} />
      ) : named.length === 0 ? (
        <Empty title={t('donors.empty')} text={may.manage ? t('donors.emptyManage') : undefined} />
      ) : shown.length === 0 ? (
        <Empty title={t('donors.noMatch')} />
      ) : wide ? (
        <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b">
              <th scope="col" className="p-2 text-start">{t('donors.col.name')}</th>
              <th scope="col" className="p-2 text-start">{t('donors.col.kind')}</th>
              <th scope="col" className="p-2 text-start">{t('donors.col.place')}</th>
              <th scope="col" className="p-2 text-end">{t('donors.col.count')}</th>
            </tr>
          </thead>
          <tbody>
            {shown.map((n) => (
              <tr key={n.donor.id} className="border-outline-variant border-b">
                <td className="p-2 break-words">
                  <span className="flex flex-wrap items-center gap-2">
                    {name(n)}
                    {blocked(n)}
                  </span>
                </td>
                <td className="p-2">{kind(n.donor.kind)}</td>
                <td className="p-2 break-words">{placeOf(n.donor)}</td>
                <td className="p-2 text-end tabular-nums">{n.donor.donation_count}</td>
              </tr>
            ))}
          </tbody>
        </table>
        </div>
      ) : (
        <ul className="flex flex-col gap-3">
          {shown.map((n) => (
            <li key={n.donor.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-4">
              <span className="text-title-medium flex flex-wrap items-center gap-2 break-words">
                {name(n)}
                {blocked(n)}
              </span>
              <span className="text-body-medium text-on-surface-variant">
                {[kind(n.donor.kind), placeOf(n.donor), t('donors.count', { count: n.donor.donation_count })].filter(Boolean).join(' · ')}
              </span>
            </li>
          ))}
        </ul>
      )}
      {may.manage && (
        <DonorCreateDialog
          open={creating}
          onClose={() => setCreating(false)}
          onCreated={({ donor, created }) => {
            setCreating(false);
            if (!created) {
              void navigate(`/donor?id=${encodeURIComponent(donor.id)}`, { state: { message: t('donors.exists') } });
              return;
            }
            setMessage(t('donors.created'));
            setDuplicates(donor.possible_duplicates.length > 0 ? donor : null);
          }}
        />
      )}
    </section>
  );
}
