import { useTranslation } from 'react-i18next';
import { Link } from 'react-router';
import { Badge } from '@vereinos/ui/components/badge';
import { Button } from '@vereinos/ui/components/button';
import { formatDay } from '@/lib/format';
import { formatCents } from '@/lib/money';
import { canProve, isOpen } from '@/lib/receipts';
import { useWide } from '@/lib/wide';
import type { Donation } from '@/types';
import type { NamedDonor } from './donor-picker';

/** The state of a donation in words: a cancellation, cancelled, the notice, its receipt or proof, or receiptable. */
function StateBadge({ d }: { d: Donation }) {
  const { t } = useTranslation();
  if (d.covered?.kind === 'receipt') return <Badge variant="default">{t('donations.state.receipted', { number: d.covered.number })}</Badge>;
  if (d.covered?.kind === 'proof') return <Badge variant="default">{t('donations.state.proven')}</Badge>;
  if (d.cancels_id !== null) {
    return <Badge variant="outline">{t('donations.state.cancellation', { reason: t(`cancelReason.${d.cancel_reason ?? 'OTHER'}`) })}</Badge>;
  }
  if (d.cancelled) return <Badge variant="destructive">{t('donations.state.cancelled')}</Badge>;
  if (d.notice) return <Badge variant="tertiary">{t(`donations.state.notice.${d.notice}`)}</Badge>;
  if (d.receiptable) return <Badge variant="secondary">{t('donations.state.receiptable')}</Badge>;
  return <Badge variant="outline">{t('donations.state.notReceiptable')}</Badge>;
}

/**
 * Donations and cancellations by day: cards below 840 px, a table from
 * there. With onCancel every donation that is neither cancelled nor a
 * cancellation nor in a receipt or proof has "Stornieren"; with onIssue
 * every open receiptable one "Bestätigung ausstellen", with onProve the
 * ones a simplified proof takes also "Vereinfachter Nachweis" (both off
 * while issueLockId names the note that says why); with onReprintProof
 * a donation in a proof has "Zweitschrift" (never off).
 */
export function DonationList({
  donations,
  donors,
  showDonor,
  onCancel,
  onIssue,
  onProve,
  onReprintProof,
  issueLockId,
}: {
  donations: readonly Donation[];
  donors: ReadonlyMap<string, NamedDonor>;
  showDonor: boolean;
  onCancel?: (d: Donation) => void;
  onIssue?: (d: Donation) => void;
  onProve?: (d: Donation) => void;
  onReprintProof?: (d: Donation) => void;
  issueLockId?: string;
}) {
  const { t, i18n } = useTranslation();
  const wide = useWide();
  const lang = i18n.language;
  const name = (d: Donation) => donors.get(d.donor_id)?.name ?? t('donors.member');
  const label = (d: Donation) => ({ date: formatDay(d.received_on, lang), amount: formatCents(d.amount_cents, lang) });
  const issue = (d: Donation) =>
    onIssue && isOpen(d) && donors.get(d.donor_id)?.donor.blocked !== true ? (
      <Button
        variant="outline"
        onClick={() => onIssue(d)}
        disabled={issueLockId !== undefined}
        aria-describedby={issueLockId}
        aria-label={t('donations.issueLabel', label(d))}
      >
        {t('donations.issue')}
      </Button>
    ) : null;
  const prove = (d: Donation) =>
    onProve && canProve(d) && donors.get(d.donor_id)?.donor.blocked !== true ? (
      <Button
        variant="outline"
        onClick={() => onProve(d)}
        disabled={issueLockId !== undefined}
        aria-describedby={issueLockId}
        aria-label={t('donations.proveLabel', label(d))}
      >
        {t('donations.prove')}
      </Button>
    ) : null;
  const reprint = (d: Donation) =>
    onReprintProof && d.covered?.kind === 'proof' ? (
      <Button variant="outline" onClick={() => onReprintProof(d)} aria-label={t('donations.reprintProofLabel', label(d))}>
        {t('donations.reprintProof')}
      </Button>
    ) : null;
  const cancel = (d: Donation) =>
    onCancel && !d.cancelled && d.cancels_id === null && d.covered === null ? (
      <Button
        variant="outline"
        onClick={() => onCancel(d)}
        aria-label={t('donations.cancelLabel', label(d))}
      >
        {t('donations.cancel')}
      </Button>
    ) : null;
  const donor = (d: Donation) => (
    <Link to={`/donor?id=${encodeURIComponent(d.donor_id)}`} className="text-primary inline-flex min-h-12 items-center underline-offset-4 hover:underline">
      {name(d)}
    </Link>
  );
  const source = (d: Donation) => t(`donations.source.${d.source}`);
  // A gift in kind says "Sache" with its description where money has its method.
  const how = (d: Donation) =>
    d.kind === 'IN_KIND' ? t('donations.inKind', { description: d.in_kind?.description ?? t('inKind.locked') }) : t(`method.${d.method}`);
  const actions = onCancel !== undefined || onIssue !== undefined || onProve !== undefined || onReprintProof !== undefined;
  const steps = (d: Donation) => (
    <div className="flex flex-wrap gap-2">
      {issue(d)}
      {prove(d)}
      {reprint(d)}
      {cancel(d)}
    </div>
  );

  if (wide) {
    return (
      <div className="overflow-x-auto">
        <table className="text-body-medium w-full border-collapse">
          <thead>
            <tr className="text-label-large text-on-surface-variant border-outline-variant border-b text-start">
              <th scope="col" className="p-2 text-start">{t('donations.col.day')}</th>
              {showDonor && <th scope="col" className="p-2 text-start">{t('donations.col.donor')}</th>}
              <th scope="col" className="p-2 text-end">{t('donations.col.amount')}</th>
              <th scope="col" className="p-2 text-start">{t('donations.col.method')}</th>
              <th scope="col" className="p-2 text-start">{t('donations.col.earmark')}</th>
              <th scope="col" className="p-2 text-start">{t('donations.col.state')}</th>
              <th scope="col" className="p-2 text-start">{t('donations.col.source')}</th>
              {actions && <th scope="col" className="p-2 text-start"><span className="sr-only">{t('donations.col.actions')}</span></th>}
            </tr>
          </thead>
          <tbody>
            {donations.map((d) => (
              <tr key={d.id} className="border-outline-variant border-b">
                <td className="p-2 whitespace-nowrap">{formatDay(d.received_on, lang)}</td>
                {showDonor && <td className="p-2">{donor(d)}</td>}
                <td className="p-2 text-end whitespace-nowrap tabular-nums">{formatCents(d.amount_cents, lang)}</td>
                <td className="max-w-64 p-2 break-words">
                  <span className="line-clamp-2">{how(d)}</span>
                </td>
                <td className="p-2 break-words">{d.earmark ?? ''}</td>
                <td className="p-2"><StateBadge d={d} /></td>
                <td className="p-2">{source(d)}</td>
                {actions && <td className="p-2">{steps(d)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-3">
      {donations.map((d) => (
        <li key={d.id} className="bg-surface-container-low border-outline-variant flex flex-col gap-2 rounded-medium border p-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <span className="text-title-medium tabular-nums">{formatCents(d.amount_cents, lang)}</span>
            <span className="text-body-medium text-on-surface-variant">{formatDay(d.received_on, lang)}</span>
          </div>
          {showDonor && <div className="text-body-large">{donor(d)}</div>}
          <div className="text-body-medium text-on-surface-variant flex flex-wrap gap-x-3">
            <span className="line-clamp-2 min-w-0 break-words">{how(d)}</span>
            <span>{source(d)}</span>
            {d.earmark && <span className="break-words">{d.earmark}</span>}
          </div>
          <StateBadge d={d} />
          {actions && steps(d)}
        </li>
      ))}
    </ul>
  );
}
