import { Plus } from 'lucide-react';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { keys, useChange, useDonations, useDonor, useReceipts } from '@/api/hooks';
import { AddressDialog } from '@/components/address-dialog';
import { StatusBanners } from '@/components/banners';
import { CancelDialog } from '@/components/cancel-dialog';
import { ConfirmDialog } from '@/components/confirm-dialog';
import { DonationDialog } from '@/components/donation-dialog';
import { DonationList } from '@/components/donation-list';
import { DonorEditDialog } from '@/components/donor-dialog';
import { Field } from '@/components/field';
import { IssueDialog, type IssueTarget } from '@/components/issue-dialog';
import { LockNote, useIssueLock } from '@/components/issue-lock';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { ProofDialog, ProofReprintDialog, type ProofTarget, type ReprintTarget } from '@/components/proof-dialog';
import { ReceiptList, useReceiptDialogs } from '@/components/receipt-list';
import { ChangeError, Empty, ErrorView, Loading, NotFoundPage, statusOf } from '@/components/states';
import { api } from '@/lib/api';
import { donorName, placeOf } from '@/lib/donors';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { useNamedDonors } from '@/lib/named-donors';
import { openYears } from '@/lib/receipts';
import { usePermissions } from '@/lib/rights';
import type { Donation, Donor } from '@/types';

/** One donor: head, the donations of every year, its receipts and, by right, the steps. */
export function DonorPage() {
  const [params] = useSearchParams();
  const id = params.get('id') ?? '';
  const donor = useDonor(id);
  if (!id) return <NotFoundPage />;
  if (donor.isPending) return <Loading />;
  if (donor.isError) return statusOf(donor.error) === 404 ? <NotFoundPage /> : <ErrorView error={donor.error} retry={() => void donor.refetch()} />;
  return <DonorView donor={donor.data} />;
}

function DonorView({ donor }: { donor: Donor }) {
  const { t, i18n } = useTranslation();
  const may = usePermissions();
  const navigate = useNavigate();
  const location = useLocation();
  const { named, byId, members } = useNamedDonors();
  const donations = useDonations(null, donor.id);
  const [message, setMessage] = useState<string | null>((location.state as { message?: string } | null)?.message ?? null);
  const [address, setAddress] = useState(false);
  const [editing, setEditing] = useState<Donor | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [entering, setEntering] = useState(false);
  const [cancelling, setCancelling] = useState<Donation | null>(null);
  const remove = useChange(() => api.deleteDonor(donor.id), [keys.donors]);
  const receipts = useReceipts(null, donor.id);
  const [issuing, setIssuing] = useState<IssueTarget | null>(null);
  const [proving, setProving] = useState<ProofTarget | null>(null);
  const [reprinting, setReprinting] = useState<ReprintTarget | null>(null);
  const [collectiveYear, setCollectiveYear] = useState('');
  const lock = useIssueLock();
  const lockId = useId();
  const receiptDialogs = useReceiptDialogs(byId, setMessage);
  const name = donorName(donor, members.byId, t);
  const external = donor.kind === 'external';
  const place = placeOf(donor);
  const years = openYears(donations.data ?? []);
  const year = years.includes(Number(collectiveYear)) ? collectiveYear : String(years[0] ?? '');
  const mayIssue = may.confirm && !donor.blocked;

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={name}
        crumbs={[{ label: t('donors.title'), to: '/donors' }, { label: name }]}
        help="/hilfe/spenden#spender"
        actions={
          <>
            {may.manage && !donor.blocked && (
              <Button onClick={() => setEntering(true)}>
                <Plus aria-hidden="true" />
                {t('donations.enter')}
              </Button>
            )}
            {may.confirm && external && (
              <Button variant="outline" onClick={() => setAddress(true)}>
                {t('donor.showAddress')}
              </Button>
            )}
            {may.manage && external && !donor.blocked && (
              <Button variant="outline" onClick={() => setEditing(donor)}>
                {t('donor.edit')}
              </Button>
            )}
            {may.manage && donor.donation_count === 0 && (
              <Button variant="outline" onClick={() => setDeleting(true)}>
                {t('donor.delete')}
              </Button>
            )}
          </>
        }
      />
      <StatusBanners />
      <Message text={message} />
      <dl className="text-body-large grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
        <dt className="text-on-surface-variant">{t('donors.col.kind')}</dt>
        <dd>{t(`donors.kind.${donor.kind}`)}</dd>
        {external && (
          <>
            <dt className="text-on-surface-variant">{t('donors.col.place')}</dt>
            <dd>{place || t('donor.noAddress')}</dd>
          </>
        )}
        <dt className="text-on-surface-variant">{t('donor.since')}</dt>
        <dd>{formatDay(donor.created_at.slice(0, 10), i18n.language)}</dd>
        <dt className="text-on-surface-variant">{t('donors.col.count')}</dt>
        <dd>{donor.donation_count}</dd>
      </dl>
      {donor.blocked && (
        <p>
          <Badge variant="destructive">{t('donors.blocked')}</Badge> <span className="text-body-medium text-on-surface-variant">{t('donor.blockedText')}</span>
        </p>
      )}
      <h2 className="text-title-large">{t('donor.donations')}</h2>
      {donations.isPending ? (
        <Loading />
      ) : donations.isError ? (
        <ErrorView error={donations.error} retry={() => void donations.refetch()} />
      ) : donations.data.length === 0 ? (
        <Empty title={t('donor.noDonations')} />
      ) : (
        <DonationList
          donations={donations.data}
          donors={byId}
          showDonor={false}
          onCancel={may.manage ? setCancelling : undefined}
          onIssue={mayIssue ? (d) => setIssuing({ kind: 'single', donation: d, donor, name }) : undefined}
          onProve={mayIssue ? (d) => setProving({ donation: d, name }) : undefined}
          onReprintProof={
            may.confirm
              ? (d) => {
                  if (d.covered?.kind === 'proof') {
                    const amount = formatCents(d.amount_cents, i18n.language);
                    setReprinting({ id: d.covered.id, what: t('issue.single', { date: formatDay(d.received_on, i18n.language), amount }) });
                  }
                }
              : undefined
          }
          issueLockId={lock ? lockId : undefined}
        />
      )}
      <h2 className="text-title-large">{t('donor.receipts')}</h2>
      {mayIssue && lock && <LockNote id={lockId} lock={lock} />}
      {mayIssue && donations.isSuccess && (
        <section aria-labelledby={`${lockId}-collective`} className="flex flex-col gap-2">
          <h3 id={`${lockId}-collective`} className="text-title-medium">
            {t('donor.collective')}
          </h3>
          {years.length === 0 ? (
            <p className="text-body-medium text-on-surface-variant">{t('donor.collectiveNone')}</p>
          ) : (
            <div className="flex flex-wrap items-end gap-3">
              <Field label={t('donor.collectiveYear')} className="w-40">
                <Select value={year} onChange={(e) => setCollectiveYear(e.target.value)}>
                  {years.map((y) => (
                    <option key={y} value={y}>
                      {y}
                    </option>
                  ))}
                </Select>
              </Field>
              <Button
                variant="outline"
                disabled={lock !== null}
                aria-describedby={lock ? lockId : undefined}
                onClick={() => setIssuing({ kind: 'collective', donor, name, year: Number(year) })}
              >
                {t('donor.collectiveIssue')}
              </Button>
            </div>
          )}
        </section>
      )}
      {receipts.isPending ? (
        <Loading />
      ) : receipts.isError ? (
        <ErrorView error={receipts.error} retry={() => void receipts.refetch()} />
      ) : receipts.data.length === 0 ? (
        <Empty title={t('donor.noReceipts')} />
      ) : (
        <ReceiptList
          receipts={receipts.data}
          donors={byId}
          showDonor={false}
          actions={
            may.confirm
              ? {
                  onPrint: (r) => receiptDialogs.open.print([r]),
                  onRevoke: receiptDialogs.open.revoke,
                  onReplace: receiptDialogs.open.replace,
                  issueLockId: lock ? lockId : undefined,
                  revokeLockId: lock === 'restore' ? lockId : undefined,
                }
              : undefined
          }
        />
      )}
      {may.confirm && (
        <>
          {receiptDialogs.dialogs}
          <IssueDialog
            target={issuing}
            onClose={() => setIssuing(null)}
            onDone={(m) => {
              setIssuing(null);
              setMessage(m);
            }}
          />
          <ProofDialog
            target={proving}
            onClose={() => setProving(null)}
            onDone={(m) => {
              setProving(null);
              setMessage(m);
            }}
          />
          <ProofReprintDialog
            target={reprinting}
            onClose={() => setReprinting(null)}
            onDone={(m) => {
              setReprinting(null);
              setMessage(m);
            }}
          />
        </>
      )}
      {may.confirm && external && <AddressDialog donorId={donor.id} open={address} onClose={() => setAddress(false)} />}
      {may.manage && (
        <>
          <DonorEditDialog donor={editing} onClose={() => setEditing(null)} onDone={setMessage} />
          <DonationDialog
            open={entering}
            donors={named}
            initialDonor={donor.id}
            onClose={() => setEntering(false)}
            onNewDonor={() => void navigate('/donors')}
            onDone={(d) => {
              setEntering(false);
              setMessage(d.notice ? t(`notice.${d.notice}`) : t('donations.entered'));
            }}
          />
          <CancelDialog donation={cancelling} onClose={() => setCancelling(null)} onDone={setMessage} />
          <ConfirmDialog
            open={deleting}
            title={t('donor.deleteTitle')}
            text={t('donor.deleteText', { name })}
            confirm={t('donor.delete')}
            busy={remove.isPending}
            onCancel={() => {
              remove.reset();
              setDeleting(false);
            }}
            onConfirm={() =>
              // Not mutate's own callbacks: loading the lists again turns this
              // page into "not found" (unmounted) before the list is back.
              // A failure stands in the dialog (remove.error).
              void remove.mutateAsync(undefined).then(
                () => void navigate('/donors', { state: { message: t('donor.deleted') } }),
                () => undefined,
              )
            }
          >
            {remove.error !== null && (
              <div className="mb-4">
                <ChangeError error={remove.error} context="donor" />
              </div>
            )}
          </ConfirmDialog>
        </>
      )}
    </section>
  );
}
