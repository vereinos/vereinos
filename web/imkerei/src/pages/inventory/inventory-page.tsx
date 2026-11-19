// After Stockkarte (fork of Hive-Pal, MIT, see modules/imkerei/NOTICE):
// apps/frontend/src/pages/inventory/inventory-page.tsx, built like
// pages/treatment-products.tsx: the own stock of every category as cards,
// grouped by category with filter chips, with native <dialog>s to add,
// change, book and look back. Finished honey ("Fertigware") comes from
// fillings and is not created here. Only with network: it
// reads through React Query, keeps nothing on the device and has no
// offline queue.
import { Bug, Check, Pill, Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { useCreateStockItem, useCreateStockMovement, useDeleteStockItem, useStockItems, useUpdateStockItem } from '@/api/hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading, MutationError, statusOf } from '@/components/states';
import { CATEGORY_FILTERS, type CategoryFilter, groupByCategory } from '@/lib/inventory';
import { usePermissions } from '@/lib/permissions';
import { CREATABLE_CATEGORIES, type CreatableCategory, type StockCategory, type StockItem } from '@/types';
import { StockHistory } from './stock-history-dialog';
import { StockItemCard } from './stock-item-card';
import { StockItemCreateForm, StockItemEditForm } from './stock-item-dialog';
import { StockMovementForm } from './stock-movement-dialog';
import { StockRestoreDialog } from './stock-restore-dialog';

const onConflictOf = (e: unknown, onConflict: () => void) => {
  if (statusOf(e) === 409) onConflict();
};

type Open = { kind: 'create'; category?: CreatableCategory } | { kind: 'edit' | 'book' | 'history'; item: StockItem } | null;

/** The category a new item starts in: the one shown, unless it is one nobody creates items in. */
const creatable = (c: CategoryFilter | StockCategory): CreatableCategory | undefined =>
  (CREATABLE_CATEGORIES as readonly string[]).includes(c) ? (c as CreatableCategory) : undefined;

/** The archive dialog says what the item loses: a product, a feed type or nothing. */
function archiveTextKey(item: StockItem | null): string {
  if (item?.category === 'TREATMENT') return 'inventory.archiveText';
  return item?.category === 'FEED' ? 'inventory.archiveTextFeed' : 'inventory.archiveTextMaterial';
}

/** M3 filter chips: one category or all, as toggle buttons with a 48 px target. */
function FilterChips({ value, onChange }: { value: CategoryFilter; onChange: (f: CategoryFilter) => void }) {
  const { t } = useTranslation();
  return (
    <div role="group" aria-label={t('inventory.filter.label')} className="flex flex-wrap gap-2">
      {CATEGORY_FILTERS.map((f) => {
        const selected = f === value;
        return (
          <button
            key={f}
            type="button"
            aria-pressed={selected}
            onClick={() => onChange(f)}
            className={
              'text-label-large focus-visible:outline-ring inline-flex min-h-12 items-center gap-2 rounded-small border px-4 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-solid ' +
              (selected
                ? 'bg-secondary-container text-on-secondary-container border-transparent'
                : 'border-outline text-on-surface-variant hover:bg-on-surface/8')
            }
          >
            {selected && <Check aria-hidden="true" className="size-4" />}
            {t(`inventory.filter.${f}`)}
          </button>
        );
      })}
    </div>
  );
}

/** A failed delete: with movements the server says 409, and the page says what to do instead. */
function DeleteError({ error }: { error: unknown }) {
  const { t } = useTranslation();
  if (!error) return null;
  if (statusOf(error) !== 409) return <MutationError error={error} />;
  return (
    <Alert role="alert" variant="destructive">
      <AlertDescription>{t('inventory.hasMovements')}</AlertDescription>
    </Alert>
  );
}

export function InventoryPage() {
  const { t } = useTranslation();
  const titleId = useId();
  const [showArchived, setShowArchived] = useState(false);
  const [filter, setFilter] = useState<CategoryFilter>('ALL');
  const query = useStockItems(showArchived);
  const create = useCreateStockItem();
  const update = useUpdateStockItem();
  const archive = useUpdateStockItem();
  const remove = useDeleteStockItem();
  const book = useCreateStockMovement();
  // The stock is the person's own: the right to write is enough, there is no apiary role.
  const { write } = usePermissions();
  const offline = useOfflineReason({ text: t('inventory.offline') });
  const [open, setOpen] = useState<Open>(null);
  const [archiving, setArchiving] = useState<StockItem | null>(null);
  const [restoring, setRestoring] = useState<StockItem | null>(null);
  const [deleting, setDeleting] = useState<StockItem | null>(null);

  const close = () => {
    setOpen(null);
    create.reset();
    update.reset();
    book.reset();
  };
  const createButton = (category?: CreatableCategory) => (
    <Button
      type="button"
      onClick={() => setOpen({ kind: 'create', category })}
      disabled={!offline.online}
      aria-describedby={offline.describedBy}
    >
      <Plus aria-hidden="true" />
      {t('inventory.create')}
    </Button>
  );
  const manage = (
    <Button asChild variant="outline">
      <Link to="/treatment-products">
        <Pill aria-hidden="true" />
        {t('inventory.manageProducts')}
      </Link>
    </Button>
  );
  const thresholdsLink = write && (
    <Button asChild variant="outline">
      <Link to="/varroa-thresholds">
        <Bug aria-hidden="true" />
        {t('varroa.thresholds.link')}
      </Link>
    </Button>
  );

  const honeyLink = (
    <Button asChild variant="outline">
      <Link to="/honey">{t('inventory.toHoney')}</Link>
    </Button>
  );

  if (query.isPending) return <Loading />;
  if (query.isError) return <ErrorView error={query.error} retry={() => void query.refetch()} />;
  const active = query.data.filter((i) => !i.archived);
  const archived = groupByCategory(
    query.data.filter((i) => i.archived),
    filter,
  ).flatMap((g) => g.items);
  const groups = groupByCategory(active, filter);
  // With all categories, only those with items; the empty hint comes once.
  const shown = filter === 'ALL' ? groups.filter((g) => g.items.length > 0) : groups;
  const card = (item: StockItem) => (
    <StockItemCard
      key={item.id}
      item={item}
      canWrite={write}
      offline={offline}
      onBook={() => setOpen({ kind: 'book', item })}
      onHistory={() => setOpen({ kind: 'history', item })}
      onEdit={() => setOpen({ kind: 'edit', item })}
      onArchive={() => setArchiving(item)}
      onRestore={() => setRestoring(item)}
      onDelete={() => setDeleting(item)}
    />
  );
  const dialogTitle =
    open === null
      ? ''
      : open.kind === 'create'
        ? t('inventory.createTitle')
        : open.kind === 'edit'
          ? t('inventory.editTitle')
          : open.kind === 'book'
            ? t('inventory.movement.title', { name: open.item.name })
            : t('inventory.detail.title', { name: open.item.name });

  return (
    <>
      <PageHeader
        title={t('inventory.title')}
        actions={
          <>
            {manage}
            {thresholdsLink}
            {/* Without items the button stands in the empty state instead. */}
            {write && active.length > 0 && createButton(creatable(filter))}
          </>
        }
      />
      <FilterChips value={filter} onChange={setFilter} />
      {write && offline.reason}
      <DeleteError error={remove.error} />
      <MutationError error={archive.error} />

      <label className="text-body-large flex min-h-12 items-center gap-3 self-start">
        <input
          type="checkbox"
          className="accent-primary size-5"
          checked={showArchived}
          onChange={(e) => setShowArchived(e.target.checked)}
        />
        {t('inventory.showArchived')}
      </label>

      {shown.length === 0 ? (
        <section className="flex flex-col items-start gap-3">
          <p className="text-body-large text-on-surface-variant">{t('inventory.empty')}</p>
          {write && createButton()}
        </section>
      ) : (
        shown.map((g) => (
          <section key={g.category} className="flex flex-col gap-3" aria-labelledby={`${titleId}-${g.category}`}>
            <h2 id={`${titleId}-${g.category}`} className="text-title-large">
              {t(`inventory.category.${g.category}`)}
            </h2>
            {g.items.length === 0 ? (
              <div className="flex flex-col items-start gap-3">
                <p className="text-body-large text-on-surface-variant">{t(`inventory.emptyCategory.${g.category}`)}</p>
                {write && (g.category === 'HONEY' ? honeyLink : createButton(creatable(g.category)))}
              </div>
            ) : (
              <ul className="flex flex-col gap-3">{g.items.map(card)}</ul>
            )}
          </section>
        ))
      )}

      {showArchived && (
        <section className="flex flex-col gap-3" aria-labelledby={`${titleId}-archived`}>
          <h2 id={`${titleId}-archived`} className="text-title-large">
            {t('inventory.archivedTitle')}
          </h2>
          {archived.length === 0 ? (
            <p className="text-body-large text-on-surface-variant">{t('inventory.archivedEmpty')}</p>
          ) : (
            <ul className="flex flex-col gap-3">{archived.map(card)}</ul>
          )}
        </section>
      )}

      <Modal open={open !== null} labelledBy={`${titleId}-dialog`} onClose={close}>
        <h2 id={`${titleId}-dialog`} className="text-headline-small mb-4 break-words">
          {dialogTitle}
        </h2>
        {open?.kind === 'create' && (
          <StockItemCreateForm
            initialCategory={open.category}
            busy={create.isPending}
            error={create.error}
            onClose={close}
            onSave={(input, onConflict) =>
              create.mutate(input, { onSuccess: close, onError: (e) => onConflictOf(e, onConflict) })
            }
          />
        )}
        {open?.kind === 'edit' && (
          <StockItemEditForm
            key={open.item.id}
            item={open.item}
            busy={update.isPending}
            error={update.error}
            onClose={close}
            onSave={(change, onConflict) =>
              update.mutate({ id: open.item.id, change }, { onSuccess: close, onError: (e) => onConflictOf(e, onConflict) })
            }
          />
        )}
        {open?.kind === 'book' && (
          <StockMovementForm
            key={open.item.id}
            item={open.item}
            busy={book.isPending}
            error={book.error}
            onClose={close}
            onSave={(input) => book.mutate({ itemId: open.item.id, input }, { onSuccess: close })}
          />
        )}
        {open?.kind === 'history' && <StockHistory key={open.item.id} item={open.item} titleId={titleId} onClose={close} />}
      </Modal>

      {write && (
        <>
          <ConfirmDialog
            open={archiving !== null}
            title={t('inventory.archiveTitle', { name: archiving?.name ?? '' })}
            text={t(archiveTextKey(archiving))}
            confirm={t('inventory.archiveConfirm')}
            busy={archive.isPending}
            offlineText={t('inventory.offline')}
            onCancel={() => setArchiving(null)}
            onConfirm={() =>
              archiving && archive.mutate({ id: archiving.id, change: { archived: true } }, { onSettled: () => setArchiving(null) })
            }
          />
          <ConfirmDialog
            open={deleting !== null}
            title={t('inventory.deleteTitle', { name: deleting?.name ?? '' })}
            text={t('inventory.deleteText')}
            confirm={t('action.delete')}
            busy={remove.isPending}
            offlineText={t('inventory.offline')}
            onCancel={() => setDeleting(null)}
            onConfirm={() => deleting && remove.mutate(deleting.id, { onSettled: () => setDeleting(null) })}
          />
          <StockRestoreDialog key={restoring?.id ?? ''} item={restoring} onClose={() => setRestoring(null)} />
        </>
      )}
    </>
  );
}
