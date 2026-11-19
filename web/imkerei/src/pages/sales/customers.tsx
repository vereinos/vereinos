// "Kunden", after Stockkarte (fork of Hive-Pal, MIT, see
// modules/imkerei/NOTICE): apps/frontend/src/pages/sales/customers-panel.tsx.
// The list by name, "Kunde anlegen" and the form, which the page of a
// customer uses to change it. The notes field asks for nothing sensitive.
// After a customer was deleted the list says what stays, with the numbers
// of the module. Only with network; nothing of customers goes on the
// device.
import { ChevronRight, Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useLocation } from 'react-router';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { Input } from '@vereinos/ui/components/input';
import { Textarea } from '@vereinos/ui/components/textarea';
import { useCustomers, useSaveCustomer } from '@/api/sales-hooks';
import { Field } from '@/components/field';
import { Modal } from '@/components/modal';
import { useOfflineReason } from '@/components/offline-reason';
import { PageHeader } from '@/components/page';
import { ErrorView, Loading } from '@/components/states';
import { formatDate } from '@/lib/format';
import {
  type Customer,
  type CustomerDeleted,
  type CustomerInput,
  MAX_CUSTOMER_CITY,
  MAX_CUSTOMER_COUNTRY,
  MAX_CUSTOMER_EMAIL,
  MAX_CUSTOMER_NAME,
  MAX_CUSTOMER_NOTES,
  MAX_CUSTOMER_PHONE,
  MAX_CUSTOMER_POSTAL,
  MAX_CUSTOMER_STREET,
} from '@/types';
import { fieldError, SHEET } from '../honey/honey-parts';
import { SalesErrorText, SalesNav, SalesOnly } from './sales-parts';

const FIELDS = [
  ['street', MAX_CUSTOMER_STREET, 'street-address'],
  ['postalCode', MAX_CUSTOMER_POSTAL, 'postal-code'],
  ['city', MAX_CUSTOMER_CITY, 'address-level2'],
  ['country', MAX_CUSTOMER_COUNTRY, 'country-name'],
  ['email', MAX_CUSTOMER_EMAIL, 'off'],
  ['phone', MAX_CUSTOMER_PHONE, 'off'],
] as const;

type Optional = (typeof FIELDS)[number][0] | 'notes';

/** An optional field as the module takes it: blank is null. */
const opt = (v: string) => (v.trim() === '' ? null : v.trim());

/** The form of a new or an existing customer, in a dialog. */
export function CustomerForm({ customer, titleId, onClose }: { customer: Customer | null; titleId: string; onClose: (saved?: Customer) => void }) {
  const { t } = useTranslation();
  const save = useSaveCustomer();
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const [name, setName] = useState(customer?.name ?? '');
  const [values, setValues] = useState<Record<Optional, string>>({
    street: customer?.street ?? '',
    postalCode: customer?.postalCode ?? '',
    city: customer?.city ?? '',
    country: customer?.country ?? '',
    email: customer?.email ?? '',
    phone: customer?.phone ?? '',
    notes: customer?.notes ?? '',
  });
  const [tried, setTried] = useState(false);
  const nameError = (name.trim() === '' && 'validation.required') || ([...name.trim()].length > MAX_CUSTOMER_NAME && 'validation.tooLong');
  const submit = () => {
    setTried(true);
    if (nameError) return;
    const input: CustomerInput = {
      name: name.trim(),
      street: opt(values.street),
      postalCode: opt(values.postalCode),
      city: opt(values.city),
      country: opt(values.country),
      email: opt(values.email),
      phone: opt(values.phone),
      notes: opt(values.notes),
    };
    save.mutate({ id: customer?.id, input }, { onSuccess: (c) => onClose(c) });
  };
  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <h2 id={titleId} className="text-headline-small break-words">
        {customer ? t('sales.customers.editTitle', { name: customer.name }) : t('sales.customers.createTitle')}
      </h2>
      <Field label={t('sales.customers.field.name')} error={fieldError(tried && nameError)}>
        <Input autoComplete="off" maxLength={MAX_CUSTOMER_NAME} value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      {FIELDS.map(([key, max, auto]) => (
        <Field key={key} label={t(`sales.customers.field.${key}`)}>
          <Input
            autoComplete={auto}
            maxLength={max}
            inputMode={key === 'email' ? 'email' : key === 'phone' ? 'tel' : undefined}
            value={values[key]}
            onChange={(e) => setValues({ ...values, [key]: e.target.value })}
          />
        </Field>
      ))}
      <Field label={t('sales.customers.field.notes')} hint={t('sales.customers.notesHint')}>
        <Textarea maxLength={MAX_CUSTOMER_NOTES} value={values.notes} onChange={(e) => setValues({ ...values, notes: e.target.value })} />
      </Field>
      <SalesErrorText error={save.error} />
      {offline.reason}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={() => onClose()}>
          {t('action.cancel')}
        </Button>
        <Button type="submit" disabled={save.isPending || !offline.online} aria-describedby={offline.describedBy}>
          {t('action.save')}
        </Button>
      </div>
    </form>
  );
}

/** What the module said after a delete: how many sales keep name and address, and until when. */
export interface DeletedState {
  deleted: CustomerDeleted;
}

function DeletedNote({ deleted }: { deleted: CustomerDeleted }) {
  const { t, i18n } = useTranslation();
  return (
    <Alert role="status">
      <AlertDescription>
        {deleted.salesWithBuyerCopy > 0 && deleted.retainedUntil
          ? t('sales.customers.deletedKept', {
              count: deleted.salesWithBuyerCopy,
              date: formatDate(`${deleted.retainedUntil}T12:00:00`, i18n.language),
            })
          : t('sales.customers.deletedNone')}
      </AlertDescription>
    </Alert>
  );
}

function Customers() {
  const { t } = useTranslation();
  const titleId = useId();
  const location = useLocation();
  const deleted = (location.state as DeletedState | null)?.deleted;
  const customers = useCustomers();
  const offline = useOfflineReason({ text: t('sales.offlineOnly') });
  const [creating, setCreating] = useState(false);

  let body;
  if (customers.isPending) body = <Loading />;
  else if (customers.isError) body = <ErrorView error={customers.error} retry={() => void customers.refetch()} />;
  else if (customers.data.length === 0) body = <p className="text-body-large text-on-surface-variant">{t('sales.customers.empty')}</p>;
  else {
    body = (
      <ul className="bg-surface-container-low divide-outline-variant flex flex-col divide-y overflow-hidden rounded-large" aria-label={t('sales.customers.title')}>
        {customers.data.map((c) => (
          <li key={c.id}>
            <Link
              to={`/sales/customers/${encodeURIComponent(c.id)}`}
              className="hover:bg-on-surface/8 focus-visible:outline-ring flex min-h-12 items-center justify-between gap-3 px-4 py-3 focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-solid"
            >
              <span className="flex min-w-0 flex-col">
                <span className="text-title-medium break-words">{c.name}</span>
                {(c.postalCode || c.city) && (
                  <span className="text-body-medium text-on-surface-variant break-words">{[c.postalCode, c.city].filter(Boolean).join(' ')}</span>
                )}
              </span>
              <ChevronRight aria-hidden="true" className="text-on-surface-variant size-5 shrink-0" />
            </Link>
          </li>
        ))}
      </ul>
    );
  }

  return (
    <>
      <PageHeader
        title={t('sales.customers.title')}
        actions={
          <Button type="button" onClick={() => setCreating(true)} disabled={!offline.online} aria-describedby={offline.describedBy}>
            <Plus aria-hidden="true" />
            {t('sales.customers.create')}
          </Button>
        }
      />
      <SalesNav />
      {offline.reason}
      {deleted && <DeletedNote deleted={deleted} />}
      <p className="text-body-medium text-on-surface-variant">{t('sales.customers.hint')}</p>
      {body}
      <Modal open={creating} labelledBy={titleId} onClose={() => setCreating(false)} className={SHEET}>
        {creating && <CustomerForm customer={null} titleId={titleId} onClose={() => setCreating(false)} />}
      </Modal>
    </>
  );
}

export function CustomersPage() {
  return (
    <SalesOnly>
      <Customers />
    </SalesOnly>
  );
}
