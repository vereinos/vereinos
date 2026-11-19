// A customer: the data, when the module deletes it by itself, "Ändern",
// "Daten exportieren" (the JSON of the module, for the person to hand
// over) and "Löschen". The delete dialog says first what goes and what
// stays; afterwards the list says how many sales keep name and address,
// and until when. Only with network.
import { Download, Pencil, Trash2 } from 'lucide-react';
import { type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { customerExportUrl, useCustomer, useDeleteCustomer } from '@/api/sales-hooks';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate } from '@/lib/format';
import { ServerLink, SHEET } from '../honey/honey-parts';
import { CustomerForm, type DeletedState } from './customers';
import { SalesErrorText, SalesOnly } from './sales-parts';

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-on-surface-variant">{term}</dt>
      <dd className="min-w-0 break-words whitespace-pre-line">{children}</dd>
    </>
  );
}

function CustomerDetail() {
  const { t, i18n } = useTranslation();
  const ids = useId();
  const navigate = useNavigate();
  const { id = '' } = useParams();
  const remove = useDeleteCustomer(id);
  const customer = useCustomer(id, remove.isIdle || remove.isError);
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  if (customer.isPending) return <Loading />;
  if (customer.isError) return <ErrorView error={customer.error} retry={() => void customer.refetch()} />;
  const c = customer.data;
  const off = { disabled: !offline.online, 'aria-describedby': offline.describedBy };
  const lang = i18n.language;
  return (
    <>
      <PageHeader title={c.name} crumbs={[{ label: t('sales.customers.title'), to: '/sales/customers' }, { label: c.name }]} />
      {offline.reason}
      <dl className="text-body-large grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        {c.street && <Row term={t('sales.customers.field.street')}>{c.street}</Row>}
        {(c.postalCode || c.city) && <Row term={t('sales.customers.place')}>{[c.postalCode, c.city].filter(Boolean).join(' ')}</Row>}
        {c.country && <Row term={t('sales.customers.field.country')}>{c.country}</Row>}
        {c.email && <Row term={t('sales.customers.field.email')}>{c.email}</Row>}
        {c.phone && <Row term={t('sales.customers.field.phone')}>{c.phone}</Row>}
        {c.notes && <Row term={t('sales.customers.field.notes')}>{c.notes}</Row>}
        <Row term={t('sales.customers.lastSale')}>{c.lastSaleAt ? formatDate(c.lastSaleAt, lang) : t('sales.customers.noSale')}</Row>
      </dl>
      <p className="text-body-medium text-on-surface-variant">{t('sales.customers.deleteAfter', { date: formatDate(c.deleteAfter, lang) })}</p>
      <SalesErrorText error={remove.error} />
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={() => setEditing(true)} {...off}>
          <Pencil aria-hidden="true" />
          {t('action.edit')}
        </Button>
        <ServerLink href={customerExportUrl(c.id)} offlineReason={offline.describedBy}>
          <Download aria-hidden="true" />
          {t('sales.customers.export')}
        </ServerLink>
        <Button type="button" variant="outline" onClick={() => setDeleting(true)} {...off}>
          <Trash2 aria-hidden="true" />
          {t('action.delete')}
        </Button>
      </div>
      <p className="text-body-small text-on-surface-variant">{t('sales.customers.exportHint')}</p>
      <Modal open={editing} labelledBy={`${ids}-edit`} onClose={() => setEditing(false)} className={SHEET}>
        {editing && <CustomerForm key={c.updatedAt} customer={c} titleId={`${ids}-edit`} onClose={() => setEditing(false)} />}
      </Modal>
      <ConfirmDialog
        open={deleting}
        title={t('sales.customers.deleteTitle', { name: c.name })}
        text={t('sales.customers.deleteText')}
        confirm={t('action.delete')}
        offlineText={t('sales.offlineOnly')}
        busy={remove.isPending}
        onCancel={() => setDeleting(false)}
        onConfirm={() =>
          remove.mutate(undefined, {
            onSuccess: (deleted) => void navigate('/sales/customers', { replace: true, state: { deleted } satisfies DeletedState }),
            onSettled: () => setDeleting(false),
          })
        }
      />
    </>
  );
}

export function CustomerDetailPage() {
  return (
    <SalesOnly>
      <CustomerDetail />
    </SalesOnly>
  );
}
