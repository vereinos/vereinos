import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link, useSearchParams } from 'react-router';
import { Button } from '@vereinos/ui/components/button';
import { Select } from '@vereinos/ui/components/select';
import { useMe, useReceipts } from '@/api/hooks';
import { StatusBanners } from '@/components/banners';
import { Field } from '@/components/field';
import { LockNote, useIssueLock } from '@/components/issue-lock';
import { Message } from '@/components/message';
import { PageHeader } from '@/components/page';
import { ProofSection } from '@/components/proof-list';
import { ReceiptList, useReceiptDialogs } from '@/components/receipt-list';
import { Empty, ErrorView, Loading } from '@/components/states';
import { useNamedDonors } from '@/lib/named-donors';
import { usePermissions } from '@/lib/rights';
import { MAX_PRINT } from '@/types';
import { donationYears } from './donations';

/**
 * The receipts and simplified proofs of a year, with the ways to the list
 * of numbers and (spenden.bestaetigen) the year-end run. With
 * spenden.bestaetigen: print one or up to 50 together, revoke, issue a
 * replacement, print a proof again; issuing a single receipt starts at
 * the donations or the donor.
 */
export function ReceiptsPage() {
  const { t } = useTranslation();
  const may = usePermissions();
  const today = useMe().data?.today ?? '';
  const [params, setParams] = useSearchParams();
  const years = donationYears(today);
  const year = years.includes(Number(params.get('year'))) ? Number(params.get('year')) : years[0]!;
  const receipts = useReceipts(year);
  const { byId } = useNamedDonors();
  const lock = useIssueLock();
  const lockId = useId();
  const [message, setMessage] = useState<string | null>(null);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const { open, dialogs } = useReceiptDialogs(byId, setMessage);

  const toggle = (id: string) =>
    setPicked((p) => {
      const next = new Set(p);
      if (next.has(id)) next.delete(id);
      else if (next.size < MAX_PRINT) next.add(id);
      return next;
    });
  const valid = (receipts.data ?? []).filter((r) => r.state === 'ISSUED');
  const chosen = valid.filter((r) => picked.has(r.id));

  return (
    <section className="flex flex-col gap-4">
      <PageHeader
        title={t('receipts.title')}
        help="/hilfe/spenden-bestaetigungen#ausstellen"
        actions={
          <>
            {may.confirm && (
              <Button asChild>
                <Link to={`/run?year=${Number(today.slice(0, 4)) - 1}`}>{t('receipts.run')}</Link>
              </Button>
            )}
            <Button asChild variant="outline">
              <Link to={`/numbers?year=${year}`}>{t('receipts.numbers')}</Link>
            </Button>
          </>
        }
      />
      <StatusBanners exemption />
      <Message text={message} />
      {may.confirm && lock && <LockNote id={lockId} lock={lock} />}
      <Field label={t('donations.year')} className="max-w-48">
        <Select
          value={String(year)}
          onChange={(e) => {
            setPicked(new Set());
            setParams(new URLSearchParams({ year: e.target.value }), { replace: true });
          }}
        >
          {years.map((y) => (
            <option key={y} value={y}>
              {y}
            </option>
          ))}
        </Select>
      </Field>
      {receipts.isPending ? (
        <Loading />
      ) : receipts.isError ? (
        <ErrorView error={receipts.error} retry={() => void receipts.refetch()} />
      ) : receipts.data.length === 0 ? (
        <Empty title={t('receipts.empty', { year })} text={may.confirm ? t('receipts.emptyConfirm') : undefined} />
      ) : (
        <>
          {may.confirm && valid.length > 0 && (
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-body-medium text-on-surface-variant" role="status">
                {t('receipts.picked', { count: chosen.length, max: MAX_PRINT })}
              </p>
              <Button variant="outline" disabled={chosen.length === 0} onClick={() => open.print(chosen)}>
                {t('receipts.printPicked')}
              </Button>
            </div>
          )}
          <ReceiptList
            receipts={receipts.data}
            donors={byId}
            showDonor
            selection={may.confirm ? { ids: picked, toggle } : undefined}
            actions={
              may.confirm
                ? {
                    onPrint: (r) => open.print([r]),
                    onRevoke: open.revoke,
                    onReplace: open.replace,
                    issueLockId: lock ? lockId : undefined,
                    revokeLockId: lock === 'restore' ? lockId : undefined,
                  }
                : undefined
            }
          />
        </>
      )}
      <ProofSection year={year} donors={byId} reprint={may.confirm} onMessage={setMessage} />
      {may.confirm && dialogs}
    </section>
  );
}
