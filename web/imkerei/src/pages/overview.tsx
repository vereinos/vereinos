// The start page after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): its dashboard with overdue inspections and
// warnings, without tiles of figures and weather. Due inspections of every
// apiary from three list queries (overdue, scheduled up to the end of the
// local day, hives) and the apiaries; without network from the plans on
// the device. The hints come from the own stock and the treatments, only
// with network.
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import {
  useAllHives,
  useApiaries,
  useDeviceDue,
  useDueInspections,
  useRecentTreatments,
  useStockItems,
  useStockLotsOf,
  useStoredApiaries,
} from '@/api/hooks';
import { useVarroaStatus, useVarroaThresholds } from '@/api/varroa-hooks';
import { SnapshotHint } from '@/components/offline-apiaries';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ApiaryDue, type DueEntry, dueOfModule, dueOnDevice } from '@/components/planning';
import { ErrorView, Loading, statusOf } from '@/components/states';
import { TasksSection } from '@/components/task-list';
import { showDay } from '@/components/varroa-count';
import { formatDate } from '@/lib/format';
import { belowMinimum, lotState } from '@/lib/inventory';
import { useOnline } from '@/lib/online';
import { usePermissions } from '@/lib/permissions';
import { dueBucket } from '@/lib/schedule';
import { formatDay, useStockQuantity } from '@/lib/stock-units';
import { reviewDismissed } from '@/lib/varroa';
import type { Action, ApiaryRole, Hive, StockItem, StockLot } from '@/types';

/** Items whose lots the overview asks for, one query each. */
const MAX_LOT_ITEMS = 50;

type HintKind = 'varroa' | 'expired' | 'soon' | 'minimum' | 'withdrawal' | 'thresholds';

/** In this order: the most urgent first. */
const KINDS: readonly HintKind[] = ['varroa', 'expired', 'soon', 'minimum', 'withdrawal', 'thresholds'];

/** The name of a kind; both varroa kinds say "Varroa". */
const kindKey = (k: HintKind) => (k === 'varroa' || k === 'thresholds' ? 'varroa.hint.kindVarroa' : `overview.kind.${k}`);
const kindVariant = (k: HintKind) =>
  k === 'expired' || k === 'varroa' ? 'destructive' : k === 'minimum' || k === 'thresholds' ? 'outline' : 'tertiary';

interface Hint {
  key: string;
  kind: HintKind;
  text: string;
  to: string;
  /** Within a kind: the earliest first. */
  order: string;
}

interface DueApiary {
  apiary: { id: string; name: string };
  canEdit: boolean;
  entries: DueEntry[];
}

function Section({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-3" aria-labelledby={id}>
      <h2 id={id} className="text-title-large">
        {title}
      </h2>
      {children}
    </section>
  );
}

/**
 * "Fällige Durchsichten": an apiary each (by name), or "Heute ist nichts
 * fällig." with the way to the apiaries. fromDevice: the list comes from
 * the device.
 */
function Due({ list, fromDevice = false }: { list: DueApiary[]; fromDevice?: boolean }) {
  const { t, i18n } = useTranslation();
  const id = useId();
  const offline = useOfflineReason({ queue: true });
  const [announcement, setAnnouncement] = useState('');
  const now = new Date();
  // Without network the device holds later plans too.
  const shown = list
    .map((a) => ({ ...a, entries: a.entries.filter((e) => dueBucket(e.date, now) !== 'upcoming') }))
    .filter((a) => a.entries.length > 0)
    .sort((a, b) => a.apiary.name.localeCompare(b.apiary.name, i18n.language));
  return (
    <Section id={id} title={t('planning.dueTitle')}>
      <p role="status" className="text-body-large empty:hidden">
        {announcement}
      </p>
      {shown.some((a) => a.canEdit) && offline.reason}
      {shown.length === 0 ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-body-large text-on-surface-variant">{t('planning.nothingDue')}</p>
          <Button asChild variant="outline">
            <Link to="/apiaries">{t('nav.apiaries')}</Link>
          </Button>
        </div>
      ) : (
        shown.map((a) => (
          <ApiaryDue
            key={a.apiary.id}
            apiary={a.apiary}
            entries={a.entries}
            canEdit={a.canEdit}
            offline={offline}
            onQueued={setAnnouncement}
            fromDevice={fromDevice}
          />
        ))
      )}
    </Section>
  );
}

/** The due inspections of every apiary from the module. */
function OnlineDue({ apiaries }: { apiaries: { id: string; name: string; role: ApiaryRole }[] }) {
  const due = useDueInspections('all');
  const hives = useAllHives();
  const { editHives } = usePermissions();
  if (due.isPending || hives.isPending) return <Loading />;
  if (due.isError) return <ErrorView error={due.error} retry={() => void due.refetch()} />;
  if (hives.isError) return <ErrorView error={hives.error} retry={() => void hives.refetch()} />;
  const entries = dueOfModule(due.data, hives.data);
  const list = apiaries.map((a) => ({
    apiary: a,
    canEdit: editHives(a.role),
    entries: entries.filter((e) => e.hive.apiaryId === a.id),
  }));
  return <Due list={list} />;
}

/**
 * "Hinweise": hives that need a treatment against varroa, lots, minimum
 * stock, withdrawal periods and the varroa thresholds still to check, the
 * most urgent first.
 */
function Hints() {
  const { t, i18n } = useTranslation();
  const id = useId();
  const quantity = useStockQuantity();
  const items = useStockItems(false);
  const withStock = (items.data ?? []).filter((x) => !x.archived && x.quantity > 0).slice(0, MAX_LOT_ITEMS);
  const lots = useStockLotsOf(withStock.map((x) => x.id));
  const treatments = useRecentTreatments();
  const hives = useAllHives();
  const apiaries = useApiaries();
  const varroa = useVarroaStatus();
  const { write } = usePermissions();
  const thresholds = useVarroaThresholds(undefined, write);

  const stockLoading = items.isPending || lots.some((q) => q.isPending);
  const stockFailed = items.isError || lots.some((q) => q.isError);
  const withdrawalLoading = treatments.isPending || hives.isPending || apiaries.isPending;
  const withdrawalFailed = treatments.isError || hives.isError || apiaries.isError;

  const now = new Date();
  const hints: Hint[] = [];
  if (!stockFailed && !stockLoading) {
    hints.push(...lotHints(withStock, lots.map((q) => q.data ?? []), now, (kind, item, lot) =>
      t(`overview.hint.${kind}`, { item: item.name, lot: lot.lotNumber, date: formatDay(lot.expiryDate!, i18n.language) }),
    ));
    for (const item of items.data ?? []) {
      if (item.archived || !belowMinimum(item)) continue;
      hints.push({
        key: `minimum-${item.id}`,
        kind: 'minimum',
        text: t('overview.hint.minimum', {
          item: item.name,
          quantity: quantity(item.quantity, item.unit),
          minimum: quantity(item.minQuantity!, item.unit),
        }),
        to: '/inventory',
        order: item.name,
      });
    }
  }
  if (!withdrawalLoading && !withdrawalFailed) {
    const names = new Map(apiaries.data?.apiaries.map((a) => [a.id, a.name]));
    for (const w of withdrawals(treatments.data, hives.data, now)) {
      hints.push({
        key: `withdrawal-${w.hive.id}`,
        kind: 'withdrawal',
        text: t('overview.hint.withdrawal', {
          hive: w.hive.name,
          apiary: names.get(w.hive.apiaryId) ?? t('nav.apiary'),
          date: formatDate(w.until, i18n.language),
        }),
        to: `/hives/${w.hive.id}`,
        order: w.until,
      });
    }
  }
  if (varroa.data && hives.data) {
    const names = new Map(apiaries.data?.apiaries.map((a) => [a.id, a.name]));
    const hiveNames = new Map(hives.data.map((h) => [h.id, h.name]));
    for (const s of varroa.data.filter((x) => x.treatmentNeeded)) {
      hints.push({
        key: `varroa-${s.hiveId}`,
        kind: 'varroa',
        text: t('varroa.hint.treatment', {
          hive: hiveNames.get(s.hiveId) ?? t('nav.hive'),
          apiary: names.get(s.apiaryId) ?? t('nav.apiary'),
          date: showDay(s.date, i18n.language),
        }),
        to: `/hives/${s.hiveId}`,
        order: s.date,
      });
    }
  }
  if (thresholds.data && thresholds.data.confirmedAt === null && !reviewDismissed()) {
    hints.push({ key: 'varroa-thresholds', kind: 'thresholds', text: t('varroa.hint.thresholds'), to: '/varroa-thresholds', order: '' });
  }
  hints.sort((a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || a.order.localeCompare(b.order));
  const loading = stockLoading || withdrawalLoading;

  return (
    <Section id={id} title={t('overview.hintsTitle')}>
      {hints.length > 0 && (
        <ul className="divide-outline-variant bg-surface-container-low flex flex-col divide-y rounded-large">
          {hints.map((h) => (
            <li key={h.key} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2">
              <Badge variant={kindVariant(h.kind)}>{t(kindKey(h.kind))}</Badge>
              <Link
                to={h.to}
                className="text-body-large text-primary inline-flex min-h-12 min-w-0 items-center break-words underline-offset-4 hover:underline"
              >
                {h.text}
              </Link>
            </li>
          ))}
        </ul>
      )}
      {stockFailed && <p className="text-body-medium text-error">{t('overview.stockError')}</p>}
      {withdrawalFailed && <p className="text-body-medium text-error">{t('overview.withdrawalError')}</p>}
      {varroa.isError && <p className="text-body-medium text-error">{t('varroa.statusError')}</p>}
      {loading ? <Loading /> : hints.length === 0 && !stockFailed && !withdrawalFailed && (
        <p className="text-body-large text-on-surface-variant">{t('overview.noHints')}</p>
      )}
    </Section>
  );
}

/** Expired and soon expiring lots of the items, in the order of items. */
export function lotHints(
  items: readonly StockItem[],
  lots: readonly (readonly StockLot[])[],
  now: Date,
  text: (kind: 'expired' | 'soon', item: StockItem, lot: StockLot) => string,
): Hint[] {
  return items.flatMap((item, i) =>
    (lots[i] ?? []).flatMap((lot) => {
      const state = lotState(lot.expiryDate, now);
      if (!state) return [];
      return [{ key: `${state}-${item.id}-${lot.lotNumber}`, kind: state, text: text(state, item, lot), to: '/inventory', order: lot.expiryDate! }];
    }),
  );
}

/**
 * The hives that are not archived with a withdrawal period still running:
 * the latest end of their treatments each.
 */
export function withdrawals(treatments: readonly Action[], hives: readonly Hive[], now: Date): { hive: Hive; until: string }[] {
  const byId = new Map(hives.filter((h) => h.status !== 'ARCHIVED').map((h) => [h.id, h]));
  const latest = new Map<string, string>();
  for (const a of treatments) {
    const until = a.details?.withdrawalUntil;
    if (a.type !== 'TREATMENT' || typeof until !== 'string' || !a.hiveId || Date.parse(until) <= now.getTime()) continue;
    const before = latest.get(a.hiveId);
    if (before === undefined || Date.parse(until) > Date.parse(before)) latest.set(a.hiveId, until);
  }
  return [...latest].flatMap(([hiveId, until]) => {
    const hive = byId.get(hiveId);
    return hive ? [{ hive, until }] : [];
  });
}

/** Without network: the plans on the device of the apiaries where the person may edit hives. */
function OfflineOverview() {
  const { t } = useTranslation();
  const hintsId = useId();
  const tasksId = useId();
  const { editHives } = usePermissions();
  const stored = useStoredApiaries(true);
  const editable = (stored.data?.apiaries ?? []).filter((a) => editHives(a.role));
  const device = useDeviceDue(
    editable.map((a) => a.id),
    stored.isSuccess,
  );
  if (stored.isPending || (stored.data && !device)) return <Loading />;
  const kept = (device ?? []).filter((d) => d.plans !== null);
  if (!stored.data || kept.length === 0) {
    return <p className="text-body-large">{t('overview.unavailable')}</p>;
  }
  const list = kept.map((d) => {
    const a = editable.find((x) => x.id === d.apiaryId)!;
    return { apiary: { id: a.id, name: a.name }, canEdit: true, entries: dueOnDevice(d.plans!, d.hives) };
  });
  return (
    <>
      <SnapshotHint at={stored.data.at} />
      <Due list={list} fromDevice />
      <Section id={tasksId} title={t('tasks.title')}>
        <p className="text-body-large text-on-surface-variant">{t('tasks.offline')}</p>
      </Section>
      <Section id={hintsId} title={t('overview.hintsTitle')}>
        <p className="text-body-large text-on-surface-variant">{t('overview.hintsOffline')}</p>
      </Section>
    </>
  );
}

export function OverviewPage() {
  const { t } = useTranslation();
  const network = useOnline();
  const apiaries = useApiaries();
  // Without an answer the device speaks: from the snapshot, or the plain note that there is none.
  const offline = !network || !!apiaries.data?.offline || (apiaries.isError && statusOf(apiaries.error) === 0);
  let body;
  if (offline) body = <OfflineOverview />;
  else if (apiaries.isPending) body = <Loading />;
  else if (apiaries.isError) body = <ErrorView error={apiaries.error} retry={() => void apiaries.refetch()} />;
  else {
    body = (
      <>
        <OnlineDue apiaries={apiaries.data.apiaries} />
        <TasksSection apiaries={apiaries.data.apiaries} />
        <Hints />
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('overview.title')} />
      {body}
    </>
  );
}
