// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/compliance/documents-page.tsx, only the medicine
// record: a year, links to the print view and the CSV of the server, and
// the keeper data of its head. The server renders both; nothing here
// fetches or draws the record itself.
import { Download, Pencil, Printer } from 'lucide-react';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { useKeeperProfile } from '@/api/hooks';
import { Field, selectClass } from '@/components/field';
import { PageHeader } from '@/components/page';
import { ErrorView, ForbiddenPage, Loading } from '@/components/states';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import type { KeeperProfile } from '@/types';

/** How many years back the record can be chosen; assumed to cover the retention period. */
const YEARS_BACK = 6;
/** The server knows no record before. */
const FIRST_YEAR = 2000;

/**
 * The years to choose, newest first: the current one on the device
 * (assumed to be in the club time zone, where the server counts the
 * year) and six before, never before 2000.
 */
export function recordYears(now: Date): number[] {
  const current = now.getFullYear();
  const years: number[] = [];
  for (let y = current; y >= Math.max(FIRST_YEAR, current - YEARS_BACK); y--) years.push(y);
  return years;
}

export function MedicineRecordsPage() {
  // Without the right nothing loads, not even the keeper data.
  if (!usePermissions().print) return <ForbiddenPage />;
  return <Records />;
}

/**
 * A plain link styled as a button; without network it has no href and
 * points at the reason instead.
 */
function RecordLink({
  href,
  offlineReason,
  newTab = false,
  children,
}: {
  href: string;
  offlineReason: string | undefined;
  newTab?: boolean;
  children: ReactNode;
}) {
  const props = offlineReason
    ? { role: 'link', 'aria-disabled': true, 'aria-describedby': offlineReason }
    : newTab
      ? { href, target: '_blank', rel: 'noopener' }
      : { href, download: '' };
  return (
    <Button asChild variant={newTab ? 'default' : 'outline'} className="aria-disabled:opacity-38 w-full medium:w-auto">
      <a {...props}>{children}</a>
    </Button>
  );
}

function Records() {
  const { t } = useTranslation();
  const online = useOnline();
  const id = useId();
  const reasonId = `${id}-offline`;
  const years = recordYears(new Date());
  const [year, setYear] = useState(years[0]!);
  const base = `/api/inventory/medicine-records/${year}`;

  return (
    <>
      <PageHeader title={t('medicineRecords.title')} />
      <section className="flex flex-col gap-4" aria-labelledby={`${id}-record`}>
        <h2 id={`${id}-record`} className="sr-only">
          {t('medicineRecords.recordTitle')}
        </h2>
        <Field label={t('medicineRecords.year')} className="medium:max-w-48">
          <select className={selectClass()} value={year} onChange={(e) => setYear(Number(e.target.value))}>
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
        </Field>
        <div className="medium:flex-row medium:flex-wrap flex flex-col gap-2">
          <RecordLink href={`${base}/print`} newTab offlineReason={online ? undefined : reasonId}>
            <Printer aria-hidden="true" />
            {t('medicineRecords.print')}
          </RecordLink>
          <RecordLink href={`${base}/csv`} offlineReason={online ? undefined : reasonId}>
            <Download aria-hidden="true" />
            {t('medicineRecords.csv')}
          </RecordLink>
        </div>
        {online ? (
          <p className="text-body-medium text-on-surface-variant">{t('medicineRecords.printHint')}</p>
        ) : (
          <p id={reasonId} className="text-body-medium text-on-surface-variant">
            {t('medicineRecords.offline')}
          </p>
        )}
      </section>
      <KeeperSection online={online} />
    </>
  );
}

function KeeperSection({ online }: { online: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const query = useKeeperProfile({ enabled: online });

  let body: ReactNode;
  if (!online) {
    body = <p className="text-body-large text-on-surface-variant">{t('medicineRecords.keeper.offline')}</p>;
  } else if (query.isPending) body = <Loading />;
  else if (query.isError) body = <ErrorView error={query.error} retry={() => void query.refetch()} />;
  else body = <KeeperData profile={query.data} />;

  return (
    <section className="flex flex-col gap-3" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {t('medicineRecords.keeper.title')}
      </h2>
      {body}
      <div>
        <Button asChild variant="outline" className="w-full medium:w-auto">
          <Link to="/medicine-records/keeper-profile">
            <Pencil aria-hidden="true" />
            {t('medicineRecords.keeper.edit')}
          </Link>
        </Button>
      </div>
    </section>
  );
}

function KeeperData({ profile }: { profile: KeeperProfile }) {
  const { t } = useTranslation();
  const { name, address, registrationNumber } = profile;
  if (name === null && address === null && registrationNumber === null) {
    return <p className="text-body-large text-on-surface-variant">{t('medicineRecords.keeper.empty')}</p>;
  }
  const rows: [string, string | null][] = [
    [t('keeperProfile.field.name'), name],
    [t('keeperProfile.field.address'), address],
    [t('keeperProfile.field.registrationNumber'), registrationNumber],
  ];
  return (
    <dl className="flex flex-col gap-3">
      {rows.map(([label, value]) => (
        <div key={label} className="flex flex-col gap-0.5">
          <dt className="text-label-large text-on-surface-variant">{label}</dt>
          <dd className={value === null ? 'text-body-large text-on-surface-variant' : 'text-body-large break-words whitespace-pre-line'}>
            {value ?? t('medicineRecords.keeper.missing')}
          </dd>
        </div>
      ))}
    </dl>
  );
}
