// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/stock-history-dialog.tsx: the open
// lots of an item (as the server orders them) with a note on expired and
// soon expiring ones, then its movements, newest first. Only to read: the
// module neither changes nor deletes movements.
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { useStockLots, useStockMovements } from '@/api/hooks';
import { ErrorView, Loading } from '@/components/states';
import { formatDate, isoToDay, localDay } from '@/lib/format';
import { formatDay, useStockQuantity } from '@/lib/stock-units';
import type { StockItem, StockLot, StockMovement } from '@/types';

/** Days ahead in which a lot counts as expiring soon. */
const SOON_DAYS = 30;

/** expired before today, soon within the next 30 days (calendar days, local). */
export function lotState(expiryDate: string | null, now: Date): 'expired' | 'soon' | null {
  if (expiryDate === null) return null;
  const day = isoToDay(expiryDate);
  const today = localDay(now.toISOString());
  if (day < today) return 'expired';
  const limit = new Date(now);
  limit.setDate(limit.getDate() + SOON_DAYS);
  return day <= localDay(limit.toISOString()) ? 'soon' : null;
}

function LotLine({ lot, item }: { lot: StockLot; item: StockItem }) {
  const { t, i18n } = useTranslation();
  const quantity = useStockQuantity();
  const state = lotState(lot.expiryDate, new Date());
  return (
    <li className="bg-surface-container flex flex-wrap items-center justify-between gap-2 rounded-medium px-3 py-2">
      <span className="flex min-w-0 flex-col">
        <span className="text-body-large break-words">{t('inventory.detail.lot', { lot: lot.lotNumber })}</span>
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
    m.lotNumber ? t('inventory.detail.lot', { lot: m.lotNumber }) : '',
    m.supplier ? t('inventory.detail.supplier', { supplier: m.supplier }) : '',
    m.expiryDate ? t('inventory.detail.expires', { date: formatDay(m.expiryDate, i18n.language) }) : '',
  ].filter(Boolean);
  return (
    <li className="flex flex-col gap-1 py-2">
      <span className="flex flex-wrap items-baseline justify-between gap-2">
        <span className="text-body-large">
          {t(`inventory.movement.${m.type}`, { defaultValue: m.type })} · {formatDate(m.date, i18n.language)}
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
    </li>
  );
}

export function StockHistory({ item, titleId, onClose }: { item: StockItem; titleId: string; onClose: () => void }) {
  const { t } = useTranslation();
  const movements = useStockMovements(item.id);
  const lots = useStockLots(item.id);
  return (
    <div className="flex flex-col gap-4">
      <section className="flex flex-col gap-2" aria-labelledby={`${titleId}-lots`}>
        <h3 id={`${titleId}-lots`} className="text-title-medium">
          {t('inventory.detail.lotsTitle')}
        </h3>
        {lots.isPending ? (
          <Loading />
        ) : lots.isError ? (
          <ErrorView error={lots.error} retry={() => void lots.refetch()} />
        ) : lots.data.length === 0 ? (
          <p className="text-body-medium text-on-surface-variant">{t('inventory.detail.noLots')}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {lots.data.map((l, i) => (
              <LotLine key={`${l.lotNumber}-${l.expiryDate ?? ''}-${i}`} lot={l} item={item} />
            ))}
          </ul>
        )}
      </section>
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
