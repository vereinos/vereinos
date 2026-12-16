import { useQuery } from '@tanstack/react-query';
import { FileText } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, AlertDescription } from '@vereinos/ui/components/alert';
import { Button } from '@vereinos/ui/components/button';
import { openPrintout } from '@vereinos/ui/lib/printout';
import { PageHeader } from '@/components/page';
import { PrintError } from '@/components/print-dialog';
import { Empty, ErrorView, Loading } from '@/components/states';
import { formatDay } from '@/lib/format';
import { type MyDonation, type MyReceipt, myApi, myKey } from '@/lib/mine';
import { formatCents } from '@/lib/money';
import { useOnline } from '@/lib/online';

const card = 'bg-surface-container-low border-outline-variant flex flex-col gap-1 rounded-medium border p-4';

/**
 * "Meine Spenden" (/mine): the donations and receipts of the member the
 * session belongs to, for reading, and a copy of each valid receipt. The
 * copy says it is no receipt; the signed original stays with the club.
 */
export function MinePage() {
  const { t } = useTranslation();
  const my = useQuery({ queryKey: myKey, queryFn: myApi.my, gcTime: 0 });
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<unknown>(null);

  const open = async (id: string) => {
    if (busy) return;
    setBusy(id);
    setError(null);
    try {
      await openPrintout(() => myApi.copy(id));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(null);
    }
  };

  return (
    <section className="flex flex-col gap-4">
      <PageHeader title={t('mine.title')} subtitle={t('mine.intro')} help="/hilfe/spenden-bestaetigungen#meine-spenden" />
      <Alert role="note">
        <AlertDescription>
          <p>{t('mine.copyNote')}</p>
          <p>{t('mine.privacy')}</p>
        </AlertDescription>
      </Alert>
      <PrintError error={error} context="receipt" />
      {my.isPending ? (
        <Loading />
      ) : my.isError ? (
        <ErrorView error={my.error} retry={() => void my.refetch()} unavailable="mine.unavailable" />
      ) : my.data.donations.length === 0 && my.data.receipts.length === 0 ? (
        <Empty title={t('mine.empty')} text={t('mine.emptyNext')} />
      ) : (
        <>
          <Receipts receipts={my.data.receipts} busy={busy} onOpen={(id) => void open(id)} />
          <Donations donations={my.data.donations} />
        </>
      )}
    </section>
  );
}

function Receipts({ receipts, busy, onOpen }: { receipts: MyReceipt[]; busy: string | null; onOpen: (id: string) => void }) {
  const { t, i18n } = useTranslation();
  const online = useOnline();
  const lang = i18n.language;
  const state = (r: MyReceipt) =>
    r.state === 'REVOKED' && r.replaced_by_number ? t('mine.state.REPLACED', { number: r.replaced_by_number }) : t(`mine.state.${r.state}`);
  return (
    <section aria-labelledby="mine-receipts" className="flex flex-col gap-3">
      <h2 id="mine-receipts" className="text-title-large">
        {t('mine.receipts')}
      </h2>
      {!online && receipts.some((r) => r.state === 'ISSUED') && <p className="text-body-medium text-on-surface-variant">{t('mine.offline')}</p>}
      {receipts.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('mine.noReceipts')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {receipts.map((r) => (
            <li key={r.id} className={card}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-title-medium tabular-nums">{t('mine.number', { number: r.number })}</span>
                <span className="text-title-medium ms-auto whitespace-nowrap tabular-nums">{formatCents(r.total_cents, lang)}</span>
              </div>
              <div className="text-body-medium text-on-surface-variant flex min-w-0 flex-wrap gap-x-3 gap-y-1 break-words">
                <span>{t(`mine.receiptKind.${r.kind}`)}</span>
                <span>{t('mine.issuedOn', { day: formatDay(r.issued_on, lang) })}</span>
                <span>{state(r)}</span>
              </div>
              {r.state === 'ISSUED' && (
                <div>
                  <Button
                    variant="outline"
                    className="mt-2"
                    aria-label={t('mine.copyLabel', { number: r.number })}
                    disabled={busy !== null || !online}
                    onClick={() => onOpen(r.id)}
                  >
                    <FileText aria-hidden="true" />
                    {t('mine.copy')}
                  </Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Donations({ donations }: { donations: MyDonation[] }) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const kind = (d: MyDonation) =>
    d.kind === 'IN_KIND' && d.description ? t('mine.inKind', { description: d.description }) : t(`mine.kind.${d.kind}`);
  const covered = (d: MyDonation) =>
    d.covered === null ? t('mine.covered.none') : d.covered.kind === 'receipt' ? t('mine.covered.receipt', { number: d.covered.number }) : t('mine.covered.proof');
  return (
    <section aria-labelledby="mine-donations" className="flex flex-col gap-3">
      <h2 id="mine-donations" className="text-title-large">
        {t('mine.donations')}
      </h2>
      {donations.length === 0 ? (
        <p className="text-body-medium text-on-surface-variant">{t('mine.noDonations')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {donations.map((d) => (
            <li key={d.id} className={card}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-title-medium">{formatDay(d.received_on, lang)}</span>
                <span className="text-title-medium ms-auto whitespace-nowrap tabular-nums">{formatCents(d.amount_cents, lang)}</span>
              </div>
              <div className="text-body-medium text-on-surface-variant flex min-w-0 flex-wrap gap-x-3 gap-y-1 break-words">
                <span className="min-w-0 break-words">{kind(d)}</span>
                <span>{covered(d)}</span>
              </div>
              {d.earmark && <div className="text-body-medium break-words">{t('mine.earmark', { earmark: d.earmark })}</div>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
