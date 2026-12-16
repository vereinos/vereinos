// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-item-card.tsx: name, stock, the
// withdrawal period of a medicine or the feed type of feed, last movement
// and the note below the minimum, with buttons to book, look back, edit,
// archive and (without movements) delete; archived ones to restore.
// Finished honey shows its lots with jars and best-before date.
import { AlertTriangle, Archive, ArchiveRestore, History, Pencil, Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useStockLots } from '@/api/hooks';
import { formatDate, formatNumber } from '@/lib/format';
import { belowMinimum } from '@/lib/inventory';
import { useStockQuantity } from '@/lib/stock-units';
import type { StockItem } from '@/types';
import { useFeedTypeName } from './feed-type-select';

/** The lots of finished honey in stock: lot number, jars and best-before date. */
function HoneyLots({ item }: { item: StockItem }) {
  const { t, i18n } = useTranslation();
  const lots = useStockLots(item.id);
  if (lots.isPending) return null;
  if (lots.isError) return <p className="text-body-medium text-on-surface-variant">{t('inventory.honeyLots.error')}</p>;
  if (lots.data.length === 0) return <p className="text-body-medium text-on-surface-variant">{t('inventory.honeyLots.none')}</p>;
  return (
    <ul className="divide-outline-variant flex flex-col divide-y" aria-label={t('inventory.honeyLots.title', { name: item.name })}>
      {lots.data.map((l) => (
        <li key={l.lotNumber} className="text-body-medium flex flex-wrap justify-between gap-x-4 py-2">
          <span className="break-words">{t('inventory.honeyLots.lot', { lot: l.lotNumber })}</span>
          <span>{t('inventory.honeyLots.jars', { count: l.quantity, quantity: formatNumber(l.quantity, i18n.language, 0) })}</span>
          <span className="text-on-surface-variant">
            {l.expiryDate ? t('inventory.honeyLots.bestBefore', { date: formatDate(l.expiryDate, i18n.language) }) : ''}
          </span>
        </li>
      ))}
    </ul>
  );
}

export interface Offline {
  online: boolean;
  describedBy?: string;
}

export function StockItemCard({
  item,
  canWrite,
  offline,
  onBook,
  onHistory,
  onEdit,
  onArchive,
  onRestore,
  onDelete,
}: {
  item: StockItem;
  /** Archived items are only to read and to restore. */
  canWrite: boolean;
  offline: Offline;
  onBook: () => void;
  onHistory: () => void;
  onEdit: () => void;
  onArchive: () => void;
  onRestore: () => void;
  onDelete: () => void;
}) {
  const { t, i18n } = useTranslation();
  const quantity = useStockQuantity();
  const feedTypeName = useFeedTypeName();
  const low = belowMinimum(item);
  const feedType = feedTypeName(item.feedTypeId);
  const meta = [
    item.category === 'TREATMENT'
      ? item.withdrawalPeriodDays === null
        ? t('inventory.noWithdrawal')
        : t('inventory.withdrawal', { count: item.withdrawalPeriodDays })
      : '',
    item.category === 'FEED' ? (feedType ? t('inventory.feedType', { name: feedType }) : t('inventory.noFeedType')) : '',
    item.category === 'HONEY' && item.honeyType ? t('inventory.honeyType', { type: item.honeyType }) : '',
    item.minQuantity !== null ? t('inventory.min', { quantity: quantity(item.minQuantity, item.unit) }) : '',
    item.lastMovementAt
      ? t('inventory.lastMovement', {
          date: new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' }).format(new Date(item.lastMovementAt)),
        })
      : t('inventory.noMovement'),
  ].filter(Boolean);
  const write = canWrite && !item.archived;
  const off = { disabled: !offline.online, 'aria-describedby': offline.describedBy };

  return (
    <li className="bg-surface-container-low flex flex-col gap-3 rounded-large p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="flex min-w-0 flex-col gap-1">
          <h3 className="text-title-medium break-words">{item.name}</h3>
          <p className="text-body-large">{t('inventory.stock', { quantity: quantity(item.quantity, item.unit) })}</p>
        </div>
        <div className="flex flex-wrap gap-1">
          {item.archived && <Badge variant="outline">{t('inventory.archivedBadge')}</Badge>}
          {low && (
            <Badge variant="destructive">
              <AlertTriangle aria-hidden="true" />
              {t('inventory.belowMin')}
            </Badge>
          )}
        </div>
      </div>
      <p className="text-body-medium text-on-surface-variant break-words">{meta.join(' · ')}</p>
      {item.category === 'HONEY' && !item.archived && <HoneyLots item={item} />}
      <div className="flex flex-wrap items-center gap-2">
        {write && (
          <Button type="button" variant="secondary" aria-label={t('inventory.bookFor', { name: item.name })} onClick={onBook} {...off}>
            <Plus aria-hidden="true" />
            {t('inventory.book')}
          </Button>
        )}
        {canWrite && item.archived && (
          <Button type="button" variant="secondary" aria-label={t('inventory.restoreFor', { name: item.name })} onClick={onRestore} {...off}>
            <ArchiveRestore aria-hidden="true" />
            {t('inventory.restore')}
          </Button>
        )}
        <Button type="button" variant="outline" aria-label={t('inventory.historyOf', { name: item.name })} onClick={onHistory}>
          <History aria-hidden="true" />
          {t('inventory.history')}
        </Button>
        {write && (
          <div className="ms-auto flex flex-wrap gap-1">
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('inventory.edit', { name: item.name })}
              title={t('inventory.edit', { name: item.name })}
              onClick={onEdit}
              {...off}
            >
              <Pencil aria-hidden="true" />
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('inventory.archive', { name: item.name })}
              title={t('inventory.archive', { name: item.name })}
              onClick={onArchive}
              {...off}
            >
              <Archive aria-hidden="true" />
            </Button>
            {item.lastMovementAt === null && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t('inventory.delete', { name: item.name })}
                title={t('inventory.delete', { name: item.name })}
                onClick={onDelete}
                {...off}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            )}
          </div>
        )}
      </div>
    </li>
  );
}
