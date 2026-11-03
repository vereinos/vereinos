// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-item-card.tsx, only veterinary
// medicines: name, stock, withdrawal period, last movement and the note
// below the minimum, with buttons to book, look back, edit, archive and
// (without movements) delete.
import { AlertTriangle, Archive, History, Pencil, Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { formatStockQuantity } from '@/lib/stock-units';
import type { DisplayUnit, StockItem, StockUnit } from '@/types';

/** Quantities of an item for people, with the unit names of the page. */
export function useStockQuantity() {
  const { t, i18n } = useTranslation();
  const label = (u: DisplayUnit) => t(`inventory.unit.${u}`);
  return (quantity: number, unit: StockUnit, options?: { sign?: boolean }) =>
    formatStockQuantity(quantity, unit, i18n.language, label, options);
}

/** A calendar day stored as midnight UTC (expiry dates), in the language of the page. */
export function formatDay(iso: string, lang: string): string {
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeZone: 'UTC' }).format(new Date(iso));
}

export function belowMinimum(item: StockItem): boolean {
  return item.minQuantity !== null && item.quantity < item.minQuantity;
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
  onDelete,
}: {
  item: StockItem;
  /** Archived items are only to read. */
  canWrite: boolean;
  offline: Offline;
  onBook: () => void;
  onHistory: () => void;
  onEdit: () => void;
  onArchive: () => void;
  onDelete: () => void;
}) {
  const { t, i18n } = useTranslation();
  const quantity = useStockQuantity();
  const low = belowMinimum(item);
  const meta = [
    item.withdrawalPeriodDays === null
      ? t('inventory.noWithdrawal')
      : t('inventory.withdrawal', { count: item.withdrawalPeriodDays }),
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
      <div className="flex flex-wrap items-center gap-2">
        {write && (
          <Button type="button" variant="secondary" aria-label={t('inventory.bookFor', { name: item.name })} onClick={onBook} {...off}>
            <Plus aria-hidden="true" />
            {t('inventory.book')}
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
