// The start of a person with the help right alone ("Heute"): a card per
// shared apiary with the keeper, the role and what is due there today,
// the way the dashboard of Stockkarte shows due inspections (fork of
// Hive-Pal, MIT, see modules/imkerei/NOTICE), but only with what was
// shared. Without network from the device, as the overview.
import { ClipboardCheck, ClipboardList, CloudUpload, Eye, Footprints } from 'lucide-react';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useAllHives, useApiaries, useDeviceDue, useDueInspections, useStoredApiaries } from '@/api/hooks';
import { RoleBadge } from '@/components/badges';
import { SnapshotHint } from '@/components/offline-apiaries';
import { ApiaryTasks } from '@/components/task-list';
import { PageHeader } from '@/components/page';
import { type DueEntry, dueOfModule, dueOnDevice } from '@/components/planning';
import { ErrorView, Loading, statusOf } from '@/components/states';
import { VarroaApiaryHint } from '@/components/varroa-count';
import { formatDateTime } from '@/lib/format';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { useOwnEntries } from '@/lib/queue';
import { dueBucket } from '@/lib/schedule';
import type { ApiaryRole } from '@/types';

/** Cards the page shows at most; more are behind "Alle Stände". */
export const MAX_CARDS = 20;

/** An apiary as a card shows it; ownerName and the snapshot flags only where known. */
export interface HomeApiary {
  id: string;
  name: string;
  role: ApiaryRole;
  ownerName?: string | null;
  /** Without network: whether its round and hives are on the device. */
  stored?: { round: boolean; hives: boolean };
}

interface Card {
  apiary: HomeApiary;
  /** The names of its hives by id, for the hives that need a treatment (with network only). */
  hiveNames?: Map<string, string>;
  canEdit: boolean;
  /** The earliest plan per hive due today or overdue, oldest first. */
  due: DueEntry[];
}

/** Overdue and today only, one per hive (its earliest), oldest first. */
export function duePerHive(entries: readonly DueEntry[], now: Date): DueEntry[] {
  const byHive = new Map<string, DueEntry>();
  for (const e of [...entries].sort((a, b) => a.date.localeCompare(b.date))) {
    if (dueBucket(e.date, now) === 'upcoming' || byHive.has(e.hive.id)) continue;
    byHive.set(e.hive.id, e);
  }
  return [...byHive.values()];
}

/** Those with something due first, then by name. */
export function sortCards<T extends { apiary: { name: string }; due: readonly unknown[] }>(cards: readonly T[], lang: string): T[] {
  return [...cards].sort(
    (a, b) => Number(b.due.length > 0) - Number(a.due.length > 0) || a.apiary.name.localeCompare(b.apiary.name, lang),
  );
}

/** "Durchsicht starten" of a due hive: the form records its plan, offline only one it holds whole. */
function DueRow({ entry, network }: { entry: DueEntry; network: boolean }) {
  const { t, i18n } = useTranslation();
  const record = network ? !entry.pending && !entry.conflict : entry.recordable === true;
  const overdue = dueBucket(entry.date, new Date()) === 'overdue';
  return (
    <li className="flex flex-col gap-2 px-4 py-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="text-body-large font-medium break-words">{entry.hive.name}</span>
        <span className="text-body-medium text-on-surface-variant">{formatDateTime(entry.date, i18n.language, entry.isAllDay)}</span>
        {overdue && <Badge variant="destructive">{t('planning.group.overdue')}</Badge>}
        {entry.pending && <Badge variant="outline">{t('planning.pending')}</Badge>}
      </div>
      {record && (
        <Button asChild variant="outline" className="self-start">
          <Link to={`/inspections/${entry.id}/record`} aria-label={t('today.inspectNamed', { name: entry.hive.name })}>
            <ClipboardCheck aria-hidden="true" />
            {t('today.inspect')}
          </Link>
        </Button>
      )}
    </li>
  );
}

function ApiaryCard({ card, network }: { card: Card; network: boolean }) {
  const { t } = useTranslation();
  const id = useId();
  const { apiary, canEdit, due } = card;
  // Without network only what the device holds can start.
  const round = network || apiary.stored?.round === true;
  const batch = network || (apiary.stored?.round === true && apiary.stored.hives);
  return (
    <section aria-labelledby={id} className="bg-surface-container-low border-outline-variant flex flex-col gap-3 rounded-large border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id={id} className="text-title-large min-w-0 break-words">
          <Link to={`/apiaries/${apiary.id}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
            {apiary.name}
          </Link>
        </h2>
        <RoleBadge role={apiary.role} />
      </div>
      {network && apiary.ownerName && <p className="text-body-medium text-on-surface-variant">{t('today.owner', { name: apiary.ownerName })}</p>}
      {network && card.hiveNames && <VarroaApiaryHint apiaryId={apiary.id} hiveNames={card.hiveNames} />}
      {canEdit ? (
        <>
          <div className="flex flex-wrap gap-2">
            {round && (
              <Button asChild>
                <Link to={`/apiaries/${apiary.id}/round`} aria-label={t('today.roundNamed', { name: apiary.name })}>
                  <Footprints aria-hidden="true" />
                  {t('today.round')}
                </Link>
              </Button>
            )}
            {batch && (
              <Button asChild variant="outline">
                <Link to={`/apiaries/${apiary.id}/batch/new`} aria-label={t('today.batchNamed', { name: apiary.name })}>
                  <ClipboardList aria-hidden="true" />
                  {t('today.batch')}
                </Link>
              </Button>
            )}
          </div>
          {!round && <p className="text-body-medium text-on-surface-variant">{t('offline.noRound')}</p>}
          {due.length > 0 ? (
            <div className="flex flex-col gap-2">
              <h3 id={`${id}-due`} className="text-title-small">
                {t('planning.dueTitle')}
              </h3>
              <ul aria-labelledby={`${id}-due`} className="divide-outline-variant bg-surface-container flex flex-col divide-y rounded-medium">
                {due.map((e) => (
                  <DueRow key={e.id} entry={e} network={network} />
                ))}
              </ul>
            </div>
          ) : (
            <p className="text-body-medium text-on-surface-variant">{t('planning.nothingDue')}</p>
          )}
        </>
      ) : (
        <>
          <p className="text-body-medium text-on-surface-variant">{t('today.viewOnly')}</p>
          <Button asChild variant="outline" className="self-start">
            <Link to={`/apiaries/${apiary.id}`} aria-label={t('today.viewNamed', { name: apiary.name })}>
              <Eye aria-hidden="true" />
              {t('today.view')}
            </Link>
          </Button>
        </>
      )}
      <ApiaryTasks apiaryId={apiary.id} network={network} />
    </section>
  );
}

/** The cards, those with something due first; more than MAX_CARDS end in "Alle Stände". */
function Cards({ cards, network }: { cards: Card[]; network: boolean }) {
  const { t, i18n } = useTranslation();
  if (cards.length === 0) return <p className="text-body-large text-on-surface-variant">{t('today.empty')}</p>;
  const sorted = sortCards(cards, i18n.language);
  return (
    <>
      <ul className="flex flex-col gap-3" aria-label={t('apiary.listTitle')}>
        {sorted.slice(0, MAX_CARDS).map((c) => (
          <li key={c.apiary.id}>
            <ApiaryCard card={c} network={network} />
          </li>
        ))}
      </ul>
      {sorted.length > MAX_CARDS && (
        <Button asChild variant="outline" className="self-start">
          <Link to="/apiaries">{t('today.all')}</Link>
        </Button>
      )}
    </>
  );
}

/**
 * Entries of this account that wait on the device: signing out does not
 * wait for them, so the page says it, until all are sent.
 */
function Unsent() {
  const { t } = useTranslation();
  const count = useOwnEntries().length;
  if (count === 0) return null;
  return (
    <Alert>
      <CloudUpload aria-hidden="true" />
      <AlertDescription className="flex flex-col items-start gap-1">
        <span>{t('today.unsent', { count })}</span>
        <Link to="/queue" className="text-primary inline-flex min-h-12 items-center font-medium underline underline-offset-4">
          {t('today.queue')}
        </Link>
      </AlertDescription>
    </Alert>
  );
}

function OnlineCards({ apiaries }: { apiaries: HomeApiary[] }) {
  const due = useDueInspections('all');
  const hives = useAllHives();
  const { editHives } = usePermissions();
  if (due.isPending || hives.isPending) return <Loading />;
  if (due.isError) return <ErrorView error={due.error} retry={() => void due.refetch()} />;
  if (hives.isError) return <ErrorView error={hives.error} retry={() => void hives.refetch()} />;
  const entries = dueOfModule(due.data, hives.data);
  const now = new Date();
  const hiveNames = new Map(hives.data.map((h) => [h.id, h.name]));
  const cards = apiaries.map((a) => {
    const canEdit = editHives(a.role);
    return { apiary: a, canEdit, hiveNames, due: canEdit ? duePerHive(entries.filter((e) => e.hive.apiaryId === a.id), now) : [] };
  });
  return <Cards cards={cards} network />;
}

/** Without network: the apiaries and plans on the device, without the keeper's name (never stored). */
function OfflineCards() {
  const { t } = useTranslation();
  const { editHives } = usePermissions();
  const stored = useStoredApiaries(true);
  const editable = (stored.data?.apiaries ?? []).filter((a) => editHives(a.role));
  const device = useDeviceDue(
    editable.map((a) => a.id),
    stored.isSuccess,
  );
  if (stored.isPending || (stored.data && !device)) return <Loading />;
  if (!stored.data) return <p className="text-body-large">{t('today.unavailable')}</p>;
  const now = new Date();
  const cards = stored.data.apiaries.map((a) => {
    const canEdit = editHives(a.role);
    const d = device?.find((x) => x.apiaryId === a.id);
    return {
      apiary: { id: a.id, name: a.name, role: a.role, stored: { round: a.round, hives: !!a.hives } },
      canEdit,
      due: canEdit && d?.plans ? duePerHive(dueOnDevice(d.plans, d.hives), now) : [],
    };
  });
  return (
    <>
      <SnapshotHint at={stored.data.at} />
      <Cards cards={cards} network={false} />
    </>
  );
}

export function HelperHomePage() {
  const { t } = useTranslation();
  const network = useOnline();
  const apiaries = useApiaries();
  // Without an answer the device speaks, as on the overview.
  const offline = !network || !!apiaries.data?.offline || (apiaries.isError && statusOf(apiaries.error) === 0);
  let body;
  if (offline) body = <OfflineCards />;
  else if (apiaries.isPending) body = <Loading />;
  else if (apiaries.isError) body = <ErrorView error={apiaries.error} retry={() => void apiaries.refetch()} />;
  else body = <OnlineCards apiaries={apiaries.data.apiaries} />;
  return (
    <>
      <PageHeader title={t('today.title')} />
      <Unsent />
      {body}
    </>
  );
}
