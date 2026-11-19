// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-history-dialog.tsx: the open
// lots of an item (as the server orders them) with a note on expired and
// soon expiring ones, then its movements, newest first; feed consumed by a
// feeding says so. Working material shows lots only when it has open
// ones. The module neither changes nor deletes movements; each one takes
// receipts (Belege, 3d).
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useStockLots, useStockMovements } from '@/api/hooks';
import { AttachmentsPanel } from '@/components/attachments-panel';
import { ErrorView, Loading } from '@/components/states';
import { formatDate } from '@/lib/format';
import { lotState } from '@/lib/inventory';
import { formatDay, useStockQuantity } from '@/lib/stock-units';
import type { StockItem, StockLot, StockMovement } from '@/types';

// A medicine has batches (Ch.-B.), finished goods count per lot (L).
function lotKey(item: StockItem) {
  return item.category === 'TREATMENT' ? 'inventory.detail.lot' : 'inventory.honeyLots.lot';
}

function LotLine({ lot, item }: { lot: StockLot; item: StockItem }) {
  const { t, i18n } = useTranslation();
  const quantity = useStockQuantity();
  const state = lotState(lot.expiryDate, new Date());
  return (
    <li className="bg-surface-container flex flex-wrap items-center justify-between gap-2 rounded-medium px-3 py-2">
      <span className="flex min-w-0 flex-col">
        <span className="text-body-large break-words">{t(lotKey(item), { lot: lot.lotNumber })}</span>
        <span className="text-body-medium text-on-surface-variant">
          {[
            t('inventory.detail.rest', { quantity: quantity(lot.quantity, item.unit) }),
            lot.expiryDate ? t('inventory.detail.expires', { date: formatDay(lot.expiryDate, i18n.language) }) : t('inventory.detail.noExpiry'),
          ].join(' · ')}
        </span>
      </span>
      {state === 'expired' && <Badge variant="destructive">{t('inventory.detail.expired')}</Badge>}
      {state === 'soon' && <Badge variant="tertiary">{t('inventory.detail.expiresSoon')}</Badge>}
    </li>
  );
}

function MovementLine({ movement: m, item }: { movement: StockMovement; item: StockItem }) {
  const { t, i18n } = useTranslation();
  const quantity = useStockQuantity();
  const details = [
    m.lotNumber ? t(lotKey(item), { lot: m.lotNumber }) : '',
    m.supplier ? t('inventory.detail.supplier', { supplier: m.supplier }) : '',
    m.expiryDate ? t('inventory.detail.expires', { date: formatDay(m.expiryDate, i18n.language) }) : '',
  ].filter(Boolean);
  const fromFeeding = m.type === 'CONSUMPTION' && m.actionId !== null && item.category === 'FEED';
  return (
    <li className="flex flex-col gap-1 py-2">
      <span className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="text-body-large">
          {t(`inventory.movement.${m.type}`, { defaultValue: m.type })}
          {fromFeeding && ` ${t('inventory.detail.fromFeeding')}`} · {formatDate(m.date, i18n.language)}
        </span>
        <span className="text-body-large font-medium">{quantity(m.quantity, item.unit, { sign: true })}</span>
      </span>
      {m.type === 'CONSUMPTION' && m.hiveName && (
        <span className="text-body-medium">
          {m.hiveId ? (
            <Link to={`/hives/${m.hiveId}`} className="text-primary inline-flex min-h-12 items-center underline underline-offset-4">
              {m.hiveName}
            </Link>
          ) : (
            m.hiveName
          )}
        </span>
      )}
      {details.length > 0 && <span className="text-body-medium text-on-surface-variant break-words">{details.join(' · ')}</span>}
      <AttachmentsPanel
        target={{ kind: 'movement', id: m.id }}
        count={m.attachments ?? 0}
        medicine={item.category === 'TREATMENT' && (m.type === 'PURCHASE' || m.type === 'ADJUSTMENT')}
      />
    </li>
  );
}

export function StockHistory({ item, titleId, onClose }: { item: StockItem; titleId: string; onClose: () => void }) {
  const { t } = useTranslation();
  const movements = useStockMovements(item.id);
  const lots = useStockLots(item.id);
  const medicine = item.category === 'TREATMENT';
  const showLots = medicine || !lots.isSuccess || lots.data.length > 0;
  return (
    <div className="flex flex-col gap-4">
      {showLots && (
        <section className="flex flex-col gap-2" aria-labelledby={`${titleId}-lots`}>
          <h3 id={`${titleId}-lots`} className="text-title-medium">
            {medicine ? t('inventory.detail.lotsTitle') : t('inventory.honeyLots.title', { name: item.name })}
          </h3>
          {lots.isPending ? (
            <Loading />
          ) : lots.isError ? (
            <ErrorView error={lots.error} retry={() => void lots.refetch()} />
          ) : lots.data.length === 0 ? (
            <p className="text-body-medium text-on-surface-variant">{t(medicine ? 'inventory.detail.noLots' : 'inventory.honeyLots.none')}</p>
          ) : (
            <ul className="flex flex-col gap-2">
              {lots.data.map((l, i) => (
                <LotLine key={`${l.lotNumber}-${l.expiryDate ?? ''}-${i}`} lot={l} item={item} />
              ))}
            </ul>
          )}
        </section>
      )}
      <section className="flex flex-col gap-2" aria-labelledby={`${titleId}-movements`}>
        <h3 id={`${titleId}-movements`} className="text-title-medium">
          {t('inventory.detail.movementsTitle')}
        </h3>
        {movements.isPending ? (
          <Loading />
        ) : movements.isError ? (
          <ErrorView error={movements.error} retry={() => void movements.refetch()} />
        ) : movements.data.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('inventory.detail.noMovements')}</p>
        ) : (
          <ul className="divide-outline-variant flex flex-col divide-y">
            {movements.data.map((m) => (
              <MovementLine key={m.id} movement={m} item={item} />
            ))}
          </ul>
        )}
      </section>
      <div className="flex justify-end">
        <Button type="button" variant="ghost" onClick={onClose}>
          {t('inventory.detail.close')}
        </Button>
      </div>
    </div>
  );
}
