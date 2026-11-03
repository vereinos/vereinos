// Restoring an archived item. Archiving unlinked its product: a catalog
// item gets it back from the module, any other needs the product chosen
// again (the one of the same name is suggested).
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { useOwnTreatmentProducts, useRestoreStockItem } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Field, selectClass } from '@/components/field';
import { MutationError, statusOf } from '@/components/states';
import type { StockItem, TreatmentProduct } from '@/types';

/** Mounted again per item (key): the choice and the error start empty. */
export function StockRestoreDialog({ item, onClose }: { item: StockItem | null; onClose: () => void }) {
  const { t } = useTranslation();
  const restore = useRestoreStockItem();
  const needsProduct = item !== null && item.catalogId === null;
  const products = useOwnTreatmentProducts(needsProduct);
  const [picked, setPicked] = useState<string | null>(null);
  const list = needsProduct ? (products.data ?? []) : [];
  const same = list.find((p) => p.name.trim().toLowerCase() === item?.name.trim().toLowerCase());
  const product = picked ?? same?.id ?? '';
  const own = list.filter((p) => !p.isBuiltIn);
  const builtin = list.filter((p) => p.isBuiltIn);
  const option = (p: TreatmentProduct) => (
    <option key={p.id} value={p.id}>
      {p.name}
    </option>
  );

  return (
    <ConfirmDialog
      open={item !== null}
      title={t('inventory.restoreTitle', { name: item?.name ?? '' })}
      text={t(needsProduct ? 'inventory.restoreTextProduct' : 'inventory.restoreText')}
      confirm={t('inventory.restore')}
      tone="default"
      busy={restore.isPending}
      disabled={needsProduct && product === ''}
      offlineText={t('inventory.offline')}
      onCancel={onClose}
      onConfirm={() =>
        item &&
        restore.mutate({ id: item.id, treatmentProductId: needsProduct ? product : undefined }, { onSuccess: onClose })
      }
    >
      {(needsProduct || !!restore.error) && (
        <div className="mb-4 flex flex-col gap-3">
          {needsProduct && (
            <Field
              label={t('inventory.field.product')}
              hint={product === '' ? t('inventory.field.productRequired') : undefined}
            >
              <select className={selectClass()} value={product} onChange={(e) => setPicked(e.target.value)}>
                <option value="">{t('inventory.field.choose')}</option>
                {own.length > 0 && <optgroup label={t('inventory.field.ownGroup')}>{own.map(option)}</optgroup>}
                {builtin.length > 0 && <optgroup label={t('inventory.field.builtinGroup')}>{builtin.map(option)}</optgroup>}
              </select>
            </Field>
          )}
          {needsProduct && products.isError && (
            <p role="alert" className="text-body-small text-error">
              {t('inventory.field.productsError')}
            </p>
          )}
          {statusOf(restore.error) === 409 ? (
            <Alert role="alert" variant="destructive">
              <AlertDescription>{t('inventory.restoreTaken')}</AlertDescription>
            </Alert>
          ) : (
            <MutationError error={restore.error} />
          )}
        </div>
      )}
    </ConfirmDialog>
  );
}
